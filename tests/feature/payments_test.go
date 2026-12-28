package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const stripeSession = "api.stripe.com/v1/checkout/sessions/cs_1"

func stripeStore(t testing.TB, client *laraveltest.Client) (variant models.Variant, cart string, form obj) {
	t.Helper()
	ctx := client.Context()

	enable(t, ctx, "stripe", module.Settings{"secret_key": "sk_test_1", "webhook_secret": "whsec_1"})
	flatRate(t, ctx, 500)
	variant = sell(t, ctx, "Shirt", 2500, 5)
	form = checkoutForm(3000)
	form["provider"] = "stripe"

	return variant, newCart(t, client, variant.ID, 1), form
}

func stripeWebhook(client *laraveltest.Client, at time.Time, secret string) *webtest.Response {
	event := obj{"type": "checkout.session.completed", "data": obj{"object": obj{"id": "cs_1"}}}
	body, _ := json.Marshal(event)
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.%s", at.Unix(), body)

	return client.WithHeader("Stripe-Signature", fmt.Sprintf("t=%d,v1=%s", at.Unix(), hex.EncodeToString(mac.Sum(nil)))).
		PostJSON("/api/webhooks/payments/stripe", json.RawMessage(body))
}

func TestStripePaymentsSettleByWebhook(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	paid := false
	stripe := httpclienttest.New(client).PreventStrayRequests().
		Respond("api.stripe.com/v1/checkout/sessions?limit=1", httpclienttest.JSON(obj{"data": []obj{}})).
		Respond(stripeSession, httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			status := "unpaid"
			if paid {
				status = "paid"
			}

			return httpclienttest.JSON(obj{"id": "cs_1", "status": "open", "payment_status": status, "amount_total": 3000, "currency": "usd", "payment_intent": "pi_1"})
		})).
		Respond("api.stripe.com/v1/checkout/sessions", httpclienttest.JSON(obj{"id": "cs_1", "url": "https://checkout.stripe.com/c/1"})).
		Respond("api.stripe.com/v1/refunds", httpclienttest.JSON(obj{"id": "re_1", "status": "succeeded"}))

	_, cart, form := stripeStore(t, client)
	client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+cart, form).
		AssertStatus(http.StatusConflict).AssertHeader("X-Inertia-Location", "https://checkout.stripe.com/c/1")

	stripe.AssertSent(func(r *httpclienttest.Request) bool {
		data := r.Data()

		return data["line_items[0][price_data][unit_amount]"] == "2500" && data["customer_email"] == "shopper@example.com" &&
			data["wallet_options[link][display]"] == "never" && r.Header.Get("Idempotency-Key") != ""
	})

	// What a webhook says is never believed: only Stripe's own answer is...
	stripeWebhook(client, client.Now(), "whsec_1").AssertNoContent()
	if order := onlyOrder(t, ctx); order.PaymentStatus != models.PaymentPending {
		t.Fatalf("status is %s", order.PaymentStatus)
	}

	paid = true
	stripeWebhook(client, client.Now(), "someone else's").AssertBadRequest()
	stripeWebhook(client, client.Now().Add(-time.Hour), "whsec_1").AssertBadRequest()
	stripeWebhook(client, client.Now(), "whsec_1").AssertNoContent()
	stripeWebhook(client, client.Now(), "whsec_1").AssertNoContent()

	order := onlyOrder(t, ctx)
	if order.PaymentStatus != models.PaymentPaid {
		t.Fatalf("status is %s", order.PaymentStatus)
	}

	signIn(client, models.RoleOwner).WithoutRedirects().
		PostJSON("/admin/orders/"+strconv.FormatInt(order.ID, 10)+"/refunds", obj{"key": "k", "amount": 1000}).AssertFound()
	stripe.AssertSent(func(r *httpclienttest.Request) bool {
		return r.Data()["payment_intent"] == "pi_1" && r.Data()["amount"] == "1000" && r.Header.Get("Idempotency-Key") != ""
	})
	if order := onlyOrder(t, ctx); order.RefundedTotal != 1000 {
		t.Fatalf("refunded %d", order.RefundedTotal)
	}
}

func TestAWrongAmountIsNotAcceptedAsPayment(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).
		Respond("api.stripe.com/v1/checkout/sessions?limit=1", httpclienttest.JSON(obj{"data": []obj{}})).
		Respond(stripeSession, httpclienttest.JSON(obj{"id": "cs_1", "payment_status": "paid", "amount_total": 1, "currency": "usd"})).
		Respond("api.stripe.com/v1/checkout/sessions", httpclienttest.JSON(obj{"id": "cs_1", "url": "https://checkout.stripe.com/c/1"}))
	_, cart, form := stripeStore(t, client)
	client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+cart, form).AssertStatus(http.StatusConflict)

	client.Get("/checkout/orders/" + onlyOrder(t, client.Context()).Token)
	if order := onlyOrder(t, client.Context()); order.PaymentStatus == models.PaymentPaid && order.Attention == "" {
		t.Fatalf("order: %+v", order)
	}
}

func TestStockIsReleasedWhenStripeRefusesToStart(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("api.stripe.com/*", httpclienttest.NewSequence(
		httpclienttest.JSON(obj{"data": []obj{}}),
		httpclienttest.JSON(obj{"error": obj{"message": "Expired API Key"}}).WithStatus(401),
	))
	variant, cart, form := stripeStore(t, client)

	client.PostJSON("/checkout/"+cart, form).AssertInvalid("provider")
	if _, committed := level(t, client.Context(), variant.ID); committed != 0 {
		t.Fatalf("%d committed", committed)
	}
}

