package feature_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/plans"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const aDay = 24 * time.Hour

// addPlan offers a product every month for 10% less.
func addPlan(t testing.TB, ctx context.Context, variant models.Variant, only bool) models.SubscriptionPlan {
	t.Helper()
	must(t, plans.Save(ctx, models.SubscriptionPlan{Name: "Monthly", Unit: "month", Count: 1, PercentOff: 1000, Active: true}))
	plan, err := model.Query[models.SubscriptionPlan]().OrderByDesc("id").First(ctx)
	must(t, err)
	choosePlans(t, ctx, variant, only, plan.ID)

	return plan
}

func choosePlans(t testing.TB, ctx context.Context, variant models.Variant, only bool, ids ...int64) {
	t.Helper()
	found, err := model.Find[models.Product](ctx, variant.ProductID)
	must(t, err)
	products := []models.Product{found}
	must(t, catalog.Load(ctx, products, "collections"))
	input := catalog.Describe(products[0])
	input.PlanIDs, input.SubscriptionOnly = append([]int64{}, ids...), only
	_, err = catalog.Save(ctx, input)
	must(t, err)
}

// planCart fills a cart with a subscription, at the address of a store.
func planCart(t testing.TB, client *laraveltest.Client, shop string, variantID, planID, quantity int64) string {
	t.Helper()
	token := client.PostJSON(shop+api+"/carts", obj{}).AssertCreated().JSON[obj]()["token"].(string)
	client.PostJSON(shop+api+"/carts/"+token+"/items", obj{"variant_id": variantID, "quantity": quantity, "plan_id": planID}).AssertOK()

	return token
}

func agreed(total int64) obj {
	form := checkoutForm(total)
	form["agrees_to_renew"] = true

	return form
}

// subscribe buys coffee for $20 every month, less 10%, with $5 delivery.
func subscribe(t testing.TB, client *laraveltest.Client, stock int64, card string) (models.Variant, models.Subscription) {
	t.Helper()
	ctx := client.Context()
	enable(t, ctx, "subscriptions", nil)
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 500)
	coffee := sell(t, ctx, "Coffee", 2000, stock)
	plan := addPlan(t, ctx, coffee, false)

	res := client.WithoutRedirects().WithHeader("X-Inertia", "true").
		PostJSON("/checkout/"+planCart(t, client, "", coffee.ID, plan.ID, 1), agreed(2300)).AssertStatus(http.StatusConflict)
	pay(client, strings.TrimPrefix(res.Header.Get("X-Inertia-Location"), "http://localhost:8000"), card)
	client.Get("/checkout/orders/" + onlyOrder(t, ctx).Token).AssertOK()
	deliverEvents(t, client)

	return coffee, theSubscription(t, client.Context())
}

func theSubscription(t testing.TB, ctx context.Context) models.Subscription {
	t.Helper()
	found, err := model.Query[models.Subscription]().With("items").First(ctx)
	must(t, err)

	return found
}

// renew runs the work of a later moment.
func renew(t testing.TB, client *laraveltest.Client, after time.Duration) models.Subscription {
	t.Helper()
	client.Travel(after)
	must(t, client.Tick("module:subscriptions:renew"))
	deliverEvents(t, client)

	return theSubscription(t, client.Context())
}

func untilNext(client *laraveltest.Client, s models.Subscription) time.Duration {
	return s.NextAt.Sub(date.Now(client.Context()))
}

func orderCount(t testing.TB, ctx context.Context, status string) int64 {
	t.Helper()
	count, err := model.Query[models.Order]().WhereEq("status", status).Count(ctx)
	must(t, err)

	return int64(count)
}

func told(sent *mailtest.Fake, title string) {
	sent.AssertSent(func(m mails.Subscription, email *mail.Email) bool {
		return strings.Contains(m.Title, title) && strings.Contains(email.HTML, "/subscriptions/"+m.Subscription.Token)
	})
}

