package feature_test

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

type syncTest struct {
	*systems

	t      testing.TB
	client *laraveltest.Client
	ctx    context.Context
}

func newSync(t testing.TB) *syncTest {
	client := tests.New(t)
	// The clock only moves when a test says so...
	client.TravelTo(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))

	return &syncTest{newSystems(client), t, client, client.Context()}
}

func (s *syncTest) connect(name string) models.SyncConnection {
	s.t.Helper()

	settings := map[string]map[string]string{
		"slate":       {},
		"shopify":     {"shop": "my-shop.myshopify.com", "client_id": "id", "client_secret": "secret"},
		"lightspeed":  {"client_id": "id", "client_secret": "secret", "sku": "custom SKU"},
		"woocommerce": {"site": "https://woo.example.com", "key": "ck", "secret": "cs"},
		"ebay": {
			"client_id": "app-1", "client_secret": "secret", "redirect_name": "Slate-RuName", "deletion_token": deletionToken, "country": "US",
			"postal_code": "49426", "markup": "10",
		},
		"etsy": {"client_id": "keystring", "client_secret": "shared", "markup": "10"},
	}[name]

	c, err := syncing.Configure(s.ctx, models.SyncConnection{Connector: name}, "", settings)
	must(s.t, err)

	if name == "lightspeed" || name == "ebay" || name == "etsy" {
		address, err := syncing.StartSignIn(s.ctx, c)
		must(s.t, err)

		parsed, err := url.Parse(address)
		must(s.t, err)
		s.etsy.challenge = parsed.Query().Get("code_challenge")

		c, err = syncing.FinishSignIn(s.ctx, url.Values{"code": {"abc"}, "state": {parsed.Query().Get("state")}})
		must(s.t, err)
	}

	return s.reload(c)
}

func (s *syncTest) reload(c models.SyncConnection) models.SyncConnection {
	s.t.Helper()

	found, err := model.Find[models.SyncConnection](s.ctx, c.ID)
	must(s.t, err)

	return found
}

// run lets time pass and syncs everything until nothing is left to do.
func (s *syncTest) run() {
	s.t.Helper()
	s.client.Travel(2 * time.Minute)
	deliverEvents(s.t, s.client)
	must(s.t, s.client.Tick("sync-1"))
	deliverEvents(s.t, s.client)
	must(s.t, s.client.Tick("sync-1"))
}

func (s *syncTest) healthy() {
	s.t.Helper()

	connections, err := model.Query[models.SyncConnection]().Get(s.ctx)
	must(s.t, err)

	for _, c := range connections {
		if c.LastError != "" {
			s.t.Fatalf("%s failed: %s", c.Name, c.LastError)
		}
	}
}

func (s *syncTest) rule(source models.SyncConnection, mode string, fields ...connector.Field) {
	s.t.Helper()

	rules := make([]syncing.Rule, len(fields))
	for i, field := range fields {
		rules[i] = syncing.Rule{Field: field, Mode: mode, ConnectionID: &source.ID}
	}

	must(s.t, syncing.SetRules(s.ctx, rules))
	s.run()
}

func (s *syncTest) start(connections ...models.SyncConnection) {
	s.t.Helper()

	for _, c := range connections {
		must(s.t, syncing.Send(s.ctx, s.reload(c), true, false))
	}
}

func (s *syncTest) want(what string, got, want any) {
	s.t.Helper()

	if got != want {
		s.t.Errorf("%s is %v, want %v", what, got, want)
	}
}

func slateVariant(t testing.TB, ctx context.Context, sku string) models.Variant {
	t.Helper()

	v, err := model.Query[models.Variant]().WhereEq("sku", sku).With("product").First(ctx)
	must(t, err)

	return v
}

func (s *syncTest) sellInSlate(v models.Variant, units int64, key string) {
	s.t.Helper()
	must(s.t, inventory.Apply(s.ctx, inventory.Movement{
		Kind:      models.MovementSold,
		VariantID: v.ID, LocationID: mainLocation(s.t, s.ctx), OnHand: -units, Reason: "sold", Key: key,
	}))
}

