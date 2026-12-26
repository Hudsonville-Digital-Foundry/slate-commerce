package feature_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/reports"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func costs(t testing.TB, ctx context.Context, v models.Variant, amount *int64) {
	t.Helper()
	must(t, resave(t, ctx, v, func(p *catalog.Product) { p.Variants[0].Cost = catalog.Cost{Set: true, Amount: amount} }))
}

func costOf(t testing.TB, ctx context.Context, v models.Variant) any {
	t.Helper()

	found, err := model.Find[models.Variant](ctx, v.ID)
	must(t, err)
	if found.Cost == nil {
		return nil
	}

	return *found.Cost
}

func TestOnlyStaffWhoMaySeeCostsSeeAndChangeThem(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	mug := sell(t, ctx, "Mug", 1800, 5)
	path := "/admin/products/" + text(mug.ProductID)

	form := func(more obj) obj {
		variant := obj{"id": mug.ID, "sku": "MUG", "price": 1900, "option_values": []string{}}
		for key, value := range more {
			variant[key] = value
		}

		return obj{"title": "Mug", "handle": "mug", "status": "active", "options": []string{}, "variants": []obj{variant}}
	}

	manager := signIn(client, models.RoleManager)
	manager.PutJSON(path, form(obj{"cost": -1})).AssertInvalid("variants.0.cost")
	manager.PutJSON(path, form(obj{"cost": 700})).AssertRedirectContains("")
	manager.Get(path).AssertProp("product.variants.0.cost", 700)

	editor := signInAllowed(t, client, access.EditProducts)
	if page := editor.Get(path).AssertOK().Body; strings.Contains(page, "700") {
		t.Error("someone who can't see costs gets them with the product")
	}
	editor.PutJSON(path, form(obj{"cost": 1})).AssertRedirectContains("")
	editor.PutJSON(path, form(nil)).AssertRedirectContains("")
	client.AssertDatabaseHas("variants", db.Values{"id": mug.ID, "price": 1900, "cost": 700})

	if body := client.Get("/api/storefront/products/mug").AssertOK().Body; strings.Contains(body, "cost") {
		t.Errorf("shoppers see the cost: %s", body)
	}

	manager.PutJSON(path, form(obj{"cost": nil})).AssertRedirectContains("")
	if cost := costOf(t, ctx, mug); cost != nil {
		t.Errorf("the cost is still %v", cost)
	}
}

func TestAnOrderKeepsWhatItsItemsCost(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	mug, tea := sell(t, ctx, "Mug", 1800, 9), sell(t, ctx, "Tea", 900, 9)
	set := bundleOf(t, ctx, "Tea for two", 4000, in(mug, 2), in(tea, 1))
	costs(t, ctx, mug, new(int64(700)))

	// With a part that nobody gave a cost, there is no telling for the bundle...
	pay(client, place(t, client, newCart(t, client, set.ID, 1), 4000), "yes")
	client.AssertDatabaseHas("order_items", db.Values{"variant_id": set.ID, "cost": nil})

	costs(t, ctx, tea, new(int64(300)))
	pay(client, place(t, client, newCart(t, client, set.ID, 1), 4000), "yes")
	client.AssertDatabaseHas("order_items", db.Values{"variant_id": set.ID, "cost": 1700})

	pay(client, place(t, client, newCart(t, client, mug.ID, 1), 1800), "yes")
	costs(t, ctx, mug, new(int64(1000)))
	client.AssertDatabaseHas("order_items", db.Values{"variant_id": mug.ID, "cost": 700})
}

func TestCostsAreImportedFromShopify(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	file := "Handle,Title,Variant Price,Variant SKU,Cost per item\nmug,Mug,18.00,MUG,7.25\ntea,Tea,9.00,TEA,\n"

	if result := importCSV(t, ctx, importer.Products, file); result.Created != 2 {
		t.Fatalf("result: %+v", result)
	}
	client.AssertDatabaseHas("variants", db.Values{"sku": "MUG", "cost": 725})
	client.AssertDatabaseHas("variants", db.Values{"sku": "TEA", "cost": nil})

	importCSV(t, ctx, importer.Products, "Handle,Title,Variant Price,Variant SKU\nmug,Mug,19.00,MUG\n")
	client.AssertDatabaseHas("variants", db.Values{"sku": "MUG", "price": 1900, "cost": 725})
}

func TestSyncBringsCostsToSlate(t *testing.T) {
	s := newSync(t)
	mug, tea := sell(t, s.ctx, "Mug", 1200, 5), sell(t, s.ctx, "Tea", 900, 5)
	costs(t, s.ctx, tea, new(int64(300)))
	item, unknown := s.lightspeed.add("Mug", "mug", "12.00", 5), s.lightspeed.add("Tea", "tea", "9.00", 5)
	item.cost, unknown.cost = "5.5", "0"

	slate, lightspeed := s.connect("slate"), s.connect("lightspeed")
	s.run()
	s.want("the cost without a rule", costOf(t, s.ctx, mug), nil)

	s.rule(lightspeed, models.SyncOneWay, connector.Cost)
	s.start(slate, lightspeed)
	s.run()
	s.healthy()
	s.want("the cost", costOf(t, s.ctx, mug), int64(550))
	s.want("a cost that Lightspeed doesn't know", costOf(t, s.ctx, tea), int64(300))

	item.cost = "6"
	s.run()
	s.want("the new cost", costOf(t, s.ctx, mug), int64(600))
	s.want("what Lightspeed says about tea", unknown.cost, "0")
}

