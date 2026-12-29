package feature_test

import (
	"context"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func includeTax(t testing.TB, client *laraveltest.Client) {
	t.Helper()
	signIn(client, models.RoleOwner).WithoutRedirects().PutJSON("/admin/settings/taxes", obj{"prices_include_tax": true}).AssertFound()
}

func taxRate(t testing.TB, ctx context.Context, name, region string, ppm int64) {
	t.Helper()
	must(t, model.Create(ctx, &models.TaxRate{Name: name, Country: "US", Region: region, RatePPM: ppm, AppliesToShipping: true}))
}

func TestPricesCanIncludeTax(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 600)
	taxRate(t, ctx, "VAT", "", 200_000)
	mug := sell(t, ctx, "Mug", 1200, 5)

	client.GetJSON("/api/storefront/store").AssertJSONPath("prices_include_tax", false)
	includeTax(t, client)
	client.GetJSON("/api/storefront/store").AssertJSONPath("prices_include_tax", true)

	cart := newCart(t, client, mug.ID, 2)
	if q := quote(client, cart, home()); q["total"] != 3000.0 || q["tax_total"] != 500.0 || q["taxes_included"] != true {
		t.Fatalf("total is %v with %v of tax", q["total"], q["tax_total"])
	}

	page := place(t, client, cart, 3000)
	client.Get(page).AssertOK().AssertSee("30.00 USD")
	pay(client, page, "yes")

	order := onlyOrder(t, ctx)
	must(t, model.Load(ctx, &order, "items", "tax_lines"))
	if !order.TaxesIncluded || order.Total != 3000 || order.TaxTotal != 500 || order.Items[0].Total != 2400 || order.Items[0].Tax != 400 {
		t.Fatalf("order: %+v", order)
	}
	if lines := order.TaxLines; len(lines) != 2 || lines[0].Amount != 400 || lines[1].Amount != 100 {
		t.Fatalf("taxes: %+v", lines)
	}
}

func TestSeveralIncludedTaxesAddUpToTheirPart(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	taxRate(t, ctx, "Country tax", "", 50_000)
	taxRate(t, ctx, "State tax", "MI", 99_750)
	mug := sell(t, ctx, "Mug", 999, 5)
	includeTax(t, client)

	// 999 is 868.88 and 14.975% of that.
	if q := quote(client, newCart(t, client, mug.ID, 1), home()); q["tax_total"] != 130.0 || q["total"] != 999.0 {
		t.Fatalf("total is %v with %v of tax", q["total"], q["tax_total"])
	}
}

func TestSettingTaxKeepsTheOtherStorefrontSettings(t *testing.T) {
	client := tests.New(t)
	includeTax(t, client)
	client.AssertDatabaseHas("storefront_settings", db.Values{"prices_include_tax": true, "stock_counts": "never", "low_stock": 5})

	signIn(client, models.RoleOwner).WithoutRedirects().PutJSON("/admin/website/settings", obj{"product_path": "/products/{handle}", "stock_counts": "low", "low_stock": 3}).AssertFound()
	client.AssertDatabaseHas("storefront_settings", db.Values{"prices_include_tax": true, "stock_counts": "low", "low_stock": 3})
}

func TestPointsLeaveOutIncludedTax(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 600)
	taxRate(t, ctx, "VAT", "", 200_000)
	mug := sell(t, ctx, "Mug", 1200, 5)
	includeTax(t, client)
	startRewards(t, ctx, 1)

	page := place(t, client, newCart(t, client, mug.ID, 1), 1800)
	pay(client, page, "yes")

	order := onlyOrder(t, ctx)
	client.Get("/checkout/orders/" + order.Token).AssertOK()

	// The mug is 10.00 before tax.
	wantPoints(t, client, *order.CustomerID, 10)

	must(t, model.Create(ctx, &models.RewardLevel{Name: "Gold", Spend: 1000, StoreID: models.FirstStore, MultiplierMilli: 1000}))
	program, err := rewards.Program(ctx)
	must(t, err)
	client.Travel(time.Minute)
	standing, err := rewards.StandingOf(ctx, program, *order.CustomerID)
	must(t, err)
	if standing.Spent != 1000 || standing.Level == nil {
		t.Fatalf("standing: %+v", standing)
	}
}

func TestStripeTaxHearsThatPricesIncludeTax(t *testing.T) {
	client := tests.New(t)
	stripe, mug := taxStore(t, client)
	includeTax(t, client)

	quote(client, newCart(t, client, mug.ID, 1), home())

	asked := stripe.calculations[0]
	if asked["line_items[0][tax_behavior]"] != "inclusive" || asked["shipping_cost[tax_behavior]"] != "inclusive" {
		t.Fatalf("asked %v", asked)
	}
}

func TestRepairsKeepWhatTheirPricesMean(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	taxedLocation(t, ctx)
	enable(t, ctx, "test_payments", nil)
	enable(t, ctx, "repairs", nil)
	sam := person(t, ctx, "sam@example.com")
	staff := signIn(client, models.RoleFulfillment)
	form := ticket(t, ctx, sam.ID)
	form["deposit"] = 0

	includeTax(t, client)
	staff.WithoutRedirects().PostJSON("/admin/repairs", form).AssertFound()

	// Parts are 30.00 with a tax of 7% in it.
	repair := theRepair(t, ctx)
	if !repair.TaxesIncluded || repair.Total() != 8000 || repair.TaxTotal != 196 {
		t.Fatalf("total is %d with %d of tax", repair.Total(), repair.TaxTotal)
	}

	signIn(client, models.RoleOwner).WithoutRedirects().PutJSON("/admin/settings/taxes", obj{"prices_include_tax": false}).AssertFound()
	path := "/admin/repairs/" + text(repair.ID)
	staff.WithoutRedirects().PutJSON(path, form).AssertFound()
	if repair = theRepair(t, ctx); repair.Total() != 8000 || repair.TaxTotal != 196 {
		t.Fatalf("after saving, the total is %d with %d of tax", repair.Total(), repair.TaxTotal)
	}

	staff.WithoutRedirects().PutJSON(path+"/status", obj{"status": "ready", "notify": true}).AssertFound()
	payRepair(t, client, "/repairs/"+repair.Token, 8000)
	if order := onlyOrder(t, ctx); order.Total != 8000 || order.TaxTotal != 196 || !order.TaxesIncluded {
		t.Fatalf("order: %+v", order)
	}
}

func TestTicketsCanIncludeTax(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	taxedLocation(t, ctx)
	enable(t, ctx, "test_payments", nil)
	includeTax(t, client)
	event := addEvent(t, client, "Tournament", obj{"admission": "tickets", "price": 1070, "taxable": true})
	page := "/book/" + text(event.Dates[0].ID)

	client.Get(page).AssertOK().AssertProp("taxed", false)
	client.WithoutRedirects().WithHeader("X-Inertia", "true").
		PostJSON(page, obj{"name": "Sam Vale", "email": "sam@example.com", "quantity": 2, "provider": "test_payments", "price": 1070})
	if order := onlyOrder(t, ctx); order.Total != 2140 || order.TaxTotal != 140 || !order.TaxesIncluded {
		t.Fatalf("order: %+v", order)
	}
}