func TestSyncSendsNothingUntilItIsAllowed(t *testing.T) {
	s := newSync(t)
	s.shopify.add("Mug", "MUG", "12.00", 5)
	s.lightspeed.add("Mug from the till", "mug", "14.00", 9)

	shopify, lightspeed := s.connect("shopify"), s.connect("lightspeed")
	s.run()
	s.rule(shopify, models.SyncOneWay, connector.Title, connector.Price)
	s.rule(lightspeed, models.SyncOneWay, connector.Stock)
	s.run()
	s.healthy()

	s.want("writes to Shopify", len(s.shopify.writes), 0)
	s.want("writes to Lightspeed", len(s.lightspeed.writes), 0)

	waiting, err := syncing.WaitingFor(s.ctx, s.reload(lightspeed))
	must(t, err)
	s.want("products waiting for Lightspeed", waiting.Products, 1)

	waiting, err = syncing.WaitingFor(s.ctx, s.reload(shopify))
	must(t, err)
	s.want("counts waiting for Shopify", waiting.Levels, 1)

	s.start(shopify, lightspeed)
	s.run()
	s.healthy()

	s.want("title in Lightspeed", s.lightspeed.items[0].title, "Mug")
	s.want("price in Lightspeed", s.lightspeed.items[0].price, "12.00")
	s.want("stock in Shopify", s.shopify.sku("MUG").stock["loc-main"], int64(9))
	s.want("title in Shopify", s.shopify.products[0].title, "Mug")
}

func TestSyncEachFieldHasItsOwnSource(t *testing.T) {
	s := newSync(t)
	p := s.shopify.add("Mug", "MUG", "12.00", 5)
	item := s.lightspeed.add("mug", "MUG", "14.00", 5)
	shopify, lightspeed := s.connect("shopify"), s.connect("lightspeed")
	s.run()
	s.rule(shopify, models.SyncOneWay, connector.Title)
	s.rule(lightspeed, models.SyncOneWay, connector.Price)
	s.start(shopify, lightspeed)
	s.run()

	s.want("title in Lightspeed", item.title, "Mug")
	s.want("price in Shopify", p.variants[0].price, "14.00")

	// A change that isn't made at the source is put back...
	item.title = "Cup"
	p.variants[0].price = "1.00"
	s.run()
	s.healthy()

	s.want("title in Lightspeed", item.title, "Mug")
	s.want("price in Shopify", p.variants[0].price, "14.00")

	item.price = "15.5"
	s.run()
	s.want("price in Shopify", p.variants[0].price, "15.50")
}

func TestSyncTwoWaysTakesChangesFromEverywhere(t *testing.T) {
	s := newSync(t)
	p := s.shopify.add("Mug", "MUG", "12.00", 5)
	item := s.lightspeed.add("Mug", "MUG", "12.00", 5)
	shopify, lightspeed := s.connect("shopify"), s.connect("lightspeed")
	s.run()
	s.rule(shopify, models.SyncTwoWays, connector.Title)
	s.start(shopify, lightspeed)
	s.run()

	item.title = "Big mug"
	s.run()
	s.want("title in Shopify", p.title, "Big mug")

	p.title = "Huge mug"
	s.run()
	s.want("title in Lightspeed", item.title, "Huge mug")

	// Both change before either is read. The source of truth wins...
	p.title, item.title = "From Shopify", "From Lightspeed"
	s.run()
	s.healthy()
	s.want("title in Shopify", p.title, "From Shopify")
	s.want("title in Lightspeed", item.title, "From Shopify")
}