func TestAShopperSubscribesToAProduct(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 500)
	coffee := sell(t, ctx, "Coffee", 2000, 10)
	plan := addPlan(t, ctx, coffee, false)

	client.GetJSON(api+"/products/coffee").AssertJSONCount("subscription_plans", 0)
	enable(t, ctx, "subscriptions", nil)
	client.GetJSON(api+"/products/coffee").AssertJSONPath("subscription_plans.0.every", "every month").
		AssertJSONPath("subscription_plans.0.percent_off", 1000).AssertJSONPath("subscription_only", false)

	// The same coffee once, and every month, are two lines...
	cart := planCart(t, client, "", coffee.ID, plan.ID, 1)
	client.PostJSON(api+"/carts/"+cart+"/items", obj{"variant_id": coffee.ID, "quantity": 1}).AssertOK().
		AssertJSONCount("lines", 2).AssertJSONPath("subtotal", 3800).AssertJSONCount("renewals", 1).AssertJSONPath("renewals.0.subtotal", 1800)
	client.PutJSON(api+"/carts/"+cart+"/items", obj{"variant_id": coffee.ID, "quantity": 0}).AssertOK().
		AssertJSONCount("lines", 1).AssertJSONPath("lines.0.plan.every", "every month")
	client.PostJSON(api+"/carts/"+cart+"/items", obj{"variant_id": coffee.ID, "quantity": 1, "plan_id": 999}).AssertInvalid("plan_id")

	client.PostJSON("/checkout/"+cart, checkoutForm(2300)).AssertInvalid("agrees_to_renew")
	res := client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+cart, agreed(2300)).AssertStatus(http.StatusConflict)
	pay(client, strings.TrimPrefix(res.Header.Get("X-Inertia-Location"), "http://localhost:8000"), "yes")

	// The page after paying knows it before the event was handled, and it starts once...
	order := onlyOrder(t, ctx)
	client.Get("/checkout/orders/"+order.Token).AssertPropCount("subscriptions", 1).AssertProp("subscriptions.0.every", "every month")
	deliverEvents(t, client)
	client.AssertDatabaseCount("subscriptions", 1)

	order = onlyOrder(t, ctx)
	s := theSubscription(t, client.Context())
	if !s.NextAt.Equal(s.Interval().Next(*order.PaidAt, *order.PaidAt)) || s.Items[0].Price != 1800 || s.CardLabel != "Test card" {
		t.Errorf("subscription: %+v", s)
	}
	sent.AssertSentTimes[mails.Subscription](1)
	sent.AssertSent(func(m mails.Subscription, email *mail.Email) bool {
		return email.HasTo("shopper@example.com") && strings.Contains(email.HTML, "every month") && strings.Contains(email.HTML, "Coffee") &&
			m.Total == "23.00 USD" && strings.Contains(email.HTML, "cancel")
	})
}

func TestSomeProductsOnlyComeAsASubscription(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	coffee := sell(t, ctx, "Coffee", 2000, 10)
	early := newCart(t, client, coffee.ID, 1)
	addPlan(t, ctx, coffee, true)

	// Without the module it's sold as usual...
	client.GetJSON(api+"/carts/"+early).AssertJSONCount("problems", 0)
	enable(t, ctx, "subscriptions", nil)
	client.GetJSON(api+"/products/coffee").AssertJSONPath("subscription_only", true)
	client.GetJSON(api+"/carts/"+early).AssertJSONPath("problems.0.field", "cart")
	late := client.PostJSON(api+"/carts", obj{}).JSON[obj]()["token"].(string)
	client.PostJSON(api+"/carts/"+late+"/items", obj{"variant_id": coffee.ID, "quantity": 1}).AssertInvalid("plan_id")
}

