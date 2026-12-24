package feature_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/apikeys"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const sodas = "http://sodas.example.com"

// secondStore adds a store, and returns the context that is about it.
func secondStore(t testing.TB, client *laraveltest.Client) (models.Store, context.Context) {
	t.Helper()
	row := models.Store{Name: "Craft Sodas", URL: new(sodas), Email: "hello@sodas.example.com", ReplyTo: "help@sodas.example.com"}
	must(t, model.Create(client.Context(), &row))
	ctx, err := store.On(client.Context(), row.ID)
	must(t, err)

	return row, ctx
}

// offer says which stores sell a product.
func offer(t testing.TB, ctx context.Context, v models.Variant, stores ...int64) {
	t.Helper()
	products := []models.Product{{ID: v.ProductID}}
	found, err := model.Find[models.Product](ctx, v.ProductID)
	must(t, err)
	products[0] = found
	must(t, catalog.Load(ctx, products, "collections"))
	input := catalog.Describe(products[0])
	input.StoreIDs = stores
	_, err = catalog.Save(ctx, input)
	must(t, err)
}

func titles(res *webtest.Response) string {
	found := []string{}
	for _, p := range res.AssertOK().JSON[obj]()["data"].([]any) {
		found = append(found, p.(obj)["title"].(string))
	}
	slices.Sort(found)

	return strings.Join(found, ", ")
}

func TestEachStoreSellsItsOwnProducts(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	second, there := secondStore(t, client)
	game, cola := sell(t, ctx, "Game", 6000, 3), sell(t, there, "Cola", 300, 10)
	both := sell(t, ctx, "Sticker", 100, 5)
	offer(t, ctx, both, models.FirstStore, second.ID)

	if got := titles(client.GetJSON(api + "/products")); got != "Game, Sticker" {
		t.Errorf("the first store sells %s", got)
	}
	if got := titles(client.GetJSON(sodas + api + "/products")); got != "Cola, Sticker" {
		t.Errorf("the second store sells %s", got)
	}
	client.GetJSON(api + "/products/cola").AssertNotFound()
	client.GetJSON(sodas + api + "/products/game").AssertNotFound()
	client.GetJSON(sodas+api+"/store").AssertJSONPath("name", "Craft Sodas")

	cart := client.PostJSON(sodas+api+"/carts", obj{}).AssertCreated().JSON[obj]()["token"].(string)
	client.PostJSON(sodas+api+"/carts/"+cart+"/items", obj{"variant_id": game.ID, "quantity": 1}).AssertInvalid("variant_id")
	client.PostJSON(sodas+api+"/carts/"+cart+"/items", obj{"variant_id": cola.ID, "quantity": 1}).AssertOK()

	// Nobody takes a cart to the other store...
	client.GetJSON(api + "/carts/" + cart).AssertNotFound()
	client.Get("/checkout/" + cart).AssertNotFound()

	// What is taken out of the store leaves carts too...
	offer(t, ctx, cola, models.FirstStore)
	quote := client.GetJSON(sodas + api + "/carts/" + cart).AssertOK().JSON[obj]()
	if len(quote["problems"].([]any)) == 0 && len(quote["lines"].([]any)) > 0 {
		t.Errorf("the cart still sells it: %v", quote)
	}
}

