package feature_test

import (
	"context"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/wholesale"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func priceList(t testing.TB, ctx context.Context, list models.PriceList) models.PriceList {
	t.Helper()
	enable(t, ctx, "wholesale", nil)
	must(t, wholesale.SaveList(ctx, &list))

	return list
}

// company adds a business account that one person buys for.
func company(t testing.TB, ctx context.Context, c models.Company, email string) models.Company {
	t.Helper()
	enable(t, ctx, "wholesale", nil)
	must(t, model.Create(ctx, &c))
	must(t, wholesale.AddPerson(ctx, c, email, "Corner", "Shop"))

	return c
}

func onList(t testing.TB, ctx context.Context, list models.PriceList, v models.Variant, minimum, inCase int64, prices ...pricing.Tier) {
	t.Helper()
	must(t, wholesale.SaveProduct(ctx, list.ID, v.ProductID, []wholesale.Item{
		{VariantID: v.ID, MinimumQuantity: minimum, CaseQuantity: inCase, Prices: prices},
	}))
}

func problemsOf(quote obj) (messages []string) {
	for _, p := range quote["problems"].([]any) {
		messages = append(messages, p.(obj)["message"].(string))
	}

	return messages
}

func TestABusinessAccountPaysItsOwnPrices(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	cola, ginger := sell(t, ctx, "Cola", 300, 1000), sell(t, ctx, "Ginger beer", 400, 1000)
	list := priceList(t, ctx, models.PriceList{Name: "Wholesale", PercentOff: 2500})
	onList(t, ctx, list, cola, 24, 12, pricing.Tier{Quantity: 1, Price: 180}, pricing.Tier{Quantity: 120, Price: 150})
	company(t, ctx, models.Company{Name: "Corner Shop", PriceListID: &list.ID}, "Shop@Example.com")

	shop := customer(t, client, "shop@example.com")
	shop.GetJSON(api+"/account").AssertOK().AssertJSONPath("company.name", "Corner Shop").AssertJSONPath("company.own_prices", true)

	path := api + "/account/prices?products=" + text(cola.ProductID) + "," + text(ginger.ProductID)
	prices := shop.GetJSON(path).AssertOK().AssertHeader("Cache-Control", "private, no-store")
	prices.AssertJSONPath("data.0.price", 180).AssertJSONPath("data.0.case_quantity", 12).AssertJSONPath("data.0.minimum_quantity", 24).
		AssertJSONPath("data.0.tiers.0.quantity", 24).AssertJSONPath("data.0.tiers.1.quantity", 120).AssertJSONPath("data.0.tiers.1.price", 150).
		AssertJSONPath("data.1.price", 300).AssertJSONPath("data.1.case_quantity", 1)

	// Nobody else can see any of it...
	client.GetJSON(path).AssertStatus(401)
	client.GetJSON(api+"/products/cola").AssertOK().AssertJSONPath("price_min", 300)
	customer(t, client, "someone@example.com").GetJSON(path).AssertOK().AssertJSONPath("data.0.price", 300)
	shop.GetJSON(api + "/account/prices").AssertInvalid("products")

	cart := api + "/carts/" + newCart(t, shop, cola.ID, 30)
	quote := shop.GetJSON(cart).JSON[obj]()
	if got := problemsOf(quote); len(got) != 1 || got[0] != "Cola comes in cases of 12. Order 24 or 36." {
		t.Fatalf("problems: %q", got)
	}

	shop.PutJSON(cart+"/items", obj{"variant_id": cola.ID, "quantity": 12}).AssertOK()
	if got := problemsOf(shop.GetJSON(cart).JSON[obj]()); len(got) != 1 || got[0] != "Cola has a minimum of 24." {
		t.Fatalf("problems: %q", got)
	}

	shop.PutJSON(cart+"/items", obj{"variant_id": cola.ID, "quantity": 120}).AssertOK().
		AssertJSONPath("subtotal", 18000).AssertJSONPath("lines.0.case_quantity", 12).AssertJSONCount("problems", 0)

	// The cart of someone who signed out has the usual prices...
	client.DeleteJSON(cart+"/customer").AssertOK().AssertJSONPath("subtotal", 36000)
}