func TestASubscriptionPlacesAndPaysForOrders(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	coffee, s := subscribe(t, client, 10, "yes")

	client.Travel(untilNext(client, s) - 4*aDay)
	must(t, client.Tick("module:subscriptions:announce"))
	deliverEvents(t, client)
	sent.AssertSentTimes[mails.Subscription](1)
	client.Travel(aDay)
	must(t, client.Tick("module:subscriptions:announce"))
	must(t, client.Tick("module:subscriptions:announce"))
	deliverEvents(t, client)
	sent.AssertSentTimes[mails.Subscription](2)
	told(sent, "Your next order is on")

	// The price that they agreed to stays, whatever the product costs now...
	_, err := db.Exec(ctx, "update variants set price = 9900 where id = ?", coffee.ID)
	must(t, err)
	must(t, client.Tick("module:subscriptions:renew"))
	client.AssertDatabaseCount("orders", 1)

	first := s.NextAt
	s = renew(t, client, untilNext(client, s))
	order := onlyOrder(t, client.Context())
	if order.PaymentStatus != models.PaymentPaid || order.Total != 2300 || order.SubscriptionID == nil || order.ShippingAddress.V.City != "Hudsonville" {
		t.Fatalf("order: %+v", order)
	}
	if !s.NextAt.Equal(s.Interval().Next(s.AnchorAt, first)) || s.TryAt != nil {
		t.Errorf("next at %s, try at %v", s.NextAt, s.TryAt)
	}
	if _, committed := level(t, ctx, coffee.ID); committed != 2 {
		t.Errorf("%d committed", committed)
	}
	sent.AssertSent(func(m mails.Order, email *mail.Email) bool {
		return m.Order.ID == order.ID && strings.Contains(email.HTML, "/subscriptions/"+s.Token)
	})
	client.Get("/checkout/orders/"+order.Token).AssertPropCount("subscriptions", 1)

	// A server that was off for months doesn't send everything at once...
	s = renew(t, client, 100*aDay)
	client.AssertDatabaseCount("orders", 3)
	if !s.NextAt.After(date.Now(client.Context())) {
		t.Errorf("next at %s", s.NextAt)
	}
	renew(t, client, time.Hour)
	client.AssertDatabaseCount("orders", 3)
	client.AssertDatabaseCount("subscriptions", 1)
}

func TestADeclinedCardIsTriedAgainAndThenPauses(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	coffee, s := subscribe(t, client, 10, "declined_later")

	s = renew(t, client, untilNext(client, s))
	if s.Trouble != models.TroubleCard || s.Attempts != 1 || orderCount(t, ctx, models.OrderCanceled) != 1 {
		t.Fatalf("subscription: %+v", s)
	}
	if _, committed := level(t, ctx, coffee.ID); committed != 1 {
		t.Errorf("%d committed", committed)
	}
	told(sent, "Your card didn't go through")

	renew(t, client, aDay-time.Minute)
	client.AssertDatabaseCount("orders", 2)
	renew(t, client, time.Minute)
	renew(t, client, 3*aDay)
	s = renew(t, client, 5*aDay)
	if s.Status != models.SubscriptionPaused || s.TryAt != nil || orderCount(t, ctx, models.OrderCanceled) != 4 {
		t.Fatalf("subscription: %+v", s)
	}
	told(sent, "We paused your subscription")
	renew(t, client, 60*aDay)
	client.AssertDatabaseCount("orders", 5)

	// Another card gets it going again right away...
	page := client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/subscriptions/"+s.Token+"/card", obj{}).
		AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Location")
	client.WithoutRedirects().PostJSON(strings.TrimPrefix(page, "http://localhost:8000"), obj{"pay": "yes"}).AssertRedirectContains("/subscriptions/" + s.Token)
	client.Get("/subscriptions/"+s.Token).AssertProp("subscription.status", "active").AssertProp("subscription.card_label", "Test card").
		AssertProp("subscription.trouble", "")
	s = renew(t, client, 0)
	if s.Trouble != "" || s.Attempts != 0 || onlyOrder(t, client.Context()).PaymentStatus != models.PaymentPaid {
		t.Fatalf("subscription: %+v", s)
	}
	told(sent, "Your subscription has a new card")
}

func TestAnAgreedPriceKeepsTheTaxInIt(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	taxRate(t, ctx, "VAT", "", 200_000)
	includeTax(t, client)
	_, s := subscribe(t, client, 10, "yes")

	signIn(client, models.RoleOwner).WithoutRedirects().PutJSON("/admin/settings/taxes", obj{"prices_include_tax": false}).AssertFound()
	client.Get("/subscriptions/"+s.Token).AssertProp("total", 2300).AssertProp("subscription.taxes_included", true)
	renew(t, client, untilNext(client, s))

	order := onlyOrder(t, client.Context())
	if order.SubscriptionID == nil || order.PaymentStatus != models.PaymentPaid || !order.TaxesIncluded || order.Total != 2300 || order.TaxTotal != 383 {
		t.Fatalf("order: %+v", order)
	}
}