func TestAnOrderBelongsToItsStore(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	enable(t, ctx, "test_payments", nil)
	second, there := secondStore(t, client)
	flatRate(t, ctx, 900)
	must(t, model.Create(ctx, &models.ShippingRate{StoreID: second.ID, Name: "Crate", Amount: 500, Active: true}))
	must(t, addDiscount(ctx, models.Discount{Kind: models.DiscountPercentage, Value: 1000, Active: true}, "GAMES"))
	must(t, addDiscount(there, models.Discount{Kind: models.DiscountPercentage, Value: 5000, Active: true}, "SODA"))
	cola := sell(t, there, "Cola", 1000, 10)

	cart := client.PostJSON(sodas+api+"/carts", obj{}).AssertCreated().JSON[obj]()["token"].(string)
	client.PostJSON(sodas+api+"/carts/"+cart+"/items", obj{"variant_id": cola.ID, "quantity": 2}).AssertOK()
	client.PutJSON(sodas+api+"/carts/"+cart+"/discount", obj{"code": "GAMES"}).AssertJSONPath("problems.0.field", "discount_code").AssertJSONPath("discount_total", 0)
	client.PutJSON(sodas+api+"/carts/"+cart+"/discount", obj{"code": "SODA"}).AssertOK().AssertJSONPath("discount_total", 1000)

	payment := client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON(sodas+"/checkout/"+cart, checkoutForm(1500)).
		AssertStatus(409).Header.Get("X-Inertia-Location")
	if !strings.HasPrefix(payment, sodas+"/") {
		t.Fatalf("the shopper pays at %s", payment)
	}
	pay(client, payment, "yes")

	order := onlyOrder(t, ctx)
	if order.StoreID != second.ID || order.Total != 1500 {
		t.Fatalf("store %d, total %d", order.StoreID, order.Total)
	}
	client.Get(sodas+"/checkout/orders/"+order.Token).AssertOK().AssertProp("order.payment_status", "paid")
	client.Get("/checkout/orders/" + order.Token).AssertNotFound()

	// The email is the store's own, though it is sent in the background...
	must(t, client.Tick("deliver-events"))
	sent.AssertSent(func(_ mails.Order, email *mail.Email) bool {
		return email.From.Email == "hello@sodas.example.com" && email.From.Name == "Craft Sodas" && email.ReplyTo[0].Email == "help@sodas.example.com" &&
			strings.Contains(email.HTML, sodas+"/checkout/orders/"+order.Token) && !strings.Contains(email.HTML, "Corner Shop")
	})

	// One customer has an account at both, which shows the orders of each...
	robin := customer(t, client, "shopper@example.com")
	if n := len(robin.GetJSON(api + "/account/orders").AssertOK().JSON[obj]()["data"].([]any)); n != 0 {
		t.Errorf("%d orders in the first store", n)
	}
	if n := len(robin.GetJSON(sodas + api + "/account/orders").AssertOK().JSON[obj]()["data"].([]any)); n != 1 {
		t.Errorf("%d orders in the second store", n)
	}

	reader := withKey(t, client, apikeys.ReadOrders)
	reader.GetJSON("/api/admin/orders?store_id="+text(second.ID)).AssertJSONPath("data.0.store_id", second.ID)
	reader.GetJSON("/api/admin/orders?store_id=1").AssertJSONCount("data", 0)
	manager := signIn(client, models.RoleManager)
	manager.Get("/admin/orders").AssertProp("orders.data.0.number", order.Number)
	manager.Get("/admin/orders?store_id=1").AssertPropCount("orders.data", 0)
	manager.Get("/admin").AssertProp("summary.orders", 1)
	manager.Get("/admin?store_id=1").AssertProp("summary.orders", 0).AssertProp("summary.sales", 0)
}

func TestEachStoreHasItsOwnSiteAndRedirects(t *testing.T) {
	client := tests.New(t)
	second, _ := secondStore(t, client)
	visitor := client.WithoutRedirects()
	deploy := func(address, home string) {
		withKey(t, client, apikeys.WriteSite).Upload(address+"/api/admin/site/releases", nil, webtest.File{
			Field: "site", Name: "site.zip", Content: zipOf(t, map[string]string{"index.html": home}),
		}).AssertCreated()
	}
	deploy("", "Games")
	deploy(sodas, "Sodas")

	visitor.Get("/").AssertSee("Games")
	visitor.Get(sodas + "/").AssertSee("Sodas")

	owner := signIn(client, models.RoleOwner)
	owner.WithoutRedirects().WithHeader("X-Store", text(second.ID)).PostJSON("/admin/redirects", obj{"from": "/old", "to": "/new"}).AssertFound()
	owner.WithoutRedirects().PostJSON("/admin/redirects", obj{"from": "/old", "to": "/games"}).AssertFound()
	visitor.Get("/old").AssertRedirect("/games")
	visitor.Get(sodas + "/old").AssertRedirect("/new")
	owner.Get("/admin/redirects?store="+text(second.ID)).AssertPropCount("redirects.data", 1).AssertProp("redirects.data.0.path", "/old").AssertProp("redirects.data.0.target", "/new")

	owner.Get("/admin/site").AssertPropCount("releases", 1).AssertProp("releases.0.active", true).AssertProp("url", sodas)
	owner.WithoutRedirects().WithHeader("X-Store", text(second.ID)).DeleteJSON("/admin/site").AssertFound()
	visitor.Get(sodas + "/").AssertSee("There is no storefront here yet")
	visitor.Get("/").AssertSee("Games")
}

