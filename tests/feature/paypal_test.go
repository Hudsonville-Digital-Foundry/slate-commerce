package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const paypalOrder = "api-m.sandbox.paypal.com/v2/checkout/orders/PP1"

var paypalSettings = module.Settings{"client_id": "id", "client_secret": "secret", "webhook_id": "WH1"}

// fakePayPal plays PayPal's side of one order.
type fakePayPal struct {
	*httpclienttest.Fake
	status  string // Of the order.
	capture string // The status that capturing leads to.
}

func (p *fakePayPal) order() obj {
	unit := obj{}
	if p.status == "COMPLETED" {
		unit["payments"] = obj{"captures": []obj{{"id": "CAP1", "status": p.capture, "amount": obj{"currency_code": "USD", "value": "30.00"}}}}
	}

	return obj{"id": "PP1", "status": p.status, "purchase_units": []obj{unit}}
}

func newPayPal(client *laraveltest.Client) *fakePayPal {
	p := &fakePayPal{Fake: httpclienttest.New(client).PreventStrayRequests(), status: "PAYER_ACTION_REQUIRED", capture: "COMPLETED"}

	p.Respond("paypal.com/v1/oauth2/token", httpclienttest.JSON(obj{"access_token": "A1", "expires_in": 32400})).
		Respond("paypal.com/v1/notifications/webhooks/WH1", httpclienttest.JSON(obj{"event_types": []obj{{"name": "CHECKOUT.ORDER.APPROVED"}, {"name": "PAYMENT.CAPTURE.COMPLETED"}}})).
		Respond("paypal.com/v1/notifications/verify-webhook-signature", httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
			verdict := "FAILURE"
			if r.Data()["transmission_sig"] == "genuine" && r.Data()["webhook_id"] == "WH1" {
				verdict = "SUCCESS"
			}

			return httpclienttest.JSON(obj{"verification_status": verdict})
		})).
		Respond(paypalOrder+"/capture", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			if p.capture == "INSTRUMENT_DECLINED" {
				return httpclienttest.JSON(obj{"name": "UNPROCESSABLE_ENTITY", "details": []obj{{"issue": p.capture}}}).WithStatus(422)
			}
			p.status = "COMPLETED"

			return httpclienttest.JSON(p.order()).WithStatus(201)
		})).
		Respond("paypal.com/v2/payments/captures/CAP1/refund", httpclienttest.JSON(obj{"id": "REF1", "status": "COMPLETED"})).
		Respond(paypalOrder, httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			return httpclienttest.JSON(p.order())
		}))

	return p
}

func (p *fakePayPal) startsOrders() *fakePayPal {
	p.Respond("paypal.com/v2/checkout/orders", httpclienttest.JSON(obj{"id": "PP1", "links": []obj{{"rel": "self", "href": "https://api"}, {"rel": "payer-action", "href": "https://www.paypal.com/checkoutnow?token=PP1"}}}))

	return p
}

func (p *fakePayPal) assertNotCaptured() {
	p.AssertNotSent(func(r *httpclienttest.Request) bool { return strings.HasSuffix(r.URL, "/capture") })
}

// buyWithPayPal checks a cart out and leaves the shopper on PayPal's page.
func buyWithPayPal(t testing.TB, client *laraveltest.Client) (models.Variant, string) {
	t.Helper()
	ctx := client.Context()

	enable(t, ctx, "paypal", paypalSettings)
	flatRate(t, ctx, 500)
	variant := sell(t, ctx, "Shirt", 2500, 5)
	cart := newCart(t, client, variant.ID, 1)
	form := checkoutForm(3000)
	form["provider"] = "paypal"

	client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+cart, form).
		AssertStatus(http.StatusConflict).AssertHeader("X-Inertia-Location", "https://www.paypal.com/checkoutnow?token=PP1")

	return variant, cart
}

func paypalWebhook(client *laraveltest.Client, signature string, event obj) *webtest.Response {
	body, _ := json.Marshal(event)
	for name, value := range map[string]string{
		"Algo": "PAYPAL-AUTH-ALGO", "Cert": "PAYPAL-CERT-URL", "ID": "PAYPAL-TRANSMISSION-ID", "Time": "PAYPAL-TRANSMISSION-TIME",
	} {
		client = client.WithHeader(value, name)
	}

	return client.WithHeader("PAYPAL-TRANSMISSION-SIG", signature).PostJSON("/api/webhooks/payments/paypal", json.RawMessage(body))
}

var approvedEvent = obj{"event_type": "CHECKOUT.ORDER.APPROVED", "resource": obj{"id": "PP1"}}

func assertPayment(t testing.TB, ctx context.Context, status string) models.Order {
	t.Helper()

	order := onlyOrder(t, ctx)
	if order.PaymentStatus != status {
		t.Fatalf("status is %s, not %s", order.PaymentStatus, status)
	}

	return order
}

