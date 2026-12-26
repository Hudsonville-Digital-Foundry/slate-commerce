package feature_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/prints"
	"github.com/hudsonville-digital-foundry/slate-commerce/apikeys"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func in(v models.Variant, quantity int64) catalog.BundleItem {
	return catalog.BundleItem{VariantID: v.ID, Quantity: quantity}
}

// bundleOf adds an active product that is made of others.
func bundleOf(t testing.TB, ctx context.Context, title string, price int64, items ...catalog.BundleItem) models.Variant {
	t.Helper()

	product, err := catalog.Save(ctx, catalog.Product{
		Title: title, Status: models.ProductActive, Variants: []catalog.Variant{{SKU: catalog.Handle(title), Price: price, Taxable: true, Bundle: items}},
	})
	must(t, err)

	variant, err := model.Query[models.Variant]().WhereEq("product_id", product.ID).With("product").First(ctx)
	must(t, err)

	return variant
}

func buyBundle(t testing.TB, client *laraveltest.Client, set models.Variant, quantity, total int64) models.Order {
	t.Helper()
	pay(client, place(t, client, newCart(t, client, set.ID, quantity), total), "yes")
	client.Get("/checkout/orders/" + onlyOrder(t, client.Context()).Token).AssertOK()

	return onlyOrder(t, client.Context())
}

// resave saves a product again with other contents.
func resave(t testing.TB, ctx context.Context, v models.Variant, change func(p *catalog.Product)) error {
	t.Helper()

	product, err := model.Query[models.Product]().With("media.stored_image", "variants", "collections").Find(ctx, v.ProductID)
	must(t, err)

	described := catalog.Describe(product)
	change(&described)
	_, err = catalog.Save(ctx, described)

	return err
}

func available(t testing.TB, ctx context.Context, v models.Variant) int64 {
	t.Helper()

	found, err := inventory.Available(ctx, []int64{v.ID})
	must(t, err)

	left, tracked := found[v.ID]
	if !tracked {
		return -1
	}

	return left
}

func TestABundleTakesTheStockOfWhatIsInIt(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	mug, tea := sell(t, ctx, "Mug", 1200, 5), sell(t, ctx, "Tea", 800, 9)
	set := bundleOf(t, ctx, "Tea set", 2500, in(mug, 2), in(tea, 3))

	if !set.TrackInventory || !set.RequiresShipping {
		t.Fatalf("the bundle is %+v", set)
	}
	if left := available(t, ctx, set); left != 2 {
		t.Fatalf("%d tea sets can be made of 5 mugs and 9 teas", left)
	}

	page := client.GetJSON("/api/storefront/products/tea-set").AssertOK().JSON[obj]()
	contents := page["variants"].([]any)[0].(obj)["bundle"].([]any)
	if page["available"] != true || len(contents) != 2 || contents[0].(obj)["title"] != "Mug" || contents[0].(obj)["quantity"] != 2.0 || contents[0].(obj)["handle"] != "mug" {
		t.Fatalf("the shop says %v", page["variants"])
	}

	order := buyBundle(t, client, set, 2, 5000)
	wantLevel(t, ctx, mug.ID, 5, 4)
	wantLevel(t, ctx, tea.ID, 9, 6)
	if left := available(t, ctx, set); left != 0 {
		t.Fatalf("%d left", left)
	}

	// What was in it stays with the order, whatever happens to the bundle...
	must(t, resave(t, ctx, set, func(p *catalog.Product) { p.Variants[0].Bundle = []catalog.BundleItem{in(tea, 1)} }))

	staff := signIn(client, models.RoleManager).WithoutRedirects()
	address := "/admin/orders/" + text(order.ID)
	id := text(order.Items[0].ID)
	staff.PostJSON(address+"/fulfillments", obj{"quantities": obj{id: 1}}).AssertFound()
	wantLevel(t, ctx, mug.ID, 3, 2)
	wantLevel(t, ctx, tea.ID, 6, 3)

	// One that was sent and one that wasn't come back.
	staff.PostJSON(address+"/refunds", obj{"amount": 5000, "restock": obj{id: 2}}).AssertFound()
	wantLevel(t, ctx, mug.ID, 5, 0)
	wantLevel(t, ctx, tea.ID, 9, 0)
	client.AssertDatabaseMissing("inventory_movements", db.Values{"variant_id": set.ID})
}

