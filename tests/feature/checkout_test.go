package feature_test

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// place checks a cart out and returns the test payment page.
func place(t testing.TB, client *laraveltest.Client, cart string, total int64) string {
	t.Helper()

	res := client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+cart, checkoutForm(total))
	res.AssertStatus(409)

	return strings.TrimPrefix(res.Header.Get("X-Inertia-Location"), "http://localhost:8000")
}

func pay(client *laraveltest.Client, page, answer string) {
	client.WithoutRedirects().Post(page, url.Values{"pay": {answer}}).AssertRedirectContains("/checkout/orders/")
}

func TestAShopperBuysAProduct(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 500)
	must(t, model.Create(ctx, &models.TaxRate{Name: "Sales tax", Country: "US", Region: "MI", RatePPM: 60_000}))
	shirt := sell(t, ctx, "Shirt", 2500, 5)

	cart := newCart(t, client, shirt.ID, 2)
	client.Get("/checkout/"+cart).AssertOK().AssertInertia("Checkout/Show").AssertProp("quote.subtotal", 5000)

	page := place(t, client, cart, 5000+500+300)
	if onHand, committed := level(t, ctx, shirt.ID); onHand != 5 || committed != 2 {
		t.Fatalf("after placing: %d on hand, %d committed", onHand, committed)
	}

	client.Get(page).AssertOK().AssertSee("58.00 USD")
	pay(client, page, "yes")

	order := onlyOrder(t, ctx)
	client.Get("/checkout/orders/"+order.Token).AssertOK().AssertProp("order.payment_status", "paid")
	client.GetJSON("/api/storefront/carts/"+cart).AssertJSONPath("completed", true)
	client.PostJSON("/api/storefront/carts/"+cart+"/items", obj{"variant_id": shirt.ID, "quantity": 1}).AssertInvalid("cart")

	must(t, client.Tick("deliver-events"))
	must(t, client.Tick("deliver-events"))
	sent.AssertSentTimes[mails.Order](1)

	// The order's own page settles it, and looking again changes nothing...
	order = onlyOrder(t, ctx)
	if order.Total != 5800 || order.TaxTotal != 300 || order.ShippingMethod != "Standard" || order.PaidAt == nil {
		t.Fatalf("order: %+v", order)
	}
}

func TestStockIsGivenBackWhenAShopperDoesNotPay(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	shirt := sell(t, ctx, "Shirt", 2500, 1)

	cart := newCart(t, client, shirt.ID, 1)
	place(t, client, cart, 2500)
	client.GetJSON("/api/storefront/products/shirt").AssertJSONPath("available", false)

	must(t, client.Tick("expire-orders"))
	if onlyOrder(t, ctx).PaymentStatus != models.PaymentPending {
		t.Fatal("the order expired too early")
	}

	client.Travel(36 * time.Minute)
	must(t, client.Tick("expire-orders"))

	if status := onlyOrder(t, client.Context()).Status; status != models.OrderCanceled {
		t.Fatalf("status is %s", status)
	}
	if onHand, committed := level(t, ctx, shirt.ID); onHand != 1 || committed != 0 {
		t.Fatalf("%d on hand, %d committed", onHand, committed)
	}
}

func TestCheckingOutAgainReplacesTheUnpaidOrder(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	shirt := sell(t, ctx, "Shirt", 2500, 1)
	cart := newCart(t, client, shirt.ID, 1)

	first := place(t, client, cart, 2500)
	second := place(t, client, cart, 2500)

	// The first payment page can't be used anymore...
	client.WithoutRedirects().Post(first, url.Values{"pay": {"yes"}}).AssertRedirectContains("canceled=1")
	pay(client, second, "yes")
	client.Get("/checkout/orders/"+onlyOrder(t, ctx).Token).AssertProp("order.payment_status", "paid")

	client.AssertDatabaseCount("orders", 2)
	if onHand, committed := level(t, ctx, shirt.ID); onHand != 1 || committed != 1 {
		t.Fatalf("%d on hand, %d committed", onHand, committed)
	}
}

