package feature_test

import (
	"maps"
	"slices"
	"strconv"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

func (s *syncTest) synced(title string) int64 {
	s.t.Helper()

	p, err := model.Query[models.SyncProduct]().WhereRaw("fields->>'title' = ?", title).First(s.ctx)
	must(s.t, err)

	return p.ID
}

func (s *syncTest) choose(c models.SyncConnection, choice string, titles ...string) syncing.Offered {
	s.t.Helper()

	ids := make([]int64, len(titles))
	for i, title := range titles {
		ids[i] = s.synced(title)
	}

	result, err := syncing.Offer(s.ctx, syncing.Selection{}, ids, map[int64]string{c.ID: choice}, false)
	must(s.t, err)

	return result[c.ID]
}

func (s *syncTest) inShopify() []string {
	titles := []string{}
	for _, p := range s.shopify.products {
		titles = append(titles, p.title+" "+p.status)
	}
	slices.Sort(titles)

	return titles
}

func (s *syncTest) wantListed(want ...string) {
	s.t.Helper()

	if got := s.inShopify(); !slices.Equal(got, want) {
		s.t.Errorf("in Shopify are %q, want %q", got, want)
	}
}

// till connects a point of sale and an online store that have nothing in
// common yet.
func (s *syncTest) till() (lightspeed, shopify models.SyncConnection) {
	s.t.Helper()
	s.usual()
	lightspeed, shopify = s.connect("lightspeed"), s.connect("shopify")
	s.run()
	s.healthy()
	s.place(shopify)
	s.start(lightspeed, shopify)

	return lightspeed, shopify
}

func inStockWithPrice() []models.CollectionRule {
	return []models.CollectionRule{
		{Field: models.RuleStock, Operator: models.RuleMoreThan, Values: []string{"0"}},
		{Field: models.RulePrice, Operator: models.RuleMoreThan, Values: []string{"0"}},
	}
}

func TestSyncPutsNewItemsThatFitUpForSale(t *testing.T) {
	s := newSync(t)
	s.lightspeed.add("Old mug", "L1", "12.00", 5)
	s.shopify.add("Poster", "S1", "9.00", 2)
	_, shopify := s.till()

	adding := syncing.Adding{Mode: syncing.AddsNew, Rules: inStockWithPrice(), Live: true, Channels: []string{"pub-web"}}
	must(t, syncing.SetAdding(s.ctx, shopify, adding))
	s.run()
	s.wantListed("Poster ACTIVE")

	s.client.Travel(1e9)
	s.lightspeed.add("New game", "L2", "20.00", 3)
	empty := s.lightspeed.add("Sold out game", "L3", "20.00", 0)
	s.lightspeed.add("Free game", "L4", "0.00", 3)
	s.run()
	s.run()
	s.healthy()

	s.wantListed("New game ACTIVE", "Poster ACTIVE")
	s.want("stock in Shopify", s.shopify.sku("L2").stock["loc-main"], int64(3))
	s.want("in the channel", slices.Equal(s.shopify.published["pub-web"], []string{"New game"}), true)
	s.want("in the other channel", len(s.shopify.published["pub-shop"]), 0)

	// Stock that arrives later counts too, and selling out changes nothing...
	empty.onHand = 1
	s.lightspeed.items[1].onHand = 0
	s.readEverything()
	s.run()
	s.wantListed("New game ACTIVE", "Poster ACTIVE", "Sold out game ACTIVE")
	s.want("stock after selling out", s.shopify.sku("L2").stock["loc-main"], int64(0))

	// Once it's there, Slate has nothing more to say about it.
	writes := len(s.shopify.writes)
	s.readEverything()
	s.want("writes to Shopify", len(s.shopify.writes), writes)

	// Other settings keep the moment that new products count from.
	since := s.reload(shopify).AddsSince
	adding.Live = false
	must(t, syncing.SetAdding(s.ctx, s.reload(shopify), adding))
	s.want("since", s.reload(shopify).AddsSince.Equal(*since), true)
	s.client.Travel(1e9)
	s.lightspeed.add("Draft game", "L5", "20.00", 1)
	s.run()
	s.run()
	s.wantListed("Draft game DRAFT", "New game ACTIVE", "Poster ACTIVE", "Sold out game ACTIVE")
}

func TestSyncDoesNotAddWhatMayBeThereAlready(t *testing.T) {
	s := newSync(t)
	s.lightspeed.add("Zelda: Link's Awakening", "L1", "40.00", 1)
	s.shopify.add("Zelda Links Awakening", "", "40.00", 1)
	_, shopify := s.till()
	must(t, syncing.SetAdding(s.ctx, shopify, syncing.Adding{Mode: syncing.AddsNew, Live: true}))

	s.client.Travel(1e9)
	s.lightspeed.add("Mario Kart", "L2", "40.00", 1)
	s.shopify.add("Mario kart!", "", "40.00", 1)
	s.shopify.add("Metroid", "", "30.00", 1).variants[0].barcode = "045496590000"
	s.lightspeed.add("Metroid", "L3", "30.00", 1).upc = "045496599999"
	s.run()
	s.run()
	s.healthy()
	// Two with different barcodes are two products...
	s.wantListed("Mario kart! ACTIVE", "Metroid ACTIVE", "Metroid ACTIVE", "Zelda Links Awakening ACTIVE")

	result := s.choose(shopify, syncing.SellThere, "Zelda: Link's Awakening")
	s.want("left out", result, syncing.Offered{Alike: 1})
	s.run()
	s.want("products in Shopify", len(s.shopify.products), 4)

	page, err := syncing.Selling(s.ctx, syncing.Selection{Search: "Mario Kart"}, pagination.Page{Number: 1, Size: 50})
	must(t, err)
	s.want("standing", page.Items()[0].Standings[shopify.ID]+" "+page.Items()[1].Standings[shopify.ID], "there alike")

	manager := signIn(s.client, models.RoleManager)
	manager.PostJSON("/admin/sync/selling", obj{
		"product_ids": []int64{s.synced("Zelda: Link's Awakening")}, "choices": []obj{{"connection_id": shopify.ID, "choice": "on"}}, "anyway": true,
	}).AssertRedirect("/")
	s.run()
	s.want("products in Shopify after insisting", len(s.shopify.products), 5)
}

func TestSyncSellsWhatStaffChoose(t *testing.T) {
	s := newSync(t)
	for i, title := range []string{"Catan", "Risk", "Chess"} {
		s.lightspeed.add(title, "L"+strconv.Itoa(i), "30.00", 2)
	}
	s.lightspeed.add("No number", "", "30.00", 2)
	s.shopify.add("Poster", "S1", "9.00", 2)
	lightspeed, shopify := s.till()
	s.want("starts for sale", syncing.AddingTo(s.reload(shopify)).Live, true)
	must(t, syncing.SetAdding(s.ctx, shopify, syncing.Adding{Mode: syncing.AddsNothing, Live: true, Channels: []string{"pub-web"}}))

	manager := signIn(s.client, models.RoleManager)
	id := strconv.FormatInt(shopify.ID, 10)

	manager.Get("/admin/sync/selling?show=absent&connection=" + id).AssertInertia("Admin/Sync/Selling")
	manager.PostJSON("/admin/sync/selling", obj{"choices": []obj{{"connection_id": shopify.ID, "choice": "on"}}}).AssertInvalid("product_ids")
	manager.PostJSON("/admin/sync/selling", obj{"everything": true, "choices": []obj{{"connection_id": shopify.ID, "choice": "maybe"}}}).AssertInvalid("choices")
	manager.PostJSON("/admin/sync/selling", obj{"everything": true, "choices": []obj{{"connection_id": s.slateID(), "choice": "on"}}}).AssertInvalid("choices")
	manager.PostJSON("/admin/sync/selling", obj{
		"everything": true, "selection": obj{"search": "s", "in_stock": true}, "choices": []obj{{"connection_id": shopify.ID, "choice": "on"}, {"connection_id": lightspeed.ID, "choice": "on"}},
	}).AssertRedirect("/admin/sync/selling?show=absent&connection=" + id)
	s.run()
	s.run()
	s.healthy()

	// Risk, Chess, and Poster have an s in their name...
	s.wantListed("Chess ACTIVE", "Poster ACTIVE", "Risk ACTIVE")
	s.want("new items in Lightspeed", len(s.lightspeed.items), 5)
	slices.Sort(s.shopify.published["pub-web"])
	s.want("in the channel", slices.Equal(s.shopify.published["pub-web"], []string{"Chess", "Poster", "Risk"}), true)

	s.want("without a SKU", s.choose(shopify, syncing.SellThere, "No number"), syncing.Offered{Products: 1, NoSKU: 1})
}

func TestSyncTakesProductsOffline(t *testing.T) {
	s := newSync(t)
	s.lightspeed.add("Catan", "L1", "30.00", 2)
	catan := s.shopify.add("Catan", "L1", "30.00", 2)
	slate := s.usual()
	_, shopify := s.connect("lightspeed"), s.connect("shopify")
	s.run()
	s.place(shopify)
	s.start(shopify)
	s.run()
	s.healthy()
	s.want("status in Slate", slateVariant(t, s.ctx, "L1").Product.Status, models.ProductActive)

	s.choose(shopify, syncing.DontSellThere, "Catan")
	s.run()
	s.want("status in Shopify", catan.status, "DRAFT")
	s.want("status in Slate afterwards", slateVariant(t, s.ctx, "L1").Product.Status, models.ProductActive)

	// Nothing brings it back by itself, and its stock stays right.
	s.lightspeed.items[0].onHand = 1
	s.readEverything()
	s.rule(slate, models.SyncOneWay, connector.Status)
	s.start(shopify)
	s.run()
	s.want("status later", catan.status, "DRAFT")
	s.want("status in Slate later", slateVariant(t, s.ctx, "L1").Product.Status, models.ProductActive)
	s.want("stock", catan.variants[0].stock["loc-main"], int64(1))

	s.choose(shopify, syncing.SellThere, "Catan")
	s.run()
	s.want("status when it's back", catan.status, "ACTIVE")

	// What someone does in Shopify counts as well...
	s.choose(shopify, syncing.DontSellThere, "Catan")
	s.run()
	catan.status = "ACTIVE"
	s.readEverything()
	s.want("status after someone put it up again", catan.status, "ACTIVE")

	choice, err := model.Query[models.SyncChoice]().First(s.ctx)
	must(t, err)
	s.want("choice", choice.Offered, true)
}

func TestSyncTriesOutWithChosenProducts(t *testing.T) {
	s := newSync(t)
	for _, title := range []string{"Catan", "Risk"} {
		s.lightspeed.add(title, title, "30.00", 5)
		s.shopify.add(title, title, "25.00", 1)
	}
	s.lightspeed.add("Chess", "Chess", "10.00", 5)
	s.lightspeed.add("Go", "Go", "10.00", 5)
	s.usual()
	lightspeed, shopify := s.connect("lightspeed"), s.connect("shopify")
	s.run()
	s.place(shopify)
	s.rule(lightspeed, models.SyncOneWay, connector.Price, connector.Stock)
	s.run()
	must(t, syncing.SetAdding(s.ctx, s.reload(shopify), syncing.Adding{Mode: syncing.AddsAll, Live: true}))

	s.choose(shopify, syncing.SellThere, "Catan", "Chess")
	s.run()
	must(t, syncing.Send(s.ctx, s.reload(shopify), true, true))
	s.run()
	s.run()

	s.wantListed("Catan ACTIVE", "Chess ACTIVE", "Risk ACTIVE")
	s.want("price of the chosen one", s.shopify.sku("Catan").price, "30.00")
	s.want("stock of the chosen one", s.shopify.sku("Catan").stock["loc-main"], int64(5))
	s.want("price of the other one", s.shopify.sku("Risk").price, "25.00")
	s.want("stock of the other one", s.shopify.sku("Risk").stock["loc-main"], int64(1))
	// An earlier version of Slate only looks at this one, and sends nothing.
	s.want("sends", s.reload(shopify).Sends, false)

	must(t, syncing.Send(s.ctx, s.reload(shopify), true, false))
	s.run()
	s.run()
	s.want("price once everything is sent", s.shopify.sku("Risk").price, "30.00")
	s.want("products once everything is sent", len(s.shopify.products), 4)
}

func TestSyncSaysWhenAProductIsNotInItsChannels(t *testing.T) {
	s := newSync(t)
	s.lightspeed.add("Catan", "L1", "30.00", 2)
	s.shopify.add("Poster", "S1", "9.00", 2)
	_, shopify := s.till()
	s.shopify.hidesChannels = true
	must(t, syncing.SetAdding(s.ctx, shopify, syncing.Adding{Mode: syncing.AddsNothing, Live: true, Channels: []string{"pub-web"}}))
	s.choose(shopify, syncing.SellThere, "Catan")
	s.run()
	s.readEverything()

	s.want("products in Shopify", len(s.shopify.products), 2)
	refused, err := model.Query[models.SyncRecord]().WhereEq("sync_connection_id", shopify.ID).WhereNe("error", "").First(s.ctx)
	must(t, err)
	s.want("reason", refused.Error, "This product was added, but not to your sales channels. Add it to them in Shopify. The reason: Access denied.")
}

func TestSyncSettingsForNewProducts(t *testing.T) {
	s := newSync(t)
	s.lightspeed.add("Catan", "L1", "30.00", 2)
	s.lightspeed.add("Risk", "L2", "0.00", 2)
	s.shopify.add("Catan", "L1", "30.00", 2)
	s.usual()
	_, shopify := s.connect("lightspeed"), s.connect("shopify")
	owner := signIn(s.client, models.RoleOwner)
	path := "/admin/sync/connections/" + strconv.FormatInt(shopify.ID, 10)

	form := obj{"mode": "new", "rules": []obj{{"field": "price", "operator": "more_than", "values": []string{"0"}}}, "live": true}
	owner.PutJSON(path+"/additions", form).AssertInvalid("mode")
	s.run()

	channels := owner.Get(path + "/channels").JSON[struct {
		Channels []connector.Channel `json:"channels"`
	}]()
	s.want("channels", len(channels.Channels), 2)

	s.want("fits", owner.PostJSON(path+"/additions/counts", form).JSON[syncing.Fitting](), syncing.Fitting{Fits: 1})

	bad := maps.Clone(form)
	bad["rules"] = []obj{{"field": "weight", "operator": "more_than", "values": []string{"0"}}}
	owner.PutJSON(path+"/additions", bad).AssertInvalid("rules")
	owner.PutJSON(path+"/additions", form).AssertRedirect(path + "/channels")
	s.want("rules", len(s.reload(shopify).AddsRules.V), 1)

	signIn(s.client, models.RoleManager).PutJSON(path+"/additions", form).AssertForbidden()
}