func TestARefundThatGetsNoAnswerIsRetried(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	httpclienttest.New(client).
		Respond("api.stripe.com/v1/checkout/sessions?limit=1", httpclienttest.JSON(obj{"data": []obj{}})).
		Respond(stripeSession, httpclienttest.JSON(obj{"id": "cs_1", "payment_status": "paid", "amount_total": 3000, "currency": "usd", "payment_intent": "pi_1"})).
		Respond("api.stripe.com/v1/checkout/sessions", httpclienttest.JSON(obj{"id": "cs_1", "url": "https://checkout.stripe.com/c/1"})).
		Respond("api.stripe.com/v1/refunds", httpclienttest.NewSequence(httpclienttest.FailedConnection(), httpclienttest.JSON(obj{"id": "re_1", "status": "succeeded"})))
	_, cart, form := stripeStore(t, client)
	client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+cart, form).AssertStatus(http.StatusConflict)
	client.Get("/checkout/orders/"+onlyOrder(t, ctx).Token).AssertProp("order.payment_status", "paid")

	path := "/admin/orders/" + strconv.FormatInt(onlyOrder(t, ctx).ID, 10) + "/refunds"
	owner := signIn(client, models.RoleOwner)
	owner.WithoutRedirects().PostJSON(path, obj{"key": "k", "amount": 3000}).AssertFound()
	if order := onlyOrder(t, ctx); order.RefundedTotal != 0 {
		t.Fatalf("refunded %d", order.RefundedTotal)
	}

	// The pending refund counts, so nobody can send the money twice...
	owner.PostJSON(path, obj{"key": "other", "amount": 3000}).AssertInvalid("amount")
	owner.Post(strings.TrimSuffix(path, "refunds")+"cancel", nil).AssertInvalid("order")

	client.Travel(10 * time.Minute)
	must(t, client.Tick("retry-refunds"))
	if order := onlyOrder(t, ctx); order.PaymentStatus != models.PaymentRefunded {
		t.Fatalf("status is %s", order.PaymentStatus)
	}
}

func TestLiveStripeKeysNeedAProductionStoreOnHTTPS(t *testing.T) {
	live := obj{"enabled": true, "values": obj{"secret_key": "sk_live_1", "webhook_secret": "whsec_1"}}

	for name, client := range map[string]*laraveltest.Client{
		"not in production": tests.New(t),
		"without HTTPS":     production(t, "http://example.com"),
	} {
		t.Run(name, func(t *testing.T) {
			httpclienttest.New(client).PreventStrayRequests()
			signIn(client, models.RoleOwner).PutJSON("/admin/modules/stripe", live).AssertInvalid("secret_key")
		})
	}

	client := production(t, "https://example.com")
	httpclienttest.New(client).PreventStrayRequests().Respond("api.stripe.com/v1/checkout/sessions*", httpclienttest.JSON(obj{"data": []obj{}}))
	owner := signIn(client, models.RoleOwner)

	owner.PutJSON("/admin/modules/stripe", obj{"enabled": true, "values": obj{"secret_key": "sk_live_1"}}).AssertInvalid("webhook_secret")
	owner.WithoutRedirects().PutJSON("/admin/modules/stripe", live).AssertFound()
	owner.Get("/admin").AssertProp("test_payments", []string{})
}

func TestAKeyThatStripeDoesNotAcceptIsNotSaved(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("api.stripe.com/*", httpclienttest.JSON(obj{"error": obj{"message": "Invalid API Key"}}).WithStatus(401))

	signIn(client, models.RoleOwner).
		PutJSON("/admin/modules/stripe", obj{"enabled": true, "values": obj{"secret_key": "sk_test_typo"}}).AssertInvalid("secret_key")
}

func TestStaffAreWarnedWhileAProductionStoreTakesTestPayments(t *testing.T) {
	client := production(t, "https://example.com")
	httpclienttest.New(client).Respond("api.stripe.com/*", httpclienttest.JSON(obj{}))
	enable(t, client.Context(), "stripe", module.Settings{"secret_key": "sk_test_1"})

	signIn(client, models.RoleOwner).Get("/admin").AssertProp("test_payments", []string{"Stripe"})
}

func TestOrdersWaitingForATestPaymentEndWhenTheStoreGoesLive(t *testing.T) {
	client := production(t, "https://example.com")
	ctx := client.Context()
	stripe := httpclienttest.New(client).PreventStrayRequests().
		Respond("api.stripe.com/v1/checkout/sessions?*", httpclienttest.JSON(obj{"data": []obj{}})).
		Respond("api.stripe.com/v1/checkout/sessions", httpclienttest.JSON(obj{"id": "cs_test_1", "url": "https://checkout.stripe.com/c/1"}))
	variant, cart, form := stripeStore(t, client)
	client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+cart, form).AssertStatus(http.StatusConflict)

	enable(t, ctx, "stripe", module.Settings{"secret_key": "sk_live_1"})
	client.Travel(time.Hour)
	must(t, client.Tick("expire-orders"))

	if order := onlyOrder(t, ctx); order.Status != models.OrderCanceled {
		t.Fatalf("status is %s", order.PaymentStatus)
	}
	if _, committed := level(t, ctx, variant.ID); committed != 0 {
		t.Fatalf("%d committed", committed)
	}
	stripe.AssertNotSent(func(r *httpclienttest.Request) bool { return strings.Contains(r.URL, "cs_test_1") })
}

func production(t testing.TB, address string) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{
		"APP_ENV": "production", "APP_URL": address, "APP_KEY": "base64:MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE=",
	}))
}

func TestTestPaymentsCannotRunInProduction(t *testing.T) {
	client := production(t, "http://example.com")
	signIn(client, models.RoleOwner).
		PutJSON("/admin/modules/test_payments", obj{"enabled": true, "values": obj{}}).AssertInvalid("enabled")
}