func TestSyncAddsUpSalesInEverySystem(t *testing.T) {
	s := newSync(t)
	mug := sell(t, s.ctx, "MUG", 1200, 10)
	v := s.shopify.add("Mug", "mug", "12.00", 3).variants[0]
	item := s.lightspeed.add("Mug", "mug", "12.00", 10)
	woo := s.woo.add("Mug", "mug", "12.00", 0)

	shopify, slate, lightspeed, wooCommerce := s.connect("shopify"), s.connect("slate"), s.connect("lightspeed"), s.connect("woocommerce")
	s.run()
	s.rule(lightspeed, models.SyncTwoWays, connector.Stock)
	s.place(slate)
	s.place(wooCommerce)
	s.start(slate, shopify, lightspeed, wooCommerce)
	s.run()
	s.healthy()

	everywhere := func(want int64) {
		t.Helper()

		onHand, _ := level(t, s.ctx, mug.ID)
		s.want("stock in Slate", onHand, want)
		s.want("stock in Shopify", v.stock["loc-main"], want)
		s.want("stock in Lightspeed", item.onHand-item.reserved, want)
		s.want("stock in WooCommerce", quantity(t, woo), want)
	}
	everywhere(10)

	// Every system sells before any of them hears of the others...
	s.sellInSlate(mug, 1, "sale:1")
	v.stock["loc-main"] -= 2
	item.onHand--
	s.lightspeed.changed, s.lightspeed.moved = map[string]bool{}, []string{item.id}
	woo["stock_quantity"] = quantity(t, woo) - 3
	s.woo.orders = []obj{{"id": 1, "line_items": []obj{{"product_id": woo["id"], "variation_id": 0}}}}
	s.run()
	s.healthy()
	everywhere(3)

	// Reading it all again changes nothing...
	s.client.Travel(7 * time.Hour)
	s.run()
	everywhere(3)

	// Units on a layaway can't be sold, and stay on the shelf...
	item.reserved, s.lightspeed.moved = 1, []string{item.id}
	s.run()
	everywhere(2)
	s.want("units on the shelf in Lightspeed", item.onHand, int64(3))
}

// place says that a connection's only location is the main shop.
func (s *syncTest) place(c models.SyncConnection) {
	s.t.Helper()

	location, err := model.Query[models.SyncLocation]().WhereEq("sync_connection_id", c.ID).First(s.ctx)
	must(s.t, err)

	main, err := model.Query[models.SyncLocation]().WhereEq("name", "Main Street").WhereNotNull("sync_place_id").OrderBy("id").First(s.ctx)
	must(s.t, err)

	must(s.t, syncing.SetPlaces(s.ctx, s.reload(c), []syncing.Place{{LocationID: location.ID, PlaceID: main.SyncPlaceID}}))
	s.run()
}

func TestSyncNeverOverwritesASaleItHasNotSeen(t *testing.T) {
	s := newSync(t)
	v := s.shopify.add("Mug", "MUG", "12.00", 10).variants[0]
	item := s.lightspeed.add("Mug", "MUG", "12.00", 10)
	shopify, lightspeed := s.connect("shopify"), s.connect("lightspeed")
	s.run()
	s.rule(lightspeed, models.SyncTwoWays, connector.Stock)
	s.start(shopify, lightspeed)
	s.run()

	item.onHand = 8
	sold := false
	s.shopify.before = func(query string) httpclienttest.Answer {
		// A shopper is faster than the write...
		if strings.Contains(query, "inventorySetQuantities") && !sold {
			sold = true
			v.stock["loc-main"]--
		}

		return nil
	}
	s.run()
	s.run()
	s.healthy()

	s.want("the shopper was faster", sold, true)
	s.want("stock in Shopify", v.stock["loc-main"], int64(7))
	s.want("stock in Lightspeed", item.onHand, int64(7))
}

func TestSyncFindsOutWhatHappenedToACountThatGotNoAnswer(t *testing.T) {
	for name, arrives := range map[string]bool{"it arrived": true, "it got lost": false} {
		t.Run(name, func(t *testing.T) {
			s := newSync(t)
			v := s.shopify.add("Mug", "MUG", "12.00", 10).variants[0]
			item := s.lightspeed.add("Mug", "MUG", "12.00", 10)
			shopify, lightspeed := s.connect("shopify"), s.connect("lightspeed")
			s.run()
			s.rule(lightspeed, models.SyncTwoWays, connector.Stock)
			s.start(shopify, lightspeed)
			s.run()

			item.onHand = 6
			s.shopify.before = func(query string) httpclienttest.Answer {
				if !strings.Contains(query, "inventorySetQuantities") {
					return nil
				}

				if arrives {
					v.stock["loc-main"] = 6
				}
				s.shopify.before = nil

				return httpclienttest.FailedConnection()
			}
			s.run()
			s.client.Travel(time.Minute)
			s.run()
			s.run()
			s.healthy()

			s.want("stock in Shopify", v.stock["loc-main"], int64(6))
			s.want("stock in Lightspeed", item.onHand, int64(6))
		})
	}
}