func TestCopiedOrdersOnlyGetACostWhileTheyAreRecent(t *testing.T) {
	s := newSync(t)
	mug := sell(t, s.ctx, "Mug", 1200, 5)
	costs(t, s.ctx, mug, new(int64(500)))
	s.lightspeed.add("Mug", "mug", "12.00", 5)

	sale := func(id, at string) obj {
		return obj{
			"saleID": id, "ticketNumber": id, "timeStamp": at, "completeTime": at, "completed": "true", "voided": "false", "shopID": "1", "calcTotal": "12",
			"SaleLines": obj{"SaleLine": obj{"itemID": "1", "unitQuantity": "1", "unitPrice": "12", "Item": obj{"itemID": "1", "description": "Mug", "customSku": "mug"}}},
		}
	}
	s.lightspeed.sales = []obj{sale("31", "2026-11-02T15:00:00+00:00"), sale("32", "2026-12-21T15:00:00+00:00")}
	s.connect("slate")
	s.connect("lightspeed")
	s.run()
	s.run()
	s.ordersWork()

	orders := s.orders()
	s.want("orders", len(orders), 2)
	s.want("the old one's variant", *orders[0].Items[0].VariantID, mug.ID)
	s.want("the old one has no cost", orders[0].Items[0].Cost == nil, true)
	s.client.AssertDatabaseHas("order_items", db.Values{"id": orders[1].Items[0].ID, "cost": 500})
}

func TestReportsShowProfit(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	mug := sell(t, ctx, "Mug", 2000, 10)
	sell(t, ctx, "Tea", 900, 4)
	costs(t, ctx, mug, new(int64(500)))
	bundleOf(t, ctx, "Two mugs", 3500, in(mug, 2))
	now := date.Now(ctx)

	sold := func(number, title string, quantity, price int64, change db.Values, orders ...func(*models.Order)) {
		order := soldOn(t, ctx, number, title, quantity, price, now.Add(-time.Hour), orders...)
		_, err := model.Query[models.OrderItem]().WhereEq("order_id", order.ID).Update(ctx, change)
		must(t, err)
	}

	sold("1", "Mug", 4, 2000, db.Values{"cost": 500, "fulfilled_quantity": 4, "returned_quantity": 1})
	sold("2", "Tea", 1, 1500, nil)
	// Tax that is part of the price isn't the store's to keep...
	sold("3", "Mug", 1, 2200, db.Values{"cost": 500, "tax": 200}, func(o *models.Order) { o.TaxesIncluded = true })
	// Lightspeed writes a return as a sale below zero...
	sold("4", "Mug", 1, -2000, db.Values{"cost": 500})

	ask := func(source string, ids ...string) []any {
		q := reports.Question{Source: source, Period: reports.Period{ID: "last_7_days"}}
		for _, id := range ids {
			q.Figures = append(q.Figures, reports.Ask{ID: id})
		}

		return answer(t, ctx, q, "UTC").Rows[0]
	}

	// Three mugs, one with tax, and one that came back: 6000 + 2000 - 2000 for 1500.
	if row := ask("items", "units", "cost", "profit", "margin", "costed"); row[0] != 4.0 || row[1] != 1500.0 || row[2] != 4500.0 || row[3] != 75.0 || row[4] != 80.0 {
		t.Errorf("items: %v", row)
	}
	// What is in a bundle is only on the shelf once...
	if row := ask("products", "value", "cost", "uncosted"); row[0] != 23600.0 || row[1] != 5000.0 || row[2] != 2.0 {
		t.Errorf("products: %v", row)
	}
	if row := ask("stock", "value", "cost"); row[0] != 23600.0 || row[1] != 5000.0 {
		t.Errorf("stock: %v", row)
	}

	seller := signInAllowed(t, client, access.ViewOrders, access.ViewSales, access.ViewReports)
	buyer := signInAllowed(t, client, access.ViewOrders, access.ViewCosts, access.ViewReports)
	profit := draft("", "number", obj{"source": "items", "figures": []obj{{"id": "profit"}}})
	seller.PostJSON("/admin/reports/previews", profit).AssertJSONMissingPath("rows")
	buyer.PostJSON("/admin/reports/previews", profit).AssertJSONMissingPath("rows")
	buyer.PostJSON("/admin/reports/previews", draft("", "number", obj{"source": "items", "figures": []obj{{"id": "cost"}}})).AssertJSONPath("rows.0.0", 1500)
	seller.PostJSON("/admin/reports/previews", draft("", "table", obj{"source": "products", "columns": []string{"product", "cost"}})).AssertJSONMissingPath("rows")
}