func TestAnUnpaidBundleGivesItsStockBack(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	mug := sell(t, ctx, "Mug", 1200, 2)
	pair := bundleOf(t, ctx, "Pair of mugs", 2000, in(mug, 2))

	// The cart's own unpaid order holds everything, and still can be ordered again...
	cart := newCart(t, client, pair.ID, 1)
	place(t, client, cart, 2000)
	wantLevel(t, ctx, mug.ID, 2, 2)
	page := place(t, client, cart, 2000)
	wantLevel(t, ctx, mug.ID, 2, 2)

	pay(client, page, "no")
	client.Get("/checkout/orders/" + onlyOrder(t, ctx).Token).AssertOK()
	wantLevel(t, ctx, mug.ID, 2, 0)
}

func TestABundleSharesItsStockWithOtherLines(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	mug, tea := sell(t, ctx, "Mug", 1200, 3), sell(t, ctx, "Tea", 800, 9)
	set := bundleOf(t, ctx, "Tea set", 2500, in(mug, 2), in(tea, 1))

	cart := newCart(t, client, mug.ID, 1)
	quote := client.PostJSON("/api/storefront/carts/"+cart+"/items", obj{"variant_id": set.ID, "quantity": 1}).AssertOK().JSON[obj]()
	if found := problemsOf(quote); len(found) != 0 {
		t.Fatalf("one mug and a set of two are 3 mugs, but %v", found)
	}

	quote = client.PostJSON("/api/storefront/carts/"+cart+"/items", obj{"variant_id": mug.ID, "quantity": 1}).AssertOK().JSON[obj]()
	if found := problemsOf(quote); len(found) != 1 || !strings.Contains(found[0], "uses the same stock as Mug") {
		t.Fatalf("problems: %v", found)
	}
}

func TestABundleComesFromOneLocation(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	mug, tea := sell(t, ctx, "Mug", 1200, 1), sell(t, ctx, "Tea", 800, 0)
	attic := models.Location{Name: "Attic", SellsOnline: true, Position: 1}
	must(t, model.Create(ctx, &attic))
	stock := func(v models.Variant, count int64) {
		must(t, inventory.SetOnHand(ctx, count, inventory.Movement{VariantID: v.ID, LocationID: attic.ID, Key: fmt.Sprintf("attic:%d:%d", v.ID, count)}))
	}
	stock(tea, 4)
	set := bundleOf(t, ctx, "Tea set", 1900, in(mug, 1), in(tea, 1))
	if left := available(t, ctx, set); left != 0 {
		t.Fatalf("%d sets, but the mug and the tea are in different places", left)
	}

	stock(mug, 2)
	order := buyBundle(t, client, set, 2, 3800)
	client.AssertDatabaseHas("allocations", db.Values{"order_item_id": order.Items[0].ID, "variant_id": mug.ID, "location_id": attic.ID, "quantity": 2})
	client.AssertDatabaseHas("allocations", db.Values{"order_item_id": order.Items[0].ID, "variant_id": tea.ID, "location_id": attic.ID, "quantity": 2})

	sent, err := orders.Fulfill(ctx, order.ID, orders.Shipment{}, nil)
	must(t, err)
	if sent.LocationID == nil || *sent.LocationID != attic.ID {
		t.Fatalf("it left from %v", sent.LocationID)
	}
}