func TestASubscriptionToABundleTakesWhatIsInIt(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	mug, tea := sell(t, ctx, "Mug", 1000, 10), sell(t, ctx, "Tea", 500, 5)
	_, s := subscribe(t, client, 10, "yes")
	set := bundleOf(t, ctx, "Tea box", 2000, in(mug, 1), in(tea, 2))
	must(t, model.Update(ctx, &s.Items[0], db.Values{"variant_id": set.ID}))

	renew(t, client, untilNext(client, s))
	if order := onlyOrder(t, client.Context()); order.SubscriptionID == nil || order.PaymentStatus != models.PaymentPaid {
		t.Fatalf("order: %+v", order)
	}
	if mugs, teas := available(t, ctx, mug), available(t, ctx, tea); mugs != 9 || teas != 3 {
		t.Fatalf("%d mugs and %d teas left", mugs, teas)
	}

	s = renew(t, client, untilNext(client, theSubscription(t, client.Context())))
	s = renew(t, client, untilNext(client, s))
	if s.Trouble != models.TroubleGoods || available(t, ctx, tea) != 1 {
		t.Fatalf("subscription: %+v", s)
	}
}

func TestAnOrderWaitsForItsGoods(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	coffee, s := subscribe(t, client, 1, "yes")

	s = renew(t, client, untilNext(client, s))
	s = renew(t, client, aDay)
	if s.Trouble != models.TroubleGoods || s.Status != models.SubscriptionActive {
		t.Fatalf("subscription: %+v", s)
	}
	client.AssertDatabaseCount("orders", 1)
	told(sent, "running late")
	sent.AssertSentTimes[mails.Subscription](2)

	must(t, inventory.SetOnHand(ctx, 5, inventory.Movement{VariantID: coffee.ID, LocationID: mainLocation(t, ctx), Key: "delivery"}))
	s = renew(t, client, aDay)
	if s.Trouble != "" || onlyOrder(t, client.Context()).PaymentStatus != models.PaymentPaid {
		t.Fatalf("subscription: %+v", s)
	}
}

func TestCustomersLookAfterTheirSubscription(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	_, s := subscribe(t, client, 10, "yes")
	page := "/subscriptions/" + s.Token
	browser := client.WithoutRedirects()

	client.Get(page).AssertOK().AssertInertia("Subscriptions/Show").AssertProp("total", 2300).AssertProp("subscription.items.0.title", "Coffee").
		AssertHeader("Referrer-Policy", "no-referrer")
	customer(t, client, "shopper@example.com").GetJSON(api+"/account/subscriptions").AssertOK().
		AssertJSONPath("data.0.every", "every month").AssertJSONPath("data.0.url", "http://localhost:8000"+page)

	address := obj{"first_name": "Robin", "last_name": "Vale", "address1": "2 Oak St", "city": "Zeeland", "region": "MI", "postal_code": "49464", "country": "US"}
	browser.PutJSON(page+"/address", obj{"address": address}).AssertFound()
	address["address1"] = ""
	browser.PutJSON(page+"/address", obj{"address": address}).AssertInvalid("address.address1")

	browser.PostJSON(page+"/skips", obj{}).AssertFound()
	skipped := theSubscription(t, ctx)
	if !skipped.NextAt.Equal(s.Interval().Next(s.AnchorAt, s.NextAt)) {
		t.Errorf("next at %s", skipped.NextAt)
	}
	renew(t, client, untilNext(client, s))
	client.AssertDatabaseCount("orders", 1)

	browser.PostJSON(page+"/pause", obj{}).AssertFound()
	browser.PostJSON(page+"/skips", obj{}).AssertInvalid("subscription")
	renew(t, client, 70*aDay)
	client.AssertDatabaseCount("orders", 1)
	browser.DeleteJSON(page+"/pause", nil).AssertFound()
	resumed := renew(t, client, 0)
	client.AssertDatabaseCount("orders", 1)
	if !resumed.NextAt.After(date.Now(client.Context())) {
		t.Errorf("next at %s", resumed.NextAt)
	}
	renew(t, client, untilNext(client, resumed))
	if order := onlyOrder(t, client.Context()); order.ShippingAddress.V.City != "Zeeland" || order.PaymentStatus != models.PaymentPaid {
		t.Errorf("order: %+v", order)
	}

	// They can always cancel, even while subscriptions are switched off...
	must(t, module.From(ctx).Configure(ctx, "subscriptions", false, nil))
	browser.PostJSON(page+"/cancellation", obj{}).AssertFound()
	browser.PostJSON(page+"/cancellation", obj{}).AssertInvalid("subscription")
	enable(t, ctx, "subscriptions", nil)
	deliverEvents(t, client)
	renew(t, client, 90*aDay)
	client.AssertDatabaseCount("orders", 2)
	for _, title := range []string{"new address", "We'll skip", "is paused", "back on", "is canceled"} {
		told(sent, title)
	}
}