func TestPayPalTakesTheMoneyWhenTheShopperReturns(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	paypal := newPayPal(client).startsOrders()
	buyWithPayPal(t, client)

	paypal.AssertSent(func(r *httpclienttest.Request) bool {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL, "/v2/checkout/orders") {
			return false
		}

		var sent struct {
			Units []struct {
				Amount struct {
					Value     string `json:"value"`
					Breakdown struct {
						Items struct {
							Value string `json:"value"`
						} `json:"item_total"`
					} `json:"breakdown"`
				} `json:"amount"`
				Shipping struct {
					Address map[string]string `json:"address"`
				} `json:"shipping"`
			} `json:"purchase_units"`
		}
		must(t, json.Unmarshal(r.Body, &sent))
		unit := sent.Units[0]

		return unit.Amount.Value == "30.00" && unit.Amount.Breakdown.Items.Value == "30.00" && unit.Shipping.Address["country_code"] == "US" &&
			r.HasHeader("Authorization", "Bearer A1") && r.Header.Get("PayPal-Request-Id") != ""
	})

	order := assertPayment(t, ctx, models.PaymentPending)
	client.Get("/checkout/orders/"+order.Token).AssertProp("order.payment_status", "pending")
	paypal.assertNotCaptured()

	paypal.status = "APPROVED"
	client.Get("/checkout/orders/"+order.Token).AssertProp("order.payment_status", "paid")

	signIn(client, models.RoleOwner).WithoutRedirects().
		PostJSON("/admin/orders/"+strconv.FormatInt(order.ID, 10)+"/refunds", obj{"key": "k", "amount": 1000}).AssertFound()
	paypal.AssertSent(func(r *httpclienttest.Request) bool {
		return strings.HasSuffix(r.URL, "/CAP1/refund") && strings.Contains(string(r.Body), `"value":"10.00"`) && r.Header.Get("PayPal-Request-Id") != ""
	})
	if order := onlyOrder(t, ctx); order.RefundedTotal != 1000 {
		t.Fatalf("refunded %d", order.RefundedTotal)
	}
}

func TestPayPalTakesTheMoneyWhenTheShopperClosesThePage(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	paypal := newPayPal(client).startsOrders()
	buyWithPayPal(t, client)

	// A webhook that lies about the approval changes nothing...
	paypalWebhook(client, "genuine", approvedEvent).AssertNoContent()
	assertPayment(t, ctx, models.PaymentPending)
	paypal.assertNotCaptured()

	paypal.status = "APPROVED"
	paypalWebhook(client, "forged", approvedEvent).AssertBadRequest()
	client.PostJSON("/api/webhooks/payments/paypal", approvedEvent).AssertBadRequest()
	assertPayment(t, ctx, models.PaymentPending)

	paypalWebhook(client, "genuine", approvedEvent).AssertNoContent()
	paypalWebhook(client, "genuine", approvedEvent).AssertNoContent()
	assertPayment(t, ctx, models.PaymentPaid)
}

func TestAPayPalPaymentUnderReviewKeepsItsStockUntilPayPalDecides(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	paypal := newPayPal(client).startsOrders()
	variant, cart := buyWithPayPal(t, client)

	paypal.status, paypal.capture = "APPROVED", "PENDING"
	paypalWebhook(client, "genuine", approvedEvent).AssertNoContent()
	assertPayment(t, ctx, models.PaymentPending)

	form := checkoutForm(3000)
	form["provider"] = "paypal"
	client.PostJSON("/checkout/"+cart, form).AssertInvalid("cart")

	client.Travel(time.Hour)
	if err := client.Tick("expire-orders"); err == nil {
		t.Fatal("an order whose payment is under review was canceled")
	}
	assertPayment(t, ctx, models.PaymentPending)
	if _, committed := level(t, ctx, variant.ID); committed != 1 {
		t.Fatalf("%d committed", committed)
	}

	paypal.capture = "COMPLETED"
	paypalWebhook(client, "genuine", obj{
		"event_type": "PAYMENT.CAPTURE.COMPLETED",
		"resource":   obj{"id": "CAP1", "supplementary_data": obj{"related_ids": obj{"order_id": "PP1"}}},
	}).AssertNoContent()
	assertPayment(t, ctx, models.PaymentPaid)
}

func TestAShopperWhosePayPalPaymentIsDeclinedCanTryAgain(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	paypal := newPayPal(client).startsOrders()
	buyWithPayPal(t, client)
	page := "/checkout/orders/" + onlyOrder(t, ctx).Token

	paypal.status, paypal.capture = "APPROVED", "INSTRUMENT_DECLINED"
	client.Get(page).AssertProp("order.payment_status", "pending").AssertProp("payment_url", "https://www.paypal.com/checkoutnow?token=PP1")

	paypal.capture = "COMPLETED"
	client.Get(page).AssertProp("order.payment_status", "paid")
}