func TestAPaidOrderSurvivesASecondCheckout(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	shirt := sell(t, ctx, "Shirt", 2500, 5)
	cart := newCart(t, client, shirt.ID, 1)

	pay(client, place(t, client, cart, 2500), "yes")

	// The shopper pays in one tab and submits checkout again in another...
	client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+cart, checkoutForm(2500)).AssertStatus(409)
	client.AssertDatabaseCount("orders", 1)

	if status := onlyOrder(t, ctx).PaymentStatus; status != models.PaymentPaid {
		t.Fatalf("status is %s", status)
	}
}

func TestCheckoutRefusesWhatCannotBeSold(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 500)
	shirt := sell(t, ctx, "Shirt", 2500, 1)

	tooMany := newCart(t, client, shirt.ID, 2)
	client.PostJSON("/checkout/"+tooMany, checkoutForm(5500)).AssertInvalidMessage("cart", "There are only 1 of Shirt left.")

	stale := newCart(t, client, shirt.ID, 1)
	client.PostJSON("/checkout/"+stale, checkoutForm(2500)).AssertInvalidMessage("cart", "The total has changed to 30.00 USD. Check it and try again.")

	form := checkoutForm(3000)
	form["provider"] = "stripe"
	client.PostJSON("/checkout/"+stale, form).AssertInvalid("provider")

	form = checkoutForm(3000)
	form["email"] = ""
	client.PostJSON("/checkout/"+stale, form).AssertInvalid("email")

	client.AssertDatabaseEmpty("orders")
}

func TestManyShoppersCannotOversell(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	shirt := sell(t, ctx, "Shirt", 2500, 10)
	mug := sell(t, ctx, "Mug", 1000, 10)

	type outcome struct{ err error }
	results := make(chan outcome, 40)
	var group sync.WaitGroup

	for i := range 40 {
		cart, err := checkout.NewCart(ctx, nil)
		must(t, err)

		// Half of the carts hold the products the other way around, to provoke deadlocks...
		order := []int64{shirt.ID, mug.ID}
		if i%2 == 0 {
			order = []int64{mug.ID, shirt.ID}
		}
		for _, id := range order {
			must(t, checkout.SetQuantity(ctx, cart, checkout.Choice{VariantID: id}, 1, true))
		}

		group.Go(func() {
			_, err := checkout.Place(db.Concurrent(ctx), cart, checkout.Details{
				Destination: checkout.Destination{Address: models.Address{Country: "US"}},
				Email:       "shopper@example.com", Provider: "test_payments", ExpectedTotal: 3500,
			})
			results <- outcome{err}
		})
	}
	group.Wait()
	close(results)

	placed := 0
	for r := range results {
		if r.err == nil {
			placed++
		} else if !strings.Contains(r.err.Error(), "out of stock") && !strings.Contains(r.err.Error(), "enough left") && !strings.Contains(r.err.Error(), "There are only") {
			t.Errorf("unexpected error: %v", r.err)
		}
	}

	if placed != 10 {
		t.Errorf("%d orders were placed", placed)
	}
	if _, committed := level(t, ctx, shirt.ID); committed != 10 {
		t.Errorf("%d shirts are committed", committed)
	}
}

func TestDiscounts(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 500)
	shirt := sell(t, ctx, "Shirt", 1999, 10)
	must(t, addDiscount(ctx, models.Discount{Kind: models.DiscountPercentage, Value: 1500, UsageLimit: new(1), Active: true}, "SAVE15"))
	must(t, addDiscount(ctx, models.Discount{Kind: models.DiscountFreeShipping, MinimumSubtotal: 5000, Active: true}, "SHIPFREE"))
	must(t, addDiscount(ctx, models.Discount{Kind: models.DiscountFixedAmount, Value: 100, Active: true, EndsAt: new(date.Now(ctx).Add(-time.Hour))}, "OLD"))

	cart := newCart(t, client, shirt.ID, 1)
	path := "/api/storefront/carts/" + cart

	client.PutJSON(path+"/discount", obj{"code": "old"}).AssertJSONPath("problems.0.field", "discount_code")
	client.PutJSON(path+"/discount", obj{"code": "shipfree"}).AssertJSONPath("problems.0.message", "This code needs an order of at least 50.00 USD.")
	client.PutJSON(path+"/discount", obj{"code": "save15"}).AssertJSONPath("discount_total", 300).AssertJSONCount("problems", 0)

	page := place(t, client, cart, 1999-300+500)
	client.AssertDatabaseHas("discount_codes", db.Values{"code": "SAVE15", "used_count": 1})

	other := newCart(t, client, shirt.ID, 1)
	client.PutJSON("/api/storefront/carts/"+other+"/discount", obj{"code": "SAVE15"}).
		AssertJSONPath("problems.0.message", "This discount code has been used up.")

	// Giving up on the order frees the code for someone else...
	pay(client, page, "no")
	client.Get("/checkout/orders/"+onlyOrder(t, ctx).Token).AssertProp("order.status", "canceled")
	client.AssertDatabaseHas("discount_codes", db.Values{"code": "SAVE15", "used_count": 0})
}

