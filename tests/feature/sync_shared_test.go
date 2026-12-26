package feature_test

import (
	"strconv"
	"testing"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

func (s *syncTest) shared() []syncing.SharedCode {
	s.t.Helper()

	found, err := syncing.SharedCodes(s.ctx, pagination.Page{Number: 1, Size: 50})
	must(s.t, err)

	return found.Items()
}

// together returns the synced product that a title belongs to in every system
// that has it, or 0 when they are apart.
func (s *syncTest) together(connections ...models.SyncConnection) func(title string) int64 {
	return func(title string) int64 {
		s.t.Helper()

		var id int64
		for _, c := range connections {
			r, err := model.Query[models.SyncRecord]().WhereEq("sync_connection_id", c.ID).WhereNull("sync_variant_id").
				WhereRaw("seen->>'title' = ?", title).First(s.ctx)
			must(s.t, err)

			if id != 0 && r.SyncProductID != id {
				return 0
			}
			id = r.SyncProductID
		}

		return id
	}
}

func (s *syncTest) sell(title, barcode, price string, stock int64) {
	s.lightspeed.add(title, "L-"+title+price, price, stock).upc = barcode
}

func (s *syncTest) offer(title, barcode, price string, stock int64) *shopifyVariant {
	v := s.shopify.add(title, "", price, stock).variants[0]
	v.barcode = barcode

	return v
}

// readEverything lets enough time pass for a full read.
func (s *syncTest) readEverything() {
	s.t.Helper()
	s.client.Travel(7 * time.Hour)
	s.run()
	s.run()
	s.healthy()
}

func TestSyncTellsProductsWithOneBarcodeApart(t *testing.T) {
	s := newSync(t)
	s.sell("God of War PS4", "711719506133", "12.99", 5)
	s.sell("God of War PS4 (NEW)", "711719506133", "24.99", 1)
	s.sell("Limitless Blu-Ray", "024543759430", "11.99", 1)
	s.sell("Limitless Blu-Ray", "024543759430", "5.99", 1)
	s.sell("Daredevil #15", "759606079988", "3.99", 0)
	s.sell("Daredevil #18", "759606079988", "3.99", 0)
	s.usual()
	lightspeed := s.connect("lightspeed")
	s.run()
	s.healthy()

	// That a barcode is shared within one system is nobody's problem...
	noted, err := model.Query[models.SyncRecord]().WhereNe("note", "").Count(s.ctx)
	must(t, err)
	s.want("notes with one system", noted, 0)

	s.offer("God of War PS4 (New)", "711719506133", "24.99", 1)
	s.offer("God of War PS4", "711719506133", "12.99", 5)
	s.offer("Limitless Blu-Ray", "24543759430", "5.99", 1)
	s.offer("Daredevil 18 by Marvel", "759606079988", "3.99", 0)
	shopify := s.connect("shopify")
	s.run()
	s.healthy()

	together := s.together(lightspeed, shopify)
	s.want("the used game is matched", together("God of War PS4") != 0, true)

	products, err := model.Query[models.SyncProduct]().Count(s.ctx)
	must(t, err)
	s.want("number of products", products, 7)

	codes := s.shared()
	s.want("codes to look at", len(codes), 1)
	s.want("products to look at", len(codes[0].Items), 1)
	item := codes[0].Items[0]
	s.want("the one to look at", item.Title, "Daredevil 18 by Marvel")
	s.want("ones to choose from", len(item.Candidates), 2)

	manager := signIn(s.client, models.RoleManager)
	manager.Get("/admin/sync/matches/shared").AssertInertia("Admin/Sync/Shared").AssertProp("codes.total", 1)
	manager.Get("/admin/sync").AssertProp("unclear", 1).AssertProp("attention", []any{})

	at := 0
	if item.Candidates[1].Title == "Daredevil #18" {
		at = 1
	}
	manager.PostJSON("/admin/sync/matches/shared", obj{
		"same": []obj{{"variant_id": item.Candidates[at].VariantID, "other_id": item.VariantID}}, "different": []obj{},
	}).AssertRedirect("/admin/sync/matches/shared")
	s.want("codes left", len(s.shared()), 0)

	s.readEverything()
	s.want("codes left after reading again", len(s.shared()), 0)
}

func TestSyncRemembersThatNoneOfThemIsTheSame(t *testing.T) {
	s := newSync(t)
	s.sell("Monopoly Office", "613297955580", "39.99", 1)
	s.sell("Optic Donruss Pack", "613297955580", "69.99", 0)
	s.connect("lightspeed")
	s.run()
	s.offer("Sticker Album", "613297955580", "4.99", 1)
	s.connect("shopify")
	s.run()

	item := s.shared()[0].Items[0]
	s.want("a guess for something else", item.Likely, int64(0))

	different := []syncing.Pair{}
	for _, c := range item.Candidates {
		different = append(different, syncing.Pair{VariantID: c.VariantID, OtherID: item.VariantID})
	}
	_, err := syncing.Choose(s.ctx, nil, different)
	must(t, err)
	s.want("codes left", len(s.shared()), 0)

	s.readEverything()
	s.want("codes left after reading again", len(s.shared()), 0)
}

func TestSyncTriesAgainWhenTheSKUChanges(t *testing.T) {
	s := newSync(t)
	mug := s.lightspeed.add("Mug from the till", "210000000001", "12.00", 5)
	hat := s.lightspeed.add("Hat", "HAT", "9.00", 5)
	s.usual()
	lightspeed := s.connect("lightspeed")
	s.run()
	s.shopify.add("Blue mug", "", "12.00", 5).variants[0].sku = "MUG-1"
	s.shopify.add("Hat", "HAT", "9.00", 5)
	shopify := s.connect("shopify")
	s.run()
	s.healthy()

	before := s.together(lightspeed, shopify)("Hat")
	s.want("the hat is matched", before != 0, true)

	s.shopify.add("Green mug", "MUG-2", "12.00", 5)
	mug.sku, hat.sku = "MUG-2", "HAT-2"
	s.lightspeed.changed[mug.id], s.lightspeed.changed[hat.id] = true, true
	s.readEverything()

	s.want("the hat stays matched", s.together(lightspeed, shopify)("Hat"), before)

	green, err := model.Query[models.SyncVariant]().WhereRaw("fields->>'sku' = 'MUG-2'").Count(s.ctx)
	must(t, err)
	s.want("products with the new SKU", green, 1)
}

func TestSyncMatchesProductsThatSlateHasTwice(t *testing.T) {
	s := newSync(t)
	s.lightspeed.add("Mug from the till", "L1", "12.00", 5)
	s.shopify.add("Blue mug", "S1", "12.00", 5)
	s.usual()
	s.connect("lightspeed")
	s.connect("shopify")
	s.run()
	s.healthy()

	one, other := slateVariant(t, s.ctx, "L1"), slateVariant(t, s.ctx, "S1")
	synced := func(sku string) int64 {
		v, err := model.Query[models.SyncVariant]().WhereRaw("fields->>'sku' = ?", sku).First(s.ctx)
		must(t, err)

		return v.ID
	}

	_, err := syncing.Match(s.ctx, synced("L1"), synced("S1"))
	s.want("matched while Slate has both", err != nil, true)

	must(t, models.Delete[models.Product](s.ctx, other.ProductID))
	s.readEverything()
	_, err = syncing.Match(s.ctx, synced("L1"), synced("S1"))
	must(t, err)
	s.readEverything()

	s.want("the copy that stays", slateVariant(t, s.ctx, "L1").ID, one.ID)
	s.want("products in Shopify", len(s.shopify.products), 1)
}

func TestSyncUndoesAMatch(t *testing.T) {
	s := newSync(t)
	s.sell("Dark Saviors", "083717837671", "3.99", 4)
	s.usual()
	lightspeed := s.connect("lightspeed")
	s.run()
	v := s.offer("Crimson Sea 2 PS2", "83717837671", "9.99", 2)
	shopify := s.connect("shopify")
	s.run()
	s.healthy()

	record, err := model.Query[models.SyncRecord]().WhereEq("sync_connection_id", shopify.ID).WhereNull("sync_variant_id").First(s.ctx)
	must(t, err)

	manager := signIn(s.client, models.RoleManager)
	manager.PostJSON("/admin/sync/matches/separate", obj{
		"product_id": record.SyncProductID, "connection_id": s.slateID(), "external_id": "1",
	}).AssertInvalid("connection_id")
	response := manager.PostJSON("/admin/sync/matches/separate", obj{
		"product_id": record.SyncProductID, "connection_id": shopify.ID, "external_id": *record.ExternalID,
	})
	response.AssertRedirect("/admin/sync/products/" + strconv.FormatInt(s.newest(), 10))

	s.readEverything()

	apart, err := model.Find[models.SyncRecord](s.ctx, record.ID)
	must(t, err)
	s.want("still together", apart.SyncProductID == record.SyncProductID, false)

	s.start(lightspeed, shopify)
	s.run()
	s.healthy()
	s.want("title in Shopify", s.shopify.products[0].title, "Crimson Sea 2 PS2")
	s.want("price in Shopify", v.price, "9.99")
	s.want("stock in Shopify", v.stock["loc-main"], int64(2))
	s.want("stock in Lightspeed", s.lightspeed.items[0].onHand, int64(4))

	// On its own again, there is nothing left to undo...
	_, err = syncing.Separate(s.ctx, apart.SyncProductID, shopify.ID, *apart.ExternalID)
	s.want("undone twice", err != nil, true)
}

// newest returns the synced product that was added last.
func (s *syncTest) newest() int64 {
	s.t.Helper()

	p, err := model.Query[models.SyncProduct]().OrderByDesc("id").First(s.ctx)
	must(s.t, err)

	return p.ID
}

func (s *syncTest) slateID() int64 {
	s.t.Helper()

	c, err := model.Query[models.SyncConnection]().WhereEq("connector", syncing.SlateConnector).First(s.ctx)
	must(s.t, err)

	return c.ID
}