func TestACanceledPayPalOrderIsNeverCharged(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	paypal := newPayPal(client).startsOrders()
	variant, _ := buyWithPayPal(t, client)
	order := onlyOrder(t, ctx)

	client.Travel(time.Hour)
	must(t, client.Tick("expire-orders"))
	assertPayment(t, ctx, models.PaymentCanceled)
	if _, committed := level(t, ctx, variant.ID); committed != 0 {
		t.Fatalf("%d committed", committed)
	}

	// PayPal still lets the shopper approve it, and a request that read the
	// order before it was canceled may only now ask about the payment...
	paypal.status = "APPROVED"
	_, err := checkout.Settle(ctx, order)
	must(t, err)
	paypalWebhook(client, "genuine", approvedEvent).AssertNoContent()
	assertPayment(t, ctx, models.PaymentCanceled)
	paypal.assertNotCaptured()
}

func TestAnAddressThatPayPalRefusesDoesNotLoseTheSale(t *testing.T) {
	client := tests.New(t)
	paypal := newPayPal(client)
	paypal.Respond("paypal.com/v2/checkout/orders", httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
		if strings.Contains(string(r.Body), "SET_PROVIDED_ADDRESS") {
			return httpclienttest.JSON(obj{"details": []obj{{"field": "/purchase_units/@reference_id=='default'/shipping/address/postal_code", "issue": "POSTAL_CODE_REQUIRED"}}}).WithStatus(422)
		}

		return httpclienttest.JSON(obj{"id": "PP1", "links": []obj{{"rel": "payer-action", "href": "https://www.paypal.com/checkoutnow?token=PP1"}}})
	}))

	buyWithPayPal(t, client)
}

func TestAPayPalTokenThatEndedEarlyIsReplaced(t *testing.T) {
	client := tests.New(t)
	fake := httpclienttest.New(client).PreventStrayRequests().
		Respond("paypal.com/v1/oauth2/token", httpclienttest.NewSequence(
			httpclienttest.JSON(obj{"access_token": "old", "expires_in": 32400}),
			httpclienttest.JSON(obj{"access_token": "new", "expires_in": 32400}),
		)).
		Respond("paypal.com/v1/notifications/webhooks/WH1", httpclienttest.JSON(obj{"event_types": []obj{{"name": "*"}}})).
		Respond("paypal.com/v2/checkout/orders", httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
			if !r.HasHeader("Authorization", "Bearer new") {
				return httpclienttest.JSON(obj{"error": "invalid_token"}).WithStatus(401)
			}

			return httpclienttest.JSON(obj{"id": "PP1", "links": []obj{{"rel": "payer-action", "href": "https://www.paypal.com/checkoutnow?token=PP1"}}})
		}))

	buyWithPayPal(t, client)
	fake.AssertSent(func(r *httpclienttest.Request) bool { return r.HasHeader("Authorization", "Bearer new") })
}

func TestPayPalSettingsAreCheckedBeforeTheyAreSaved(t *testing.T) {
	values := func(change obj) obj {
		all := obj{"environment": "live", "client_id": "id", "client_secret": "secret", "webhook_id": "WH1"}
		for key, value := range change {
			all[key] = value
		}

		return obj{"enabled": true, "values": all}
	}

	t.Run("live payments need production", func(t *testing.T) {
		client := tests.New(t)
		newPayPal(client)
		signIn(client, models.RoleOwner).PutJSON("/admin/modules/paypal", values(nil)).AssertInvalid("environment")
	})

	t.Run("a wrong secret", func(t *testing.T) {
		client := tests.New(t)
		httpclienttest.New(client).Respond("paypal.com/v1/oauth2/token", httpclienttest.JSON(obj{"error": "invalid_client"}).WithStatus(401))
		signIn(client, models.RoleOwner).PutJSON("/admin/modules/paypal", values(obj{"environment": "sandbox"})).AssertInvalid("client_secret")
	})

	client := production(t, "https://example.com")
	paypal := newPayPal(client)
	paypal.Respond("paypal.com/v1/notifications/webhooks/WH2", httpclienttest.JSON(obj{"event_types": []obj{{"name": "PAYMENT.CAPTURE.COMPLETED"}}})).
		Respond("paypal.com/v1/notifications/webhooks/WH3", httpclienttest.JSON(obj{"name": "INVALID_RESOURCE_ID"}).WithStatus(404))
	owner := signIn(client, models.RoleOwner)

	for _, webhook := range []string{"", "WH2", "WH3"} {
		owner.PutJSON("/admin/modules/paypal", values(obj{"webhook_id": webhook})).AssertInvalid("webhook_id")
	}

	owner.WithoutRedirects().PutJSON("/admin/modules/paypal", values(obj{"environment": "sandbox"})).AssertFound()
	owner.Get("/admin").AssertProp("test_payments", []string{"PayPal"})
	owner.WithoutRedirects().PutJSON("/admin/modules/paypal", values(nil)).AssertFound()
	owner.Get("/admin").AssertProp("test_payments", []string{})
	paypal.AssertSent(func(r *httpclienttest.Request) bool { return strings.HasPrefix(r.URL, "https://api-m.paypal.com/") })
}