func TestWhatCanBeInABundle(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	mug, tea := sell(t, ctx, "Mug", 1200, 5), sell(t, ctx, "Tea", 800, 5)
	set := bundleOf(t, ctx, "Tea set", 1900, in(mug, 1), in(tea, 1))
	hat := sell(t, ctx, "Hat", 500, 0)

	for what, attempt := range map[string]struct {
		of    models.Variant
		items []catalog.BundleItem
		says  string
	}{
		"itself":         {set, []catalog.BundleItem{in(set, 1)}, "in itself"},
		"another bundle": {hat, []catalog.BundleItem{in(set, 1)}, "Tea set is a bundle too"},
		"twice the same": {hat, []catalog.BundleItem{in(mug, 1), in(mug, 1)}, "twice"},
		"none of it":     {hat, []catalog.BundleItem{in(mug, 0)}, "between 1 and 1,000"},
		"nothing real":   {hat, []catalog.BundleItem{{VariantID: 999999, Quantity: 1}}, "doesn't have this product"},
		"stock left":     {sell(t, ctx, "Scarf", 500, 3), []catalog.BundleItem{in(mug, 1)}, "set this one's stock to 0 first"},
		"in a bundle":    {mug, []catalog.BundleItem{in(hat, 1)}, "in the bundle Tea set"},
	} {
		err := resave(t, ctx, attempt.of, func(p *catalog.Product) { p.Variants[0].Bundle = attempt.items })
		if err == nil || !strings.Contains(err.Error(), attempt.says) {
			t.Errorf("%s: %v", what, err)
		}
	}

	product, err := model.Find[models.Product](ctx, mug.ProductID)
	must(t, err)
	if err := catalog.Delete(ctx, product); err == nil || !strings.Contains(err.Error(), "The bundle Tea set has this in it") {
		t.Errorf("deleting the mug: %v", err)
	}

	// A bundle that is gone doesn't hold on to anything...
	bundle, err := model.Find[models.Product](ctx, set.ProductID)
	must(t, err)
	must(t, catalog.Delete(ctx, bundle))
	must(t, catalog.Delete(ctx, product))
}

func TestABundleFollowsWhatIsInIt(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	mug, guide := sell(t, ctx, "Mug", 1200, 5), sell(t, ctx, "Guide", 800, 0)
	must(t, resave(t, ctx, mug, func(p *catalog.Product) { p.Variants[0].WeightGrams = 300 }))
	must(t, resave(t, ctx, guide, func(p *catalog.Product) {
		p.Variants[0].TrackInventory, p.Variants[0].RequiresShipping = false, false
	}))
	set := bundleOf(t, ctx, "Set", 1900, in(mug, 2), in(guide, 1))
	if set.WeightGrams != 600 || available(t, ctx, set) != 2 {
		t.Fatalf("%d grams, and %d left", set.WeightGrams, available(t, ctx, set))
	}

	must(t, resave(t, ctx, mug, func(p *catalog.Product) {
		p.Variants[0].TrackInventory, p.Variants[0].WeightGrams = false, 250
	}))
	set = slateVariant(t, ctx, "set")
	if set.TrackInventory || set.WeightGrams != 500 || available(t, ctx, set) != -1 {
		t.Fatalf("nobody counts what is in it, but the bundle is %+v", set)
	}

	// Without contents, it is a usual product with no stock.
	must(t, resave(t, ctx, set, func(p *catalog.Product) {
		p.Variants[0].Bundle, p.Variants[0].TrackInventory = []catalog.BundleItem{}, true
	}))
	if left := available(t, ctx, set); left != 0 {
		t.Fatalf("%d left", left)
	}
}