func TestOneAccountHasOtherPricesThanTheDefaultList(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	cola, ginger := sell(t, ctx, "Cola", 300, 1000), sell(t, ctx, "Ginger beer", 400, 1000)
	list := priceList(t, ctx, models.PriceList{Name: "Wholesale", PercentOff: 2500, MinimumOrder: 5000})
	onList(t, ctx, list, cola, 12, 12, pricing.Tier{Quantity: 1, Price: 200})
	onList(t, ctx, list, ginger, 24, 24)
	big := company(t, ctx, models.Company{Name: "Big Market", PriceListID: &list.ID}, "big@example.com")

	own, err := wholesale.OwnList(ctx, big.ID)
	must(t, err)
	if own.Name != "Big Market" || own.MinimumOrder != 5000 {
		t.Fatalf("the new list is %+v", own)
	}

	own.PercentOff = 1000
	must(t, wholesale.SaveList(ctx, &own))
	onList(t, ctx, own, cola, 12, 12, pricing.Tier{Quantity: 240, Price: 100})
	// This account can buy single bottles...
	onList(t, ctx, own, ginger, 1, 1)

	path := api + "/account/prices?products=" + text(cola.ProductID) + "," + text(ginger.ProductID)
	customer(t, client, "big@example.com").GetJSON(path).AssertOK().
		AssertJSONPath("data.0.price", 180).AssertJSONPath("data.0.case_quantity", 12).AssertJSONPath("data.0.tiers.1.price", 100).
		AssertJSONPath("data.1.price", 270).AssertJSONPath("data.1.case_quantity", 1)

	// The rule for cola is the default list's, so changing it there counts here too...
	client.AssertDatabaseCount("price_list_rules", 3)
	onList(t, ctx, list, cola, 6, 6, pricing.Tier{Quantity: 1, Price: 100})
	customer(t, client, "big@example.com").GetJSON(path).AssertJSONPath("data.0.price", 90).AssertJSONPath("data.0.case_quantity", 6)

	if _, err := wholesale.OwnList(ctx, big.ID); err == nil {
		t.Fatal("a list was based on a list that is based on another one")
	}
}

func TestWholesaleOrdersKeepWhoBoughtAndWhyNoTaxWasCharged(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 1000)
	must(t, model.Create(ctx, &models.TaxRate{Name: "Sales tax", Country: "US", Region: "MI", RatePPM: 60_000, AppliesToShipping: true}))
	must(t, addDiscount(ctx, models.Discount{Kind: models.DiscountPercentage, Value: 1000, Active: true}, "TEN"))
	cola := sell(t, ctx, "Cola", 300, 5000)
	list := priceList(t, ctx, models.PriceList{Name: "Wholesale", PercentOff: 5000, MinimumOrder: 10_000})
	account := company(t, ctx, models.Company{Name: "Corner Shop", PriceListID: &list.ID, TaxExempt: true, TaxCertificate: "MI-123"}, "shop@example.com")

	shop := customer(t, client, "shop@example.com")
	token := newCart(t, shop, cola.ID, 60)
	cart := api + "/carts/" + token
	if got := problemsOf(shop.GetJSON(cart).JSON[obj]()); len(got) != 1 || got[0] != "Your account orders for at least 100.00 USD at a time." {
		t.Fatalf("problems: %q", got)
	}
	client.PostJSON("/checkout/"+token, checkoutForm(10_000)).AssertInvalid("cart")

	shop.PutJSON(cart+"/items", obj{"variant_id": cola.ID, "quantity": 2000}).AssertOK()
	if got := problemsOf(shop.PutJSON(cart+"/discount", obj{"code": "ten"}).JSON[obj]()); len(got) != 1 || got[0] != "Discount codes don't work with your account's prices." {
		t.Fatalf("problems: %q", got)
	}
	shop.PutJSON(cart+"/discount", obj{"code": ""}).AssertOK()
	shop.PostJSON(cart+"/quote", obj{"address": obj{"country": "US", "region": "MI"}}).AssertOK().
		AssertJSONPath("tax_total", 0).AssertJSONPath("total", 301_000)

	place(t, client, token, 301_000)
	order := onlyOrder(t, ctx)
	if order.CompanyID == nil || *order.CompanyID != account.ID || !order.TaxExempt || order.TaxCertificate != "MI-123" || order.Items[0].Price != 150 {
		t.Fatalf("the order is %+v", order)
	}

	if err := wholesale.DeleteCompany(ctx, account); err == nil {
		t.Fatal("an account with orders was deleted")
	}
}