func TestASubscriptionBelongsToItsStore(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	enable(t, ctx, "subscriptions", nil)
	enable(t, ctx, "test_payments", nil)
	second, there := secondStore(t, client)
	must(t, model.Create(ctx, &models.ShippingRate{StoreID: second.ID, Name: "Crate", Amount: 500, Active: true}))
	cola := sell(t, there, "Cola", 2000, 10)
	plan := addPlan(t, there, cola, false)

	page := client.WithoutRedirects().WithHeader("X-Inertia", "true").
		PostJSON(sodas+"/checkout/"+planCart(t, client, sodas, cola.ID, plan.ID, 1), agreed(2300)).AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Location")
	pay(client, page, "yes")
	client.Get(sodas + "/checkout/orders/" + onlyOrder(t, ctx).Token).AssertOK()
	deliverEvents(t, client)

	s := renew(t, client, untilNext(client, theSubscription(t, ctx)))
	if order := onlyOrder(t, client.Context()); order.SubscriptionID == nil || order.StoreID != second.ID || order.Total != 2300 {
		t.Fatalf("order: %+v", order)
	}
	client.Get(sodas + "/subscriptions/" + s.Token).AssertOK()
	client.Get("/subscriptions/" + s.Token).AssertNotFound()
	sent.AssertSent(func(_ mails.Subscription, email *mail.Email) bool {
		return email.From.Email == "hello@sodas.example.com" && strings.Contains(email.HTML, sodas+"/subscriptions/")
	})
}

func TestStaffLookAfterPlansAndSubscriptions(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	coffee, s := subscribe(t, client, 10, "yes")
	manager := signIn(client, models.RoleManager)
	browser := manager.WithoutRedirects()

	browser.PostJSON("/admin/subscription-plans", obj{"name": "Weekly", "unit": "week", "count": 1, "active": true}).AssertFound()
	browser.PostJSON("/admin/subscription-plans", obj{"name": "Free", "unit": "week", "count": 1, "percent_off": 10000}).AssertInvalid("percent_off")
	manager.Get("/admin/subscription-plans").AssertPropCount("plans", 2).AssertProp("products."+text(s.SubscriptionPlanID), 1)
	manager.Get("/admin/products/"+text(coffee.ProductID)).AssertPropCount("plans", 2).AssertPropCount("product.plan_ids", 1)

	path := "/admin/subscriptions/" + text(s.ID)
	manager.Get("/admin/subscriptions").AssertPropCount("rows", 1).AssertProp("rows.0.lines.0.title", "Coffee")
	manager.Get("/admin/subscriptions?status=troubled").AssertPropCount("rows", 0)
	manager.Get("/admin/subscriptions?search=shopper").AssertPropCount("rows", 1)
	browser.PostJSON(path+"/skips", obj{}).AssertFound()
	browser.PostJSON(path+"/pause", obj{}).AssertFound()
	browser.DeleteJSON(path+"/pause", nil).AssertFound()
	manager.Get(path).AssertOK().AssertPropCount("subscription.events", 4).AssertPropCount("orders", 1).AssertPropMissing("subscription.token")

	// Subscriptions go on without their plan, though nobody can choose it anymore...
	browser.DeleteJSON("/admin/subscription-plans/"+text(s.SubscriptionPlanID), nil).AssertFound()
	client.GetJSON(api+"/products/coffee").AssertJSONCount("subscription_plans", 0)
	renew(t, client, untilNext(client, theSubscription(t, ctx)))
	client.AssertDatabaseCount("orders", 2)

	browser.PostJSON(path+"/cancellation", obj{}).AssertFound()
	signIn(client, models.RoleFulfillment).Get("/admin/subscriptions").AssertForbidden()
	must(t, module.From(ctx).Configure(ctx, "subscriptions", false, nil))
	manager.Get("/admin/subscriptions").AssertNotFound()
}