func TestAPackOfSixIsAnotherVariantOfTheSameProduct(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	soda := sell(t, ctx, "Soda", 250, 20)

	must(t, resave(t, ctx, soda, func(p *catalog.Product) {
		p.Options, p.Variants[0].OptionValues = []string{"Pack"}, []string{"Single"}
		p.Variants = append(p.Variants, catalog.Variant{SKU: "soda-6", Price: 1300, OptionValues: []string{"Six"}, Bundle: []catalog.BundleItem{in(soda, 6)}})
	}))

	six := slateVariant(t, ctx, "soda-6")
	if left := available(t, ctx, six); left != 3 {
		t.Fatalf("20 bottles are %d packs of six", left)
	}

	// Both can go at once.
	must(t, resave(t, ctx, soda, func(p *catalog.Product) {
		p.Options, p.Variants = nil, []catalog.Variant{{SKU: "soda-crate", Price: 3000, OptionValues: []string{}}}
	}))
}

func TestABundleHasNoStockOfItsOwn(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	mug := sell(t, ctx, "Mug", 1200, 5)
	set := bundleOf(t, ctx, "Mug set", 1900, in(mug, 2))
	location := mainLocation(t, ctx)

	signIn(client, models.RoleManager).PutJSON("/admin/inventory", obj{"variant_id": set.ID, "location_id": location, "on_hand": 7}).AssertInvalid("variant_id")

	key := withKey(t, client, apikeys.ReadInventory, apikeys.WriteInventory, apikeys.ReadProducts, apikeys.WriteProducts)
	key.PostJSON("/api/admin/inventory/adjustments", obj{"key": "a", "variant_id": set.ID, "location_id": location, "delta": 7}).AssertUnprocessable()
	if data := key.GetJSON("/api/admin/inventory").JSON[obj]()["data"].([]any); len(data) != 1 {
		t.Fatalf("levels: %v", data)
	}

	// Another system can save the product without knowing what is in it...
	address := "/api/admin/products/" + text(set.ProductID)
	change := obj{"title": "Two mugs", "status": "active", "variants": []obj{{"id": set.ID, "price": 1800, "sku": "mug-set"}}}
	saved := key.PutJSON(address, change).AssertOK().JSON[obj]()["variants"].([]any)[0].(obj)
	if len(saved["bundle"].([]any)) != 1 || saved["track_inventory"] != true {
		t.Fatalf("saved as %v", saved)
	}

	// ...or say it.
	change["variants"] = []obj{{"id": set.ID, "price": 1800, "bundle": []obj{{"variant_id": mug.ID, "quantity": 5}}}}
	key.PutJSON(address, change).AssertOK()
	if left := available(t, ctx, set); left != 1 {
		t.Fatalf("%d left", left)
	}
}

func TestStaffEnterAnOrderWithABundle(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	mug := sell(t, ctx, "Mug", 1200, 5)
	bundleOf(t, ctx, "Mug set", 1900, in(mug, 2))

	found := signIn(client, models.RoleManager).GetJSON("/admin/orders/variants?search=mug+set").AssertOK().JSON[[]obj]()
	if row := found[0]; row["available"] != 2.0 {
		t.Fatalf("staff see %v", row)
	}
	if left := signIn(client, models.RoleManager).GetJSON("/admin/lookups/variants?search=mug").AssertOK().JSON[obj]()["data"].([]any); len(left) != 1 {
		t.Fatalf("a bundle can't be traded in or used in a repair, but staff find %v", left)
	}
}

func TestABundleBringsItsDownloads(t *testing.T) {
	client, _, book := digitalShop(t)
	ctx := client.Context()
	set := bundleOf(t, ctx, "Book set", 1500, catalog.BundleItem{VariantID: book.Variants[0].ID, Quantity: 1})

	order := buyBundle(t, client, set, 1, 1500)
	files, err := orders.Downloads(ctx, order)
	must(t, err)
	if len(files) != 1 || order.Status != models.OrderCompleted {
		t.Fatalf("%d files, and the order is %s", len(files), order.Status)
	}
}