func TestSyncIgnoresACountThatItJustReplaced(t *testing.T) {
	s := newSync(t)
	v := s.shopify.add("Mug", "MUG", "12.00", 10).variants[0]
	item := s.lightspeed.add("Mug", "MUG", "12.00", 10)
	shopify, lightspeed := s.connect("shopify"), s.connect("lightspeed")
	s.run()
	s.rule(lightspeed, models.SyncTwoWays, connector.Stock)
	s.start(shopify, lightspeed)
	item.onHand = 8
	s.run()
	s.want("stock in Shopify", v.stock["loc-main"], int64(8))

	// Shopify still shows the old count for a moment...
	v.stock["loc-main"] = 10
	must(t, syncing.CheckNow(s.ctx, s.reload(shopify), false))
	must(t, s.client.Tick("sync-1"))
	v.stock["loc-main"] = 8
	s.run()
	s.want("stock in Lightspeed", item.onHand, int64(8))

	// ...but two returns are two returns.
	v.stock["loc-main"] = 10
	s.run()
	s.want("stock in Lightspeed", item.onHand, int64(10))
}

func TestSyncMatchesItemsWithTheVariantsOfAProduct(t *testing.T) {
	s := newSync(t)
	// The point of sale keeps each size as an item of its own...
	small := s.lightspeed.add("Shirt small", "SHIRT-S", "20.00", 4)
	large := s.lightspeed.add("Shirt large", "SHIRT-L", "20.00", 6)
	lightspeed := s.connect("lightspeed")
	s.run()

	shirt := s.shopify.add("Shirt", "SHIRT-S", "25.00", 0)
	shirt.options = []string{"Size"}
	shirt.variants[0].values = []string{"Small"}
	shirt.vary(s.shopify, "SHIRT-L", "25.00", 0, "Large")
	shopify := s.connect("shopify")
	s.run()

	products, err := model.Query[models.SyncProduct]().Get(s.ctx)
	must(t, err)
	s.want("number of products", len(products), 1)
	s.want("title", products[0].Fields.V[connector.Title], "Shirt")

	s.rule(shopify, models.SyncOneWay, connector.Title, connector.Price)
	s.rule(lightspeed, models.SyncOneWay, connector.Stock)
	s.start(shopify, lightspeed)
	s.run()
	s.healthy()

	s.want("price of the small one", small.price, "25.00")
	s.want("stock of the large one", shirt.variants[1].stock["loc-main"], int64(6))
	// ...and its titles stay, because none of them is the whole product.
	s.want("title of the small one", small.title, "Shirt small")
	s.want("title of the large one", large.title, "Shirt large")
}

func TestSyncReadsMatricesFromLightspeed(t *testing.T) {
	s := newSync(t)
	s.lightspeed.matrices = map[string]string{"3": "Shirt"}
	for i, size := range []string{"Small", "Large"} {
		item := s.lightspeed.add("Shirt "+size, "SHIRT-"+strconv.Itoa(i), "20.00", 4)
		item.matrix, item.size, item.vendor = "3", size, "Loom"
	}
	slate, lightspeed := s.connect("slate"), s.connect("lightspeed")
	s.run()
	must(t, syncing.SetAdding(s.ctx, s.reload(slate), syncing.Adding{Mode: syncing.AddsAll}))
	s.rule(lightspeed, models.SyncOneWay, connector.Title, connector.Stock)
	s.place(slate)
	s.start(slate)
	s.run()
	s.healthy()

	v := slateVariant(t, s.ctx, "SHIRT-1")
	s.want("title", v.Product.Title, "Shirt")
	s.want("vendor", v.Product.Vendor, "Loom")
	s.want("status", v.Product.Status, models.ProductDraft)
	s.want("variant", v.Title, "Large")
	s.want("price", v.Price, int64(2000))

	onHand, _ := level(t, s.ctx, v.ID)
	s.want("stock", onHand, int64(4))
}