// stripeCards is a Stripe that keeps a card, and charges it as told.
func stripeCards(client *laraveltest.Client, charge func() httpclienttest.Answer, charged func() []obj) *httpclienttest.Fake {
	card := obj{"customer": "cus_1", "payment_method": obj{"id": "pm_1", "card": obj{"brand": "visa", "last4": "4242"}}}

	return httpclienttest.New(client).PreventStrayRequests().
		Respond("api.stripe.com/v1/checkout/sessions?limit=1", httpclienttest.JSON(obj{"data": []obj{}})).
		Respond("api.stripe.com/v1/checkout/sessions/cs_1?expand*", httpclienttest.JSON(obj{"id": "cs_1", "status": "complete", "payment_intent": card})).
		Respond(stripeSession, httpclienttest.JSON(obj{"id": "cs_1", "status": "complete", "payment_status": "paid", "amount_total": 2300, "currency": "usd", "payment_intent": "pi_0"})).
		Respond("api.stripe.com/v1/checkout/sessions", httpclienttest.JSON(obj{"id": "cs_1", "url": "https://checkout.stripe.com/c/1"})).
		Respond("api.stripe.com/v1/payment_intents?*", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			return httpclienttest.JSON(obj{"data": charged()})
		})).
		Respond("api.stripe.com/v1/payment_intents", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer { return charge() }))
}

func subscribeWithStripe(t testing.TB, client *laraveltest.Client) models.Subscription {
	t.Helper()
	ctx := client.Context()
	enable(t, ctx, "subscriptions", nil)
	enable(t, ctx, "stripe", module.Settings{"secret_key": "sk_test_1", "webhook_secret": "whsec_1"})
	flatRate(t, ctx, 500)
	coffee := sell(t, ctx, "Coffee", 2000, 10)
	form := agreed(2300)
	form["provider"] = "stripe"
	cart := planCart(t, client, "", coffee.ID, addPlan(t, ctx, coffee, false).ID, 1)
	client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+cart, form).AssertStatus(http.StatusConflict)
	client.Get("/checkout/orders/"+onlyOrder(t, ctx).Token).AssertPropCount("subscriptions", 1)

	return theSubscription(t, ctx)
}

func chargedOnce(t testing.TB, stripe *httpclienttest.Fake) {
	t.Helper()
	charges := 0
	for _, r := range stripe.Sent() {
		if r.Data()["payment_method"] == "pm_1" {
			charges++
		}
	}
	if charges != 1 {
		t.Fatalf("Stripe was asked to charge the card %d times", charges)
	}
}