func TestStaffManageBusinessAccounts(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "wholesale", nil)
	ctx := client.Context()
	cola := sell(t, ctx, "Cola", 300, 10)
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	manager.PostJSON("/admin/wholesale/price-lists", obj{"name": "Wholesale", "percent_off": 2000, "minimum_order": 0}).AssertFound()
	list, err := model.Query[models.PriceList]().First(ctx)
	must(t, err)
	lists := "/admin/wholesale/price-lists/"
	path := lists + text(list.ID) + "/products/" + text(cola.ProductID)
	twice := []obj{{"quantity": 1, "price": 200}, {"quantity": 1, "price": 100}}
	manager.PutJSON(path, obj{"items": []obj{{"variant_id": cola.ID, "minimum_quantity": 1, "case_quantity": 1, "prices": twice}}}).AssertInvalid("items.0")
	manager.PutJSON(path, obj{"items": []obj{{"variant_id": cola.ID, "minimum_quantity": 13, "case_quantity": 12, "prices": twice[:1]}}}).AssertFound()
	manager.GetJSON(path).AssertOK().AssertJSONPath("variants.0.minimum_quantity", 24).AssertJSONPath("variants.0.prices.0.price", 200).
		AssertJSONPath("variants.0.otherwise_price", 240)
	manager.Get("/admin/wholesale/price-lists").AssertOK()
	manager.Get(lists + text(list.ID)).AssertOK()

	accounts := "/admin/wholesale/accounts"
	manager.PostJSON(accounts, obj{"name": "Corner Shop", "price_list_id": list.ID + 1}).AssertInvalid("price_list_id")
	manager.PostJSON(accounts, obj{"name": "Corner Shop", "price_list_id": list.ID}).AssertFound()
	manager.PostJSON(accounts, obj{"name": "Other Shop"}).AssertFound()
	ids, err := model.Query[models.Company]().OrderBy("id").Pluck[int64](ctx, "id")
	must(t, err)
	corner, other := accounts+"/"+text(ids[0]), accounts+"/"+text(ids[1])

	person := obj{"email": "Shop@example.com", "first_name": "Sam"}
	manager.PostJSON(corner+"/people", person).AssertFound()
	manager.PostJSON(corner+"/people", person).AssertInvalid("email")
	manager.PostJSON(other+"/people", person).AssertInvalid("email")
	client.AssertDatabaseHas("customers", db.Values{"email": "shop@example.com", "first_name": "Sam", "company_id": ids[0]})
	manager.Get("/admin/wholesale").AssertOK()
	manager.Get(corner).AssertOK()

	manager.DeleteJSON(lists + text(list.ID)).AssertInvalid("price_list")
	manager.PostJSON(corner+"/price-list", obj{}).AssertFound()
	own, err := model.Query[models.PriceList]().WhereEq("based_on_id", list.ID).First(ctx)
	must(t, err)
	manager.DeleteJSON(lists + text(list.ID)).AssertInvalid("price_list")

	sam := "/people/" + text(customerByEmail(t, ctx, "shop@example.com").ID)
	manager.DeleteJSON(other + sam).AssertNotFound()
	manager.DeleteJSON(corner + sam).AssertFound()
	manager.DeleteJSON(corner).AssertRedirect("/admin/wholesale")
	manager.DeleteJSON(lists + text(own.ID)).AssertFound()
	manager.DeleteJSON(lists + text(list.ID)).AssertRedirect("/admin/wholesale/price-lists")
	client.AssertDatabaseCount("price_list_prices", 0)

	signIn(client, models.RoleFulfillment).Get("/admin/wholesale").AssertForbidden()
}

func TestACartCannotHoldTooMany(t *testing.T) {
	client := tests.New(t)
	cola := sell(t, client.Context(), "Cola", 300, 10)
	cart := api + "/carts/" + newCart(t, client, cola.ID, checkout.MaxQuantity)
	client.PostJSON(cart+"/items", obj{"variant_id": cola.ID, "quantity": 1}).AssertInvalid("quantity")
}

func TestStripeTaxHearsAboutExemptSales(t *testing.T) {
	client := tests.New(t)
	stripe, mug := taxStore(t, client)
	company(t, client.Context(), models.Company{Name: "Corner Shop", TaxExempt: true}, "shop@example.com")

	quote(client, newCart(t, customer(t, client, "shop@example.com"), mug.ID, 1), home())
	quote(client, newCart(t, client, mug.ID, 1), home())

	if len(stripe.calculations) != 2 || stripe.calculations[0]["customer_details[taxability_override]"] != "customer_exempt" ||
		stripe.calculations[1]["customer_details[taxability_override]"] != "" {
		t.Fatalf("calculations: %v", stripe.calculations)
	}
}