func TestSyncAddsProductsEverywhere(t *testing.T) {
	s := newSync(t)
	price := int64(3000)
	product, err := catalog.Save(s.ctx, catalog.Product{
		Title: "Shirt", Status: models.ProductActive, Options: []string{"Size"}, Tags: []string{"summer"},
		Media: []catalog.Medium{{URL: "https://img.example.com/shirt.jpg", Alt: "A shirt"}},
		Variants: []catalog.Variant{
			{SKU: "S", Price: 2500, CompareAtPrice: &price, OptionValues: []string{"Small"}, TrackInventory: true},
			{SKU: "L", Price: 2700, OptionValues: []string{"Large"}, TrackInventory: true},
		},
	})
	must(t, err)
	sell(t, s.ctx, "Mug", 1200, 5)

	slate, shopify, woo, lightspeed := s.connect("slate"), s.connect("shopify"), s.connect("woocommerce"), s.connect("lightspeed")
	s.run()
	s.rule(slate, models.SyncOneWay, connector.Title, connector.Price, connector.CompareAtPrice, connector.Images)

	for _, c := range []models.SyncConnection{shopify, woo, lightspeed} {
		must(t, syncing.SetAdding(s.ctx, s.reload(c), syncing.Adding{Mode: syncing.AddsAll}))
	}
	s.start(shopify, woo, lightspeed)
	s.run()
	s.run()
	s.healthy()

	s.want("products in Shopify", len(s.shopify.products), 2)
	s.want("price in Shopify", s.shopify.sku("S").price, "25.00")
	s.want("price before in Shopify", s.shopify.sku("S").before, "30.00")
	s.want("size in Shopify", s.shopify.sku("L").values[0], "Large")
	s.want("products in WooCommerce", len(s.woo.products), 2)
	s.want("sale price in WooCommerce", s.woo.sku("S")["sale_price"], "25.00")
	s.want("regular price in WooCommerce", s.woo.sku("S")["regular_price"], "30.00")
	s.want("tag in WooCommerce", s.woo.terms[0]["name"], "summer")
	// Lightspeed can only take the one without variants...
	s.want("items in Lightspeed", len(s.lightspeed.items), 1)
	s.want("item in Lightspeed", s.lightspeed.items[0].title, "Mug")

	refused, err := model.Query[models.SyncRecord]().WhereEq("sync_connection_id", lightspeed.ID).WhereNe("error", "").First(s.ctx)
	must(t, err)
	if !strings.Contains(refused.Error, "matrix") {
		t.Errorf("the reason is %q", refused.Error)
	}

	// A system that copies images to its own address isn't sent them again...
	writes := len(s.shopify.writes)
	s.run()
	s.want("writes to Shopify", len(s.shopify.writes), writes)

	// A variant that is added later follows...
	products := []models.Product{product}
	must(t, catalog.Load(s.ctx, products, "collections"))
	input := catalog.Describe(products[0])
	input.Variants = append(input.Variants, catalog.Variant{SKU: "XL", Price: 2900, OptionValues: []string{"Huge"}, TrackInventory: true})
	_, err = catalog.Save(s.ctx, input)
	must(t, err)
	s.run()
	s.run()
	s.healthy()

	if v := s.shopify.sku("XL"); v == nil || v.price != "29.00" {
		t.Errorf("the new variant in Shopify is %+v", v)
	}
	if v := s.woo.sku("XL"); v == nil || v["regular_price"] != "29.00" {
		t.Errorf("the new variant in WooCommerce is %+v", v)
	}
}

