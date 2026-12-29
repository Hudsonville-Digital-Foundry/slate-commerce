package feature_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// fakeStripeTax answers like Stripe Tax does, with 6% for the state and 1% for
// the city on everything but clothing.
type fakeStripeTax struct {
	*httpclienttest.Fake

	status        string
	registrations []obj
	down          bool

	calculations, sales, reversals []map[string]string
}

func newStripeTax(client *laraveltest.Client) *fakeStripeTax {
	f := &fakeStripeTax{Fake: httpclienttest.New(client).PreventStrayRequests(), status: "active", registrations: []obj{{"id": "taxreg_1"}}}

	answer := func(pattern string, reply func(form map[string]string) httpclienttest.Answer) {
		f.Respond("api.stripe.com/v1/"+pattern, httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
			if f.down {
				return httpclienttest.JSON(obj{"error": obj{"message": "down"}}).WithStatus(http.StatusServiceUnavailable)
			}

			form := map[string]string{}
			for name, value := range r.Data() {
				form[name] = fmt.Sprint(value)
			}

			return reply(form)
		}))
	}

	answer("tax/settings", func(map[string]string) httpclienttest.Answer { return httpclienttest.JSON(obj{"status": f.status}) })
	answer("tax/registrations*", func(map[string]string) httpclienttest.Answer {
		return httpclienttest.JSON(obj{"data": f.registrations})
	})
	answer("tax_codes*", func(map[string]string) httpclienttest.Answer {
		return httpclienttest.JSON(obj{"data": []obj{{"id": "txcd_30011000", "name": "Clothing & Footwear", "description": "Clothes."}}})
	})
	answer("tax/calculations", f.calculate)
	answer("tax/transactions/create_from_calculation", func(form map[string]string) httpclienttest.Answer {
		f.sales = append(f.sales, form)

		return httpclienttest.JSON(obj{"id": fmt.Sprintf("tax_sale%d", len(f.sales))})
	})
	answer("tax/transactions/create_reversal", func(form map[string]string) httpclienttest.Answer {
		f.reversals = append(f.reversals, form)

		return httpclienttest.JSON(obj{"id": fmt.Sprintf("tax_reversal%d", len(f.reversals))})
	})

	return f
}

func (f *fakeStripeTax) calculate(form map[string]string) httpclienttest.Answer {
	f.calculations = append(f.calculations, form)

	if form["customer_details[address][postal_code]"] == "00000" {
		return httpclienttest.JSON(obj{"error": obj{"code": "customer_tax_location_invalid", "message": "Unknown."}}).WithStatus(http.StatusBadRequest)
	}

	on := func(text string) obj {
		var amount int64
		_, _ = fmt.Sscan(text, &amount)
		state, city := amount*6/100, amount/100

		return obj{"amount_tax": state + city, "tax_breakdown": []obj{
			{"amount": state, "jurisdiction": obj{"country": "US", "state": "MI", "level": "state", "display_name": "Michigan"},
				"tax_rate_details": obj{"display_name": "Sales Tax", "percentage_decimal": "6.0"}},
			{"amount": 0, "jurisdiction": obj{"country": "US", "state": "MI", "level": "county", "display_name": "OTTAWA"}, "tax_rate_details": nil},
			{"amount": city, "jurisdiction": obj{"country": "US", "state": "MI", "level": "city", "display_name": "HUDSONVILLE"},
				"tax_rate_details": obj{"display_name": "Local Sales Tax", "percentage_decimal": "1.0"}},
		}}
	}

	lines := []obj{}
	for i := 0; form[fmt.Sprintf("line_items[%d][reference]", i)] != ""; i++ {
		prefix := fmt.Sprintf("line_items[%d]", i)
		line := on(form[prefix+"[amount]"])
		if form[prefix+"[tax_code]"] != "" {
			line = obj{"amount_tax": 0, "tax_breakdown": []obj{}}
		}
		line["reference"] = form[prefix+"[reference]"]
		lines = append(lines, line)
	}

	answer := obj{"id": fmt.Sprintf("taxcalc_%d", len(f.calculations)), "line_items": obj{"data": lines}}
	if amount, ok := form["shipping_cost[amount]"]; ok {
		answer["shipping_cost"] = on(amount)
	}

	return httpclienttest.JSON(answer)
}