func TestAFreeOrderNeedsNoPayment(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	flatRate(t, ctx, 0)
	sample := sell(t, ctx, "Sample", 0, 1)

	next := place(t, client, newCart(t, client, sample.ID, 1), 0)
	client.Get(next).AssertProp("order.payment_status", "paid")
}

func TestLinesWithOtherPropertiesStayApart(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	ring := sell(t, ctx, "Ring", 1000, 3)
	cart := newCart(t, client, ring.ID, 1)
	items := "/api/storefront/carts/" + cart + "/items"
	engraved := func(name string, quantity int) obj {
		return obj{"variant_id": ring.ID, "quantity": quantity, "properties": []obj{{"name": "Engraving", "value": name}}}
	}

	client.PostJSON(items, engraved("Ada", 1)).AssertJSONCount("lines", 2).AssertJSONPath("lines.1.properties.0.value", "Ada")
	client.PostJSON(items, engraved("Ada", 1)).AssertJSONCount("lines", 2).AssertJSONPath("lines.1.quantity", 2)

	// Together they can't take more than there is...
	client.PostJSON(items, engraved("Bob", 1)).AssertJSONCount("lines", 3).AssertJSONPath("problems.0.field", "cart")
	client.PutJSON(items, engraved("Bob", 0)).AssertJSONCount("lines", 2).AssertJSONCount("problems", 0)
	client.PostJSON(items, obj{"variant_id": ring.ID, "quantity": 1, "properties": []obj{{"name": "", "value": "x"}}}).AssertInvalid("properties")

	place(t, client, cart, 3000)
	order := onlyOrder(t, ctx)
	if len(order.Items) != 2 || len(order.Items[0].Properties.V) != 0 || order.Items[1].Properties.V[0].Value != "Ada" {
		t.Fatalf("items: %+v", order.Items)
	}
}

func TestOrdersKeepTheirTaxesAndBillingAddress(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 500)
	must(t, model.Create(ctx, &models.TaxRate{Name: "Sales tax", Country: "US", Region: "MI", RatePPM: 60_000, AppliesToShipping: true}))
	shirt := sell(t, ctx, "Shirt", 2500, 5)
	cart := newCart(t, client, shirt.ID, 2)

	form := checkoutForm(5000 + 500 + 330)
	billing := obj{"first_name": "Ada", "last_name": "Vale", "address1": "2 Bill St", "city": "Zeeland", "region": "mi", "country": "us"}
	form["billing_address"] = obj{"first_name": "Ada"}
	client.PostJSON("/checkout/"+cart, form).AssertInvalid("billing_address.city")
	form["billing_address"] = billing
	client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+cart, form).AssertStatus(409)

	order := onlyOrder(t, ctx)
	must(t, model.Load(ctx, &order, "tax_lines", "payments", "customer.addresses"))
	if order.BillingAddress == nil || order.BillingAddress.V.Address1 != "2 Bill St" || order.BillingAddress.V.Country != "US" || order.ShippingRateID == "" {
		t.Fatalf("order: %+v", order)
	}
	if lines := order.TaxLines; len(lines) != 2 || lines[0].Amount != 300 || *lines[0].OrderItemID != order.Items[0].ID || *lines[0].RatePPM != 60_000 ||
		lines[0].Jurisdiction != "US-MI" || lines[1].Amount != 30 || lines[1].OrderItemID != nil {
		t.Fatalf("taxes: %+v", lines)
	}
	if len(order.Payments) != 1 || order.Payments[0].Provider != "test_payments" || order.Payments[0].Amount != order.Total {
		t.Fatalf("payments: %+v", order.Payments)
	}
	if book := order.Customer.Addresses; len(book) != 1 || book[0].Address1 != "1 Main St" || !book[0].IsDefault {
		t.Fatalf("addresses: %+v", book)
	}
}