func TestSyncHoldsBackManyChanges(t *testing.T) {
	s := newSync(t)
	for i := range 30 {
		sku := "SKU-" + strconv.Itoa(i)
		s.shopify.add(sku, sku, "10.00", 5)
		s.lightspeed.add(sku, sku, "10.00", 5)
	}
	shopify, lightspeed := s.connect("shopify"), s.connect("lightspeed")
	s.run()
	s.rule(shopify, models.SyncOneWay, connector.Price)
	s.rule(shopify, models.SyncTwoWays, connector.Stock)
	s.start(shopify, lightspeed)
	s.run()

	for _, p := range s.shopify.products {
		p.variants[0].price = "0.01"
	}
	s.shopify.products[0].variants[0].stock["loc-main"] = 4
	s.run()
	s.healthy()

	s.want("price in Lightspeed", s.lightspeed.items[0].price, "10.00")
	s.want("held", s.reload(lightspeed).Held, true)
	// Stock goes on, because holding it back could oversell...
	s.want("stock in Lightspeed", s.lightspeed.items[0].onHand, int64(4))

	must(t, syncing.Approve(s.ctx, s.reload(lightspeed)))
	s.run()
	s.want("price in Lightspeed", s.lightspeed.items[29].price, "0.01")
	s.want("held", s.reload(lightspeed).Held, false)
}

func TestSyncLeavesDeletedProductsAlone(t *testing.T) {
	s := newSync(t)
	s.shopify.add("Mug", "MUG", "12.00", 5)
	s.shopify.add("Bowl", "BOWL", "9.00", 5)
	item := s.lightspeed.add("Mug", "MUG", "10.00", 5)
	shopify, lightspeed := s.connect("shopify"), s.connect("lightspeed")
	s.run()
	s.rule(shopify, models.SyncOneWay, connector.Price, connector.Stock)
	s.start(shopify, lightspeed)
	s.run()

	s.shopify.products = s.shopify.products[1:]
	s.client.Travel(7 * time.Hour)
	s.run()
	s.healthy()

	missing, err := model.Query[models.SyncRecord]().WhereEq("missing", true).Count(s.ctx)
	must(t, err)
	s.want("missing records", missing, 2)
	s.want("stock in Lightspeed", item.onHand, int64(5))
	s.want("items in Lightspeed", len(s.lightspeed.items), 1)

	// An account that is suddenly empty is a mistake...
	s.shopify.products = nil
	s.client.Travel(7 * time.Hour)
	s.run()
	if c := s.reload(shopify); !strings.Contains(c.LastError, "no products anymore") {
		t.Errorf("the error is %q", c.LastError)
	}
}

func TestSyncGoesOnAfterAProductIsRefused(t *testing.T) {
	s := newSync(t)
	for _, sku := range []string{"A", "B"} {
		s.shopify.add(sku, sku, "10.00", 1)
		s.lightspeed.add(sku, sku, "12.00", 1)
	}
	shopify, lightspeed := s.connect("shopify"), s.connect("lightspeed")
	s.run()
	s.rule(shopify, models.SyncOneWay, connector.Price)
	s.lightspeed.before = func(method, path string) httpclienttest.Answer {
		if method == "PUT" && strings.HasSuffix(path, "/Item/1.json") {
			return httpclienttest.JSON(obj{"message": "The price is locked."}).WithStatus(422)
		}

		return nil
	}
	s.start(shopify, lightspeed)
	s.run()
	s.healthy()

	s.want("price of A", s.lightspeed.items[0].price, "12.00")
	s.want("price of B", s.lightspeed.items[1].price, "10.00")

	refused, err := model.Query[models.SyncRecord]().WhereNe("error", "").WhereNotNull("sync_variant_id").First(s.ctx)
	must(t, err)
	s.want("reason", refused.Error, "The price is locked.")

	s.lightspeed.before = nil
	must(t, syncing.Retry(s.ctx, refused.SyncProductID))
	s.run()
	s.want("price of A", s.lightspeed.items[0].price, "10.00")

	left, err := model.Query[models.SyncRecord]().WhereNe("error", "").Count(s.ctx)
	must(t, err)
	s.want("records with an error", left, 0)
}