func taxStore(t testing.TB, client *laraveltest.Client) (*fakeStripeTax, models.Variant) {
	t.Helper()
	ctx := client.Context()
	stripe := newStripeTax(client)

	enable(t, ctx, "test_payments", nil)
	enable(t, ctx, "stripe_tax", module.Settings{"secret_key": "sk_test_1"})
	flatRate(t, ctx, 500)

	return stripe, sell(t, ctx, "Mug", 2500, 10)
}

func quote(client *laraveltest.Client, cart string, address obj) obj {
	return client.PostJSON("/api/storefront/carts/"+cart+"/quote", obj{"address": address}).AssertOK().JSON[obj]()
}

func home() obj { return checkoutForm(0)["address"].(obj) }

func TestStripeTaxIsChargedAndReported(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	stripe, mug := taxStore(t, client)
	cart := newCart(t, client, mug.ID, 2)

	const total = 5000 + 500 + 350 + 35
	if q := quote(client, cart, home()); q["tax_total"] != 385.0 || q["total"] != float64(total) || q["tax_pending"] != false {
		t.Fatalf("quote: %v", q)
	}

	// The order is for what the shopper saw, and isn't worked out again...
	page := place(t, client, cart, total)
	if len(stripe.calculations) != 1 || stripe.calculations[0]["customer_details[address][line1]"] != "1 Main St" || stripe.calculations[0]["line_items[0][quantity]"] != "2" {
		t.Fatalf("calculations: %v", stripe.calculations)
	}

	must(t, client.Tick("deliver-events"))
	if len(stripe.sales) != 0 {
		t.Fatal("an unpaid order was reported")
	}

	pay(client, page, "yes")
	client.Get("/checkout/orders/" + onlyOrder(t, ctx).Token)
	must(t, client.Tick("deliver-events"))

	order := onlyOrder(t, ctx)
	must(t, model.Load(ctx, &order, "tax_lines"))
	if len(stripe.sales) != 1 || stripe.sales[0]["calculation"] != "taxcalc_1" || !strings.HasPrefix(stripe.sales[0]["reference"], order.Number+" ") {
		t.Fatalf("sales: %v", stripe.sales)
	}
	if lines := order.TaxLines; len(lines) != 4 || lines[0].Jurisdiction != "US-MI" || *lines[0].RatePPM != 60_000 || lines[0].Amount != 300 ||
		lines[1].Jurisdiction != "US-MI HUDSONVILLE" || lines[1].Amount != 50 || lines[2].OrderItemID != nil || lines[2].Amount != 30 {
		t.Fatalf("taxes: %+v", lines)
	}

	manager, path := signIn(client, models.RoleManager), "/admin/orders/"+text(order.ID)+"/refunds"
	manager.WithoutRedirects().PostJSON(path, obj{"amount": 1000}).AssertFound()
	manager.WithoutRedirects().PostJSON(path, obj{"amount": 200}).AssertFound()
	must(t, client.Tick("deliver-events"))

	if len(stripe.sales) != 1 || len(stripe.reversals) != 2 {
		t.Fatalf("%d sales, reversals: %v", len(stripe.sales), stripe.reversals)
	}
	if r := stripe.reversals[0]; r["flat_amount"] != "-1000" || r["original_transaction"] != "tax_sale1" || r["mode"] != "partial" || r["reference"] == stripe.reversals[1]["reference"] {
		t.Fatalf("reversals: %v", stripe.reversals)
	}
}

func TestStripeTaxWaitsForACompleteAddress(t *testing.T) {
	client := tests.New(t)
	stripe, mug := taxStore(t, client)
	cart := newCart(t, client, mug.ID, 1)

	for _, code := range []string{"", "494"} {
		if q := quote(client, cart, obj{"country": "US", "region": "MI", "postal_code": code}); q["tax_pending"] != true || len(q["problems"].([]any)) != 0 {
			t.Fatalf("quote with %q: %v", code, q)
		}
	}
	if len(stripe.calculations) != 0 {
		t.Fatalf("calculations: %v", stripe.calculations)
	}

	form := checkoutForm(3000)
	form["address"].(obj)["postal_code"] = ""
	client.PostJSON("/checkout/"+cart, form).AssertInvalid("address.postal_code")

	form["address"].(obj)["postal_code"] = "00000"
	client.PostJSON("/checkout/"+cart, form).AssertInvalidMessage("address.postal_code", "We can't find this address. Check the postal code, the city and the state.")
	client.AssertDatabaseEmpty("orders")
}