func TestADiscountCountsAllItsCodesTogether(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	shirt := sell(t, ctx, "Shirt", 1000, 5)
	must(t, addDiscount(ctx, models.Discount{Title: "Friends", Kind: models.DiscountPercentage, Value: 1000, UsageLimit: new(1), Active: true}, "ADA", "BOB"))

	first, second := newCart(t, client, shirt.ID, 1), newCart(t, client, shirt.ID, 1)
	client.PutJSON("/api/storefront/carts/"+first+"/discount", obj{"code": "bob"}).AssertJSONPath("discount_total", 100)
	place(t, client, first, 900)

	client.PutJSON("/api/storefront/carts/"+second+"/discount", obj{"code": "ada"}).
		AssertJSONPath("problems.0.message", "This discount code has been used up.")
	client.AssertDatabaseHas("discount_codes", db.Values{"code": "BOB", "used_count": 1})
	client.AssertDatabaseHas("order_discounts", db.Values{"code": "BOB", "title": "Friends", "amount": 100})
}

func TestShoppersSeeHowManyAreLeftWhenTheStoreWantsThat(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sell(t, ctx, "Plenty", 2500, 40)
	sell(t, ctx, "Few", 2500, 3)
	sell(t, ctx, "None", 2500, 0)
	endless := sell(t, ctx, "Endless", 2500, 1)
	must(t, model.Update(ctx, &endless, db.Values{"track_inventory": false}))

	left := func(handle string) any {
		t.Helper()
		var product struct {
			Variants []map[string]any `json:"variants"`
		}
		must(t, json.Unmarshal([]byte(client.GetJSON("/api/storefront/products/"+handle).AssertOK().Body), &product))
		units, sent := product.Variants[0]["units_left"]
		if !sent {
			t.Errorf("%s has no units_left", handle)
		}

		return units
	}
	expect := func(plenty, few, none any) {
		t.Helper()
		for handle, want := range map[string]any{"plenty": plenty, "few": few, "none": none, "endless": nil} {
			if got := left(handle); got != want {
				t.Errorf("%s: got %v, want %v", handle, got, want)
			}
		}
	}

	manager := signIn(client, models.RoleManager).WithoutRedirects()
	manager.Get("/admin/website/settings").AssertProp("settings.stock_counts", "never").AssertProp("settings.low_stock", 5)
	expect(nil, nil, nil)

	manager.PutJSON("/admin/website/settings", obj{"product_path": "/products/{handle}", "stock_counts": "low", "low_stock": 3}).AssertFound()
	expect(nil, 3.0, 0.0)

	manager.PutJSON("/admin/website/settings", obj{"product_path": "/products/{handle}", "stock_counts": "always", "low_stock": 3}).AssertFound()
	expect(40.0, 3.0, 0.0)

	manager.PutJSON("/admin/website/settings", obj{"product_path": "/products/{handle}", "stock_counts": "sometimes", "low_stock": 0}).AssertUnprocessable()
}