func TestSyncSaysWhenAConnectionStopsWorking(t *testing.T) {
	s := newSync(t)
	s.lightspeed.add("Mug", "MUG", "12.00", 5)
	lightspeed := s.connect("lightspeed")
	s.run()

	// Each refresh token works once, so the new one has to be kept...
	s.client.Travel(2 * time.Hour)
	s.run()
	s.client.Travel(2 * time.Hour)
	s.run()
	s.healthy()
	s.want("grants", s.lightspeed.grants, 3)

	s.lightspeed.refreshToken = "revoked"
	s.client.Travel(2 * time.Hour)
	s.run()

	c := s.reload(lightspeed)
	s.want("error", c.LastError, "The sign-in has expired. Connect the account again.")
	s.want("failures", c.Failures > 0, true)

	job, err := model.Query[models.SyncJob]().OrderByDesc("id").First(s.ctx)
	must(t, err)
	s.want("job", job.Status, models.SyncFailed)
}

func TestSyncDoesNotGuessBetweenProductsWithTheSameSKU(t *testing.T) {
	s := newSync(t)
	s.shopify.add("Mug", "MUG", "12.00", 5)
	s.shopify.add("Mug (old)", "MUG", "11.00", 0)
	s.connect("shopify")
	s.run()
	s.lightspeed.add("Coffee mug", "MUG", "12.00", 5)
	s.connect("lightspeed")
	s.run()
	s.healthy()

	products, err := model.Query[models.SyncProduct]().OrderBy("id").With("variants", "records").Get(s.ctx)
	must(t, err)
	s.want("number of products", len(products), 3)

	item, err := model.Query[models.SyncRecord]().WhereEq("external_id", "1").First(s.ctx)
	must(t, err)
	if !strings.Contains(item.Note, "SKU MUG") {
		t.Errorf("the note is %q", item.Note)
	}

	// A person can say which one it is...
	id, err := syncing.Match(s.ctx, products[0].Variants[0].ID, *item.SyncVariantID)
	must(t, err)
	s.run()
	s.want("matched product", id, products[0].ID)

	left, err := model.Query[models.SyncProduct]().Count(s.ctx)
	must(t, err)
	s.want("number of products", left, 2)

	levels, err := db.Table("sync_levels").Count(s.ctx)
	must(t, err)
	s.want("counts", levels, 3)
}

func TestSyncForgetsARemovedConnection(t *testing.T) {
	s := newSync(t)
	s.shopify.add("Mug", "MUG", "12.00", 5)
	s.shopify.add("Bowl", "BOWL", "9.00", 5)
	s.lightspeed.add("Mug", "MUG", "10.00", 5)
	shopify, lightspeed := s.connect("shopify"), s.connect("lightspeed")
	s.run()
	s.rule(shopify, models.SyncOneWay, connector.Price, connector.Stock)
	s.start(shopify, lightspeed)
	s.run()

	must(t, syncing.Remove(s.ctx, s.reload(shopify)))
	s.lightspeed.items[0].price = "8.00"
	s.run()
	s.healthy()

	products, err := model.Query[models.SyncProduct]().Count(s.ctx)
	must(t, err)
	s.want("number of products", products, 1)
	s.want("price in Lightspeed", s.lightspeed.items[0].price, "8.00")
}

func TestSyncReadsNamesAsWordPressMeansThem(t *testing.T) {
	s := newSync(t)
	mill := s.shopify.add("Salt & pepper", "MILL", "10.00", 5)
	mill.vendor, mill.tags = "Oak & Ash", []string{"Food & drink"}

	same := s.woo.add("Salt &amp; pepper", "MILL", "10.00", 5)
	brand, tag := obj{"id": 91, "name": "Oak &amp; Ash"}, obj{"id": 92, "name": "Food &amp; drink"}
	same["brands"], same["tags"] = []any{brand}, []any{tag}

	bowl := s.shopify.add("Bowl", "BOWL", "10.00", 5)
	bowl.vendor = "Oak & Ash"
	s.woo.add("Bowl", "BOWL", "10.00", 5)
	s.woo.terms = append(s.woo.terms, brand, tag)

	shopify, woo := s.connect("shopify"), s.connect("woocommerce")
	s.run()
	s.rule(shopify, models.SyncOneWay, connector.Title, connector.Vendor, connector.Tags)
	s.start(woo)
	s.run()
	s.healthy()

	// Only the bowl differs, and its brand exists already...
	s.want("writes", strings.Join(s.woo.writes, ", "), fmt.Sprintf("PUT /products/%v", s.woo.sku("BOWL")["id"]))
}