func TestStaffWorkOnOneStoreAtATime(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	manager := signIn(client, models.RoleManager)
	manager.Get("/admin/collections").AssertProp("store.name", "Corner Shop").AssertPropCount("stores", 1)

	second, _ := secondStore(t, client)
	add := func(browser *laraveltest.Client, title string) models.Collection {
		browser.WithoutRedirects().PostJSON("/admin/collections", obj{"title": title}).AssertFound()
		found, err := model.Query[models.Collection]().OrderByDesc("id").First(ctx)
		must(t, err)

		return found
	}

	// The choice lasts until another...
	manager.Get("/admin/collections?store="+text(second.ID)).AssertProp("store.name", "Craft Sodas")
	if c := add(manager, "Root beers"); c.StoreID != second.ID {
		t.Errorf("the collection is in store %d", c.StoreID)
	}
	// ...but a page that someone left open is still about the store it shows.
	if c := add(manager.WithHeader("X-Store", "1"), "Puzzles"); c.StoreID != models.FirstStore {
		t.Errorf("the collection is in store %d", c.StoreID)
	}
	manager.WithHeader("X-Store", "99").PostJSON("/admin/collections", obj{"title": "Nowhere"}).AssertInvalid("store")

	manager.Get("/admin/collections").AssertPropCount("collections", 1).AssertProp("collections.0.title", "Root beers")
	manager.Get("/admin/products/create").AssertProp("product.store_ids.0", second.ID)
	manager.Get("/admin/collections?store=1").AssertPropCount("collections", 1).AssertProp("collections.0.title", "Puzzles")

	manager.WithoutRedirects().WithHeader("X-Store", text(second.ID)).PostJSON("/admin/settings/shipping-rates", obj{"name": "Crate", "amount": 500, "active": true}).AssertFound()
	client.AssertDatabaseHas("shipping_rates", db.Values{"name": "Crate", "store_id": second.ID})
	manager.Get("/admin/settings").AssertPropCount("shipping_rates", 0)

	// The admin is the same at every store's address...
	manager.Get(sodas+"/admin/collections").AssertProp("store.name", "Corner Shop")

	manager.Get("/admin/stores").AssertForbidden()
}

func TestOwnersAddStores(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner := signIn(client, models.RoleOwner)
	form := func(name, address string) obj { return obj{"name": name, "url": address} }

	for _, address := range []string{"", "sodas.example.com", "https://sodas.example.com/shop", "ftp://sodas.example.com", "https://LOCALHOST", "https://user@sodas.example.com"} {
		owner.PostJSON("/admin/stores", form("Sodas", address)).AssertInvalid("url")
	}

	owner.WithHeader("X-Store", "1").PostJSON("/admin/stores", form("Sodas", "https://Sodas.Example.com/")).AssertOK().AssertProp("store.name", "Sodas")
	client.AssertDatabaseHas("stores", db.Values{"name": "Sodas", "url": "https://sodas.example.com"})
	owner.PostJSON("/admin/stores", form("Again", "http://sodas.example.com:8080")).AssertInvalid("url")

	row, err := model.Query[models.Store]().OrderByDesc("id").First(ctx)
	must(t, err)
	owner.WithoutRedirects().PutJSON("/admin/stores/"+text(row.ID), form("Craft", "https://craft.example.com")).AssertFound()
	client.GetJSON("https://craft.example.com"+api+"/store").AssertJSONPath("name", "Craft")

	owner.PutJSON("/admin/stores/1", form("Other", "https://other.example.com")).AssertInvalid("name")
	owner.DeleteJSON("/admin/stores/1").AssertInvalid("store")

	must(t, model.Create(ctx, &models.ShippingRate{StoreID: row.ID, Name: "Crate", Active: true}))
	owner.DeleteJSON("/admin/stores/" + text(row.ID)).AssertInvalid("store")
	_, err = model.Query[models.ShippingRate]().Delete(ctx)
	must(t, err)
	owner.WithoutRedirects().DeleteJSON("/admin/stores/" + text(row.ID)).AssertFound()
	client.AssertDatabaseCount("stores", 1)
}