func TestABundleIsPrintedFromTheFilesOfWhatIsInIt(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	newBambuddy(t, client)
	dragon, stand := printed(t, client), sell(t, ctx, "Stand", 500, 10)
	set := bundleOf(t, ctx, "Dragon set", 2500, in(dragon, 3), in(stand, 1))
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)

	must(t, prints.Plan(ctx, buyBundle(t, client, set, 2, 5000).ID))

	jobs, err := model.Query[models.PrintJob]().Get(ctx)
	must(t, err)
	if len(jobs) != 1 || jobs[0].Prints != 3 {
		t.Fatalf("six dragons at two a print: %+v", jobs)
	}
}

// bundleInShopify has the same mug, tea and set of both in two systems.
func bundleInShopify(t testing.TB, leader string) (s *syncTest, mug, tea models.Variant) {
	t.Helper()
	s = newSync(t)
	mug, tea = sell(t, s.ctx, "Mug", 1200, 10), sell(t, s.ctx, "Tea", 800, 30)
	bundleOf(t, s.ctx, "Set", 1900, in(mug, 1), in(tea, 2))
	s.shopify.add("Mug", "mug", "12.00", 7)
	s.shopify.add("Tea", "tea", "8.00", 30)
	s.shopify.add("Set", "set", "19.00", 2)

	connections := map[string]models.SyncConnection{"shopify": s.connect("shopify"), "slate": s.connect("slate")}
	s.run()
	s.rule(connections[leader], models.SyncTwoWays, connector.Stock)
	s.place(connections["slate"])
	s.start(connections["shopify"], connections["slate"])
	s.run()
	s.run()
	s.healthy()

	return s, mug, tea
}

func (s *syncTest) wantInShopify(mug, tea, set int64) {
	s.t.Helper()
	for sku, want := range map[string]int64{"mug": mug, "tea": tea, "set": set} {
		s.want(sku+" in Shopify", s.shopify.sku(sku).stock["loc-main"], want)
	}
}

func TestSyncKeepsBundlesUpToDate(t *testing.T) {
	s, mug, tea := bundleInShopify(t, "slate")
	s.wantInShopify(10, 30, 10)

	// Shopify sells a set and a mug at once, and doesn't know they're related...
	s.shopify.sku("set").stock["loc-main"]--
	s.shopify.sku("mug").stock["loc-main"]--
	s.run()
	s.run()
	s.healthy()
	wantLevel(t, s.ctx, mug.ID, 8, 0)
	wantLevel(t, s.ctx, tea.ID, 28, 0)
	s.wantInShopify(8, 28, 8)

	// What Slate sells changes the bundle everywhere.
	s.sellInSlate(tea, 20, "tea")
	s.run()
	s.wantInShopify(8, 8, 4)
}

func TestOnlySlateKnowsHowManyBundlesThereAre(t *testing.T) {
	s, mug, tea := bundleInShopify(t, "shopify")
	wantLevel(t, s.ctx, mug.ID, 7, 0)
	wantLevel(t, s.ctx, tea.ID, 30, 0)
	s.wantInShopify(7, 30, 7)
}