func TestStripeTaxKnowsKindsOfGoods(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	stripe, mug := taxStore(t, client)
	manager := signIn(client, models.RoleManager)
	path := "/admin/products/" + text(mug.ProductID)

	manager.Get(path).AssertProp("has_tax_codes", true)
	manager.GetJSON("/admin/tax-codes").AssertJSONPath("0.id", "txcd_30011000")

	input := manager.Get(path).AssertOK().Prop[obj]("product")
	input["tax_code"] = "clothes"
	manager.PutJSON(path, input).AssertInvalid("tax_code")
	input["tax_code"] = "txcd_30011000"
	manager.WithoutRedirects().PutJSON(path, input).AssertFound()

	// Software that doesn't know about tax codes keeps them...
	delete(input, "tax_code")
	manager.WithoutRedirects().PutJSON(path, input).AssertFound()

	if q := quote(client, newCart(t, client, mug.ID, 1), home()); q["tax_total"] != 35.0 {
		t.Fatalf("quote: %v", q)
	}
	if code := stripe.calculations[0]["line_items[0][tax_code]"]; code != "txcd_30011000" {
		t.Fatalf("code is %q", code)
	}

	exempt := sell(t, ctx, "Gift card", 1000, 1)
	must(t, model.Update(ctx, &exempt, map[string]any{"taxable": false, "requires_shipping": false}))
	if q := quote(client, newCart(t, client, exempt.ID, 1), home()); q["tax_total"] != 0.0 {
		t.Fatalf("quote: %v", q)
	}
	if last := stripe.calculations[1]; last["line_items[0][tax_code]"] != "txcd_00000000" || last["shipping_cost[amount]"] != "" {
		t.Fatalf("calculation: %v", last)
	}
}

func TestTheStoresOwnRatesStepInWhenStripeTaxIsDown(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	stripe, mug := taxStore(t, client)
	stripe.down = true
	cart := newCart(t, client, mug.ID, 1)

	// With no rates, no tax would be charged that the store still owes...
	client.PostJSON("/checkout/"+cart, checkoutForm(3000)).AssertInvalid("tax")

	must(t, model.Create(ctx, &models.TaxRate{Name: "Sales tax", Country: "US", Region: "MI", RatePPM: 60_000}))
	page := place(t, client, cart, 2500+500+150)
	if order := onlyOrder(t, ctx); order.Attention != "" {
		t.Fatal("an unpaid order needs attention")
	}

	pay(client, page, "yes")
	client.Get("/checkout/orders/" + onlyOrder(t, ctx).Token)
	stripe.down = false
	must(t, client.Tick("deliver-events"))

	if order := onlyOrder(t, ctx); !strings.Contains(order.Attention, "tax") || order.TaxTotal != 150 || len(stripe.sales) != 0 {
		t.Fatalf("order: %+v, sales: %v", order, stripe.sales)
	}
}

func TestStripeTaxHasToBeSetUpInStripe(t *testing.T) {
	client := tests.New(t)
	stripe := newStripeTax(client)
	owner := signIn(client, models.RoleOwner)
	form := obj{"enabled": true, "values": obj{"secret_key": "sk_test_1"}}

	stripe.status = "pending"
	owner.PutJSON("/admin/modules/stripe_tax", form).AssertInvalid("secret_key")

	stripe.status, stripe.registrations = "active", []obj{}
	owner.PutJSON("/admin/modules/stripe_tax", form).AssertInvalid("secret_key")

	stripe.registrations = []obj{{"id": "taxreg_1"}}
	owner.WithoutRedirects().PutJSON("/admin/modules/stripe_tax", form).AssertFound()
	owner.Get("/admin/settings/taxes").AssertProp("tax_service", "Stripe Tax")
}