func TestProductsAreSoldInAtLeastOneStore(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	second, there := secondStore(t, client)
	keys := withKey(t, client, apikeys.ReadProducts, apikeys.WriteProducts)
	mug := obj{"title": "Mug", "status": "active", "variants": []obj{{"price": 900}}}

	made := keys.PostJSON("/api/admin/products", mug).AssertCreated().JSON[obj]()
	id := text(int64(made["id"].(float64)))
	client.AssertDatabaseEmpty("product_store")

	mug["store_ids"] = []int64{}
	keys.PutJSON("/api/admin/products/"+id, mug).AssertInvalid("store_ids")
	mug["store_ids"] = []int64{second.ID, 99}
	keys.PutJSON("/api/admin/products/"+id, mug).AssertInvalid("store_ids")
	mug["store_ids"] = []int64{second.ID}
	keys.PutJSON("/api/admin/products/"+id, mug).AssertOK().AssertJSONPath("store_ids.0", second.ID)
	client.GetJSON(api + "/products/mug").AssertNotFound()

	// Software that doesn't know stores leaves them alone...
	delete(mug, "store_ids")
	keys.PutJSON("/api/admin/products/"+id, mug).AssertOK().AssertJSONPath("store_ids.0", second.ID)
	keys.GetJSON("/api/admin/products?store_id=1").AssertJSONCount("data", 0)

	product, err := model.Find[models.Product](ctx, int64(made["id"].(float64)))
	must(t, err)
	must(t, catalog.Delete(ctx, product))
	importCSV(t, there, importer.Products, oldProducts)
	if got := titles(client.GetJSON(api + "/products")); got != "" {
		t.Errorf("the first store sells %s", got)
	}
}

func TestSyncKeepsToTheStoreOfAConnection(t *testing.T) {
	s := newSync(t)
	second, there := secondStore(t, s.client)
	sell(t, s.ctx, "Game", 6000, 3)
	sell(t, there, "Cola", 300, 10)

	s.woo.add("Ginger ale", "ALE", "4.00", 6)
	slate, shopify, woo := s.connect("slate"), s.connect("shopify"), models.SyncConnection{}
	first := s.ctx
	s.ctx = there
	woo = s.connect("woocommerce")
	s.ctx = first
	s.want("store of WooCommerce", woo.StoreID, second.ID)
	s.run()

	for _, c := range []models.SyncConnection{shopify, woo} {
		must(t, syncing.AddProducts(s.ctx, s.reload(c), true))
	}
	s.start(slate, shopify, woo)
	s.run()
	s.run()
	s.healthy()

	s.want("products in Shopify", len(s.shopify.products), 1)
	s.want("game in Shopify", s.shopify.sku("game") != nil, true)
	s.want("products in WooCommerce", len(s.woo.products), 2)
	s.want("cola in WooCommerce", s.woo.sku("cola") != nil, true)

	// What is new in a system goes to its store...
	must(t, syncing.AddProducts(s.ctx, s.reload(slate), true))
	s.run()
	s.run()
	s.healthy()
	s.want("products in Shopify after", len(s.shopify.products), 1)
	ale := slateVariant(t, s.ctx, "ALE")
	s.client.AssertDatabaseHas("product_store", db.Values{"product_id": ale.ProductID, "store_id": second.ID})
}

func TestOtherAddressesAreRefusedInProduction(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_ENV": "production", "APP_URL": "https://shop.example.com"}))
	secondStore(t, client)

	client.GetJSON("https://shop.example.com" + api + "/store").AssertOK()
	client.GetJSON("https://sodas.example.com" + api + "/store").AssertOK()
	client.GetJSON("https://evil.example" + api + "/store").AssertStatus(400)
}

func TestMarketingIsOnlyForTheFirstStore(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	secondStore(t, client)
	_, err := model.Query[models.MarketingSettings]().Update(ctx, db.Values{"signup_form": true})
	must(t, err)

	client.PostJSON(sodas+api+"/signups", obj{"email": "robin@example.com"}).AssertInvalid("email")
	client.PostJSON(api+"/signups", obj{"email": "robin@example.com"}).AssertNoContent()
}

func TestSinglesAreSoldInTheStoreThatAddsThem(t *testing.T) {
	client := tests.New(t)
	second, _ := secondStore(t, client)
	newMarket(t, client)
	signIn(client, models.RoleManager).WithoutRedirects().WithHeader("X-Store", text(second.ID)).PostJSON("/admin/singles", obj{
		"source": "scryfall", "source_id": boltID, "language": "en", "location_id": mainLocation(t, client.Context()), "key": "one",
		"copies": []obj{{"condition": "nm", "finish": "Normal", "quantity": 4, "price": 200}},
	}).AssertValid()

	client.GetJSON(api + "/card-games").AssertJSON([]any{})
	client.GetJSON(sodas+api+"/card-games").AssertJSONPath("0.sets.0.count", 1)
}