func TestStripeKeepsAndChargesTheCard(t *testing.T) {
	client := tests.New(t).Freeze()
	answer := httpclienttest.FailedConnection()
	made := []obj{}
	stripe := stripeCards(client, func() httpclienttest.Answer { return answer }, func() []obj { return made })
	s := subscribeWithStripe(t, client)
	if s.Card != "cus_1/pm_1" || s.CardLabel != "Visa ending in 4242" {
		t.Fatalf("card %s, %s", s.Card, s.CardLabel)
	}
	stripe.AssertSent(func(r *httpclienttest.Request) bool {
		return r.Data()["payment_intent_data[setup_future_usage]"] == "off_session" && r.Data()["customer_creation"] == "always" &&
			r.Data()["wallet_options[link][display]"] == "never"
	})

	// Nobody knows whether they paid, so the order waits and isn't placed again...
	client.Travel(untilNext(client, s))
	if err := client.Tick("module:subscriptions:renew"); err == nil {
		t.Error("staff don't hear that Stripe didn't answer")
	}
	order := onlyOrder(t, client.Context())
	if order.Status != models.OrderPending {
		t.Fatalf("status is %s", order.Status)
	}
	page := "/subscriptions/" + s.Token
	client.Get(page).AssertProp("charging", true)
	client.WithoutRedirects().PostJSON(page+"/skips", obj{}).AssertInvalid("subscription")
	signIn(client, models.RoleOwner).PostJSON("/admin/orders/"+text(order.ID)+"/cancel", obj{}).AssertInvalid("cart")
	client.WithoutRedirects().PostJSON(page+"/pause", obj{}).AssertFound()
	must(t, client.Tick("module:subscriptions:renew"))

	// It had worked after all, and is found instead of charged again...
	chargedOnce(t, stripe)
	made = []obj{{"id": "pi_1", "status": "succeeded", "amount": 2300, "currency": "usd", "metadata": obj{"slate_charge": "order-" + order.Token}}}
	s = renew(t, client, 10*time.Minute)
	chargedOnce(t, stripe)
	if order = onlyOrder(t, client.Context()); order.PaymentStatus != models.PaymentPaid || s.Status != models.SubscriptionPaused || s.Trouble != "" {
		t.Fatalf("order: %+v, subscription: %+v", order, s)
	}
	client.AssertDatabaseHas("payments", db.Values{"order_id": order.ID, "ref": "pi_1", "status": "paid"})
	client.AssertDatabaseCount("orders", 2)

}

func TestStripeSaysWhoseFaultARefusedChargeIs(t *testing.T) {
	client := tests.New(t).Freeze()
	refusal := func(status int, code string) httpclienttest.Answer {
		return httpclienttest.JSON(obj{"error": obj{"code": code, "message": "No."}}).WithStatus(status)
	}
	answer := refusal(http.StatusUnauthorized, "")
	stripeCards(client, func() httpclienttest.Answer { return answer }, func() []obj { return nil })
	sent := mailtest.New(client)
	s := subscribeWithStripe(t, client)

	client.Travel(untilNext(client, s))
	if err := client.Tick("module:subscriptions:renew"); err == nil {
		t.Error("staff don't hear that the key doesn't work")
	}
	deliverEvents(t, client)
	if s = theSubscription(t, client.Context()); s.Trouble != models.TroubleOther || s.Attempts != 0 {
		t.Fatalf("subscription: %+v", s)
	}
	client.Get("/subscriptions/"+s.Token).AssertProp("subscription.problem", "")
	sent.AssertSentTimes[mails.Subscription](1)

	answer = refusal(http.StatusPaymentRequired, "authentication_required")
	if s = renew(t, client, aDay); s.Trouble != models.TroubleCard || s.Attempts != 1 {
		t.Fatalf("subscription: %+v", s)
	}
	told(sent, "Your card didn't go through")
}

func TestIntervalsKeepToTheirDay(t *testing.T) {
	day := func(text string) time.Time {
		at, err := time.Parse(time.DateOnly, text)
		must(t, err)

		return at
	}

	for _, test := range []struct {
		unit         string
		count        int
		start, later string
		want         string
	}{
		{"month", 1, "2027-01-31", "2027-01-31", "2027-02-28"},
		{"month", 1, "2027-01-31", "2027-02-28", "2027-03-31"},
		{"month", 3, "2026-11-30", "2026-11-30", "2027-02-28"},
		{"year", 1, "2028-02-29", "2028-02-29", "2029-02-28"},
		{"week", 2, "2026-12-26", "2027-02-01", "2027-02-06"},
		{"day", 10, "2026-12-26", "2026-12-26", "2027-01-05"},
	} {
		got := models.Interval{Unit: test.unit, Count: test.count}.Next(day(test.start), day(test.later))
		if !got.Equal(day(test.want)) {
			t.Errorf("%d %s after %s from %s is %s", test.count, test.unit, test.later, test.start, got.Format(time.DateOnly))
		}
	}
}