func TestSquareKnowsHowManyBundlesThereAre(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	square := newSquare(client)
	mug := sell(t, ctx, "Mug", 1200, 10)
	set := bundleOf(t, ctx, "Mug set", 2000, in(mug, 2))
	square.items = []obj{squareItem("I1", "Mug", "mug", 1200), squareItem("I2", "Mug set", "mug-set", 2000)}
	square.counts = []obj{
		{"catalog_object_id": "I1-V", "location_id": "L1", "state": "IN_STOCK", "quantity": "8"},
		{"catalog_object_id": "I2-V", "location_id": "L1", "state": "IN_STOCK", "quantity": "50"},
	}
	last := func(kind, item string) (quantity any) {
		for _, change := range square.sent {
			if entry, ok := change[kind].(obj); ok && entry["catalog_object_id"] == item {
				quantity = entry["quantity"]
			}
		}

		return quantity
	}

	connectSquare(t, client, "square")
	deliverEvents(t, client)
	if left := available(t, ctx, set); left != 4 || last("physical_count", "I2-V") != "4" {
		t.Fatalf("%d sets, and Square heard %v", left, last("physical_count", "I2-V"))
	}

	// A set that is sold in person takes two mugs, which Square has to hear...
	square.changes = []obj{{"type": "ADJUSTMENT", "adjustment": obj{
		"id": "C1", "catalog_object_id": "I2-V", "location_id": "L1", "from_state": "IN_STOCK", "to_state": "SOLD", "quantity": "1",
	}}}
	must(t, client.Tick("module:square:sync"))
	must(t, client.Tick("module:square:sync"))
	deliverEvents(t, client)
	wantLevel(t, ctx, mug.ID, 6, 0)
	if last("adjustment", "I1-V") != "2" || last("physical_count", "I2-V") != "3" {
		t.Fatalf("Square heard %v", square.sent)
	}

	// ...and a mug that is sold there leaves fewer sets.
	square.changes = []obj{{"type": "ADJUSTMENT", "adjustment": obj{
		"id": "C2", "catalog_object_id": "I1-V", "location_id": "L1", "from_state": "IN_STOCK", "to_state": "SOLD", "quantity": "1",
	}}}
	must(t, client.Tick("module:square:sync"))
	deliverEvents(t, client)
	if last("physical_count", "I2-V") != "2" {
		t.Fatalf("Square heard %v", square.sent)
	}
}

func TestABundleHasItsOwnWholesalePrice(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	mug := sell(t, ctx, "Mug", 1200, 48)
	set := bundleOf(t, ctx, "Case of mugs", 14000, in(mug, 12))
	list := priceList(t, ctx, models.PriceList{Name: "Shops"})
	onList(t, ctx, list, set, 1, 1, pricing.Tier{Quantity: 1, Price: 9000})
	company(t, ctx, models.Company{Name: "Corner Shop", PriceListID: &list.ID}, "shop@example.com")

	shop := customer(t, client, "shop@example.com")
	quote := shop.GetJSON("/api/storefront/carts/" + newCart(t, shop, set.ID, 4)).JSON[obj]()
	if quote["subtotal"] != 36000.0 || len(problemsOf(quote)) != 0 {
		t.Fatalf("%v, %v", quote["subtotal"], problemsOf(quote))
	}
}

func TestStoresShareTheStockOfABundle(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	mug := sell(t, ctx, "Mug", 1200, 5)
	set := bundleOf(t, ctx, "Mug set", 1900, in(mug, 2))
	second, _ := secondStore(t, client)
	offerIn(t, ctx, set, models.FirstStore, second.ID)

	// The second store sells the bundle, but not the mug by itself.
	page := client.GetJSON(sodas + "/api/storefront/products/mug-set").AssertOK().JSON[obj]()
	variant := page["variants"].([]any)[0].(obj)
	if variant["available"] != true || variant["bundle"].([]any)[0].(obj)["handle"] != nil {
		t.Fatalf("the second store says %v", variant)
	}
}

func TestEmailsListWhatIsInABundle(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	mug := sell(t, ctx, "Mug", 1200, 6)
	pair := bundleOf(t, ctx, "Pair of mugs", 2000, in(mug, 2))

	order := buyBundle(t, client, pair, 2, 4000)
	must(t, client.Tick("deliver-events"))
	sent.AssertSent(func(_ mails.Order, email *mail.Email) bool {
		return strings.Contains(email.HTML, "In each one: 2 × Mug")
	})

	signIn(client, models.RoleManager).WithoutRedirects().
		PostJSON("/admin/orders/"+text(order.ID)+"/fulfillments", obj{"quantities": obj{text(order.Items[0].ID): 1}, "notify": true}).AssertFound()
	must(t, client.Tick("deliver-events"))
	sent.AssertSent(func(m mails.Order, email *mail.Email) bool {
		return m.Fulfillment != nil && strings.Contains(email.HTML, "2 × Mug") && !strings.Contains(email.HTML, "In each one")
	})
}