func TestStatesCanHaveTheirOwnDeliveryRates(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	shirt := sell(t, ctx, "Shirt", 2500, 10)
	enable(t, ctx, "test_payments", nil)
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	rate := func(name string, amount, minimum int, regions ...string) obj {
		return obj{"name": name, "amount": amount, "minimum_subtotal": minimum, "countries": []string{"US"}, "regions": regions, "active": true}
	}
	path := "/admin/settings/shipping-rates"
	manager.PostJSON(path, rate("Standard", 500, 0)).AssertFound()

	cart := newCart(t, client, shirt.ID, 1)
	quote := func(address obj) obj {
		return client.PostJSON("/api/storefront/carts/"+cart+"/quote", obj{"address": address}).AssertOK().JSON[obj]()
	}
	expect := func(address obj, total float64, problems ...string) {
		t.Helper()
		got, fields := quote(address), []string{}
		for _, problem := range got["problems"].([]any) {
			fields = append(fields, problem.(obj)["field"].(string))
		}
		if got["shipping_total"] != total || !slices.Equal(fields, problems) {
			t.Fatalf("%v costs %v, with problems in %v", address, got["shipping_total"], fields)
		}
	}

	// The state only matters once a rate names one...
	expect(obj{"country": "US"}, 500)

	manager.PostJSON(path, rate("Free over 20", 0, 2000)).AssertFound()
	manager.PostJSON(path, rate("Hawaii and Alaska", 1500, 0, "hi", "Alaska")).AssertFound()
	client.AssertDatabaseHas("shipping_rates", db.Values{"name": "Hawaii and Alaska", "regions": `["HI", "AK"]`})

	expect(obj{"country": "US", "region": "MI"}, 0)
	expect(obj{"country": "US", "region": "HI"}, 1500)
	expect(obj{"country": "us", "region": "hawaii"}, 1500)
	expect(obj{"country": "US"}, 0, "shipping_address.region")
	expect(obj{"country": "US", "region": "Havaii"}, 0, "shipping_address.region")
	expect(obj{"country": "CA", "region": "ON"}, 0, "shipping_address.country")

	// The usual price doesn't come back when the state's own rate doesn't suit the order...
	_, err := model.Query[models.ShippingRate]().WhereEq("name", "Hawaii and Alaska").Update(ctx, db.Values{"minimum_subtotal": 9000})
	must(t, err)
	expect(obj{"country": "US", "region": "AK"}, 0, "shipping_address.country")
	expect(obj{"country": "US", "region": "MI"}, 0)

	// An order without a usable state isn't taken either...
	form := checkoutForm(2500)
	form["address"].(obj)["region"] = "Havaii"
	client.PostJSON("/checkout/"+cart, form).AssertInvalid("shipping_address.region")

	manager.PostJSON(path, rate("Typo", 1500, 0, "HA")).AssertInvalid("regions")
	everywhere := rate("Everywhere", 1500, 0, "HI")
	everywhere["countries"] = []string{}
	manager.PostJSON(path, everywhere).AssertInvalid("regions")
	everywhere["countries"] = []string{"US", "CA"}
	manager.PostJSON(path, everywhere).AssertInvalid("regions")
}

func TestADeliveryRateCanLeaveStatesOut(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	shirt := sell(t, ctx, "Shirt", 2500, 10)
	enable(t, ctx, "test_payments", nil)
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	path := "/admin/settings/shipping-rates"
	rate := func(excluded ...string) obj {
		return obj{"name": "Standard", "amount": 500, "countries": []string{"US"}, "excluded_regions": excluded, "active": true}
	}
	manager.PostJSON(path, rate("ak", "Hawaii")).AssertFound()
	client.AssertDatabaseHas("shipping_rates", db.Values{"name": "Standard", "excluded_regions": `["AK", "HI"]`})

	cart := newCart(t, client, shirt.ID, 1)
	quote := func(region string) *webtest.Response {
		return client.PostJSON("/api/storefront/carts/"+cart+"/quote", obj{"address": obj{"country": "US", "region": region}}).AssertOK()
	}

	quote("MI").AssertJSONPath("shipping_total", 500).AssertJSONPath("problems", []any{})
	quote("PR").AssertJSONPath("shipping_total", 500)
	quote("HI").AssertJSONPath("problems.0.field", "shipping_address.country")
	quote("").AssertJSONPath("problems.0.field", "shipping_address.region")

	form := checkoutForm(2500)
	form["address"].(obj)["region"] = "AK"
	client.PostJSON("/checkout/"+cart, form).AssertInvalid("shipping_address.country")

	// Another rate can still go there...
	slow := rate()
	slow["name"], slow["amount"], slow["regions"] = "Slow boat", 1800, []string{"HI"}
	manager.PostJSON(path, slow).AssertFound()
	quote("HI").AssertJSONPath("shipping_total", 1800).AssertJSONPath("problems", []any{})
	quote("AK").AssertJSONPath("problems.0.field", "shipping_address.country")

	manager.PostJSON(path, rate("HA")).AssertInvalid("excluded_regions")
	slow["excluded_regions"] = []string{"AK"}
	manager.PostJSON(path, slow).AssertInvalid("excluded_regions")
	everywhere := rate("HI")
	everywhere["countries"] = []string{}
	manager.PostJSON(path, everywhere).AssertInvalid("excluded_regions")
}
