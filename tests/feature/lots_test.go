package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/tradeins"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const lotsPath = "/admin/singles/lots"

func createLot(t *testing.T, client *laraveltest.Client, fields obj) models.Lot {
	t.Helper()
	body := obj{"name": "Monthly bulk", "buyer": "", "note": "", "cost": 0, "percent": 100, "price": nil}
	for name, value := range fields {
		body[name] = value
	}
	client.PostJSON(lotsPath, body).AssertValid().AssertRedirectContains(lotsPath + "/")

	return lastLot(t, client)
}

func lastLot(t *testing.T, client *laraveltest.Client) models.Lot {
	t.Helper()
	lot, err := model.Query[models.Lot]().OrderByDesc("id").First(client.Context())
	must(t, err)

	return lot
}

func lotPath(lot models.Lot) string { return lotsPath + "/" + text(lot.ID) }

func lotCard(t *testing.T, client *laraveltest.Client, lot models.Lot) models.LotCard {
	t.Helper()

	card, err := model.Query[models.LotCard]().WhereEq("lot_id", lot.ID).First(client.Context())
	must(t, err)

	return card
}

func assertLevel(t *testing.T, client *laraveltest.Client, variantID, wantOnHand, wantCommitted int64) {
	t.Helper()
	if onHand, committed := level(t, client.Context(), variantID); onHand != wantOnHand || committed != wantCommitted {
		t.Fatalf("on hand %d and committed %d, want %d and %d", onHand, committed, wantOnHand, wantCommitted)
	}
}

func TestCardsInALotAreHeldUntilItIsSold(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "singles", nil)
	client = signIn(client, models.RoleManager)
	variant := addSingles(t, client.Context(), "a", bolt(), nearMint(10, 200)).VariantIDs[0]
	lot := createLot(t, client, obj{"percent": 50})

	client.PostJSON(lotPath(lot)+"/cards", obj{"variant_id": variant, "quantity": 4}).AssertValid()
	assertLevel(t, client, variant, 10, 4)

	card := lotCard(t, client, lot)
	client.PutJSON(lotPath(lot)+"/cards/"+text(card.ID), obj{"quantity": 11}).AssertInvalid("quantity")
	client.PutJSON(lotPath(lot)+"/cards/"+text(card.ID), obj{"quantity": 3}).AssertValid()
	assertLevel(t, client, variant, 10, 3)

	client.Get(lotPath(lot)).AssertInertia("Admin/Singles/Lot").
		AssertProp("totals.cards", 3).AssertProp("totals.value", 600).AssertProp("totals.price", 300)

	client.PostJSON(lotPath(lot)+"/sale", obj{"buyer": "Bulk Co", "price": 350}).AssertValid()
	assertLevel(t, client, variant, 7, 0)
	client.PostJSON(lotPath(lot)+"/sale", obj{"buyer": "Bulk Co", "price": 350}).AssertInvalid("lot")
	client.PutJSON(lotPath(lot)+"/cards/"+text(card.ID), obj{"quantity": 1}).AssertInvalid("lot")

	// The value of a sold lot stays what it was...
	_, err := db.Exec(client.Context(), "update variants set price = 900 where id = ?", variant)
	must(t, err)
	client.Get(lotPath(lot)).AssertProp("totals.value", 600).AssertProp("totals.price", 350)

	client.DeleteJSON(lotPath(lot) + "/sale").AssertValid()
	assertLevel(t, client, variant, 10, 3)
	client.DeleteJSON(lotPath(lot)).AssertRedirectContains(lotsPath)
	assertLevel(t, client, variant, 10, 0)
}

func TestAnEmptyLotCannotBeSold(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "singles", nil)
	client = signIn(client, models.RoleManager)
	lot := createLot(t, client, nil)

	client.PostJSON(lotPath(lot)+"/sale", obj{"buyer": "", "price": 100}).AssertInvalid("lot")
}

func TestALotTakesAllCardsThatMatch(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "singles", nil)
	client = signIn(client, models.RoleManager)
	played := singles.Copies{Condition: "lp", Finish: "Normal", Quantity: 3, Price: new(int64(150))}
	foil := singles.Copies{Condition: "nm", Finish: "Foil", Quantity: 9, Price: new(int64(4000))}
	added := addSingles(t, client.Context(), "a", bolt(), nearMint(10, 200), played, foil).VariantIDs
	lot := createLot(t, client, nil)
	rule := obj{"search": "bolt", "keep": 2, "most": 5, "maximum_price": 1000}

	client.PostJSON(lotPath(lot)+"/cards", rule).AssertValid()
	assertLevel(t, client, added[0], 10, 5)
	assertLevel(t, client, added[1], 3, 1)
	assertLevel(t, client, added[2], 9, 0)

	// The same again finds nothing more...
	client.PostJSON(lotPath(lot)+"/cards", rule).AssertInvalid("search")
	client.PostJSON(lotPath(lot)+"/cards", obj{"search": "counterspell"}).AssertInvalid("search")
	client.PostJSON(lotPath(lot)+"/cards", obj{"keep": -1}).AssertInvalid("keep")
}

func TestACollectionKeepsSomeCardsForTheStore(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "singles", nil)
	client = signIn(client, models.RoleManager)
	lot := createLot(t, client, obj{"name": "Estate", "cost": 1000})
	cards := obj{
		"location_id": mainLocation(t, client.Context()), "key": "k1", "lot_id": lot.ID,
		"card":   obj{"game": "Magic", "set_name": "Alpha", "number": "1", "name": "Forest"},
		"copies": []obj{{"condition": "nm", "finish": "Normal", "quantity": 8, "price": 500}},
	}

	// A browser may send the same twice...
	client.PostJSON("/admin/singles", cards).AssertValid()
	client.PostJSON("/admin/singles", cards).AssertValid()

	card := lotCard(t, client, lot)
	if card.Quantity != 8 || card.Bought != 8 {
		t.Fatalf("lot card = %+v", card)
	}
	assertLevel(t, client, card.VariantID, 8, 8)

	client.PutJSON(lotPath(lot)+"/cards/"+text(card.ID), obj{"quantity": 6}).AssertValid()
	assertLevel(t, client, card.VariantID, 8, 6)
	// 6 cards for 3000, and 2 worth 1000 in the store, for 1000...
	client.Get(lotPath(lot)).AssertProp("totals.removed_cards", 2).AssertProp("totals.price", 3000).AssertProp("totals.margin", 3000)

	client.PutJSON(lotPath(lot)+"/cards/"+text(card.ID), obj{"quantity": 0}).AssertValid()
	client.Get(lotPath(lot)).AssertProp("totals.removed_cards", 8)

	client.PutJSON(lotPath(lot)+"/cards/"+text(card.ID), obj{"quantity": 8}).AssertValid()
	client.PostJSON(lotPath(lot)+"/sale", obj{"buyer": "", "price": 1}).AssertValid()
	cards["key"] = "k2"
	client.PostJSON("/admin/singles", cards).AssertInvalid("lot")
	assertLevel(t, client, card.VariantID, 0, 0)
}

func TestALotIsCopiedAsFarAsThereIsStock(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "singles", nil)
	client = signIn(client, models.RoleManager)
	variant := addSingles(t, client.Context(), "a", bolt(), nearMint(10, 200)).VariantIDs[0]
	first := createLot(t, client, obj{"buyer": "Bulk Co", "percent": 80})
	client.PostJSON(lotPath(first)+"/cards", obj{"variant_id": variant, "quantity": 6}).AssertValid()

	client.PostJSON(lotPath(first)+"/copies", obj{"name": "January"}).AssertValid()

	second := lastLot(t, client)
	if card := lotCard(t, client, second); second.Name != "January" || second.Buyer != "Bulk Co" || second.Percent != 80 || card.Quantity != 4 {
		t.Fatalf("copy = %+v with %d", second, card.Quantity)
	}
	assertLevel(t, client, variant, 10, 10)
}

func TestTheListForABuyerHasNoMarketPrices(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "singles", nil)
	client = signIn(client, models.RoleManager)
	variant := addSingles(t, client.Context(), "a", bolt(), nearMint(10, 250)).VariantIDs[0]
	_, err := db.Exec(client.Context(), "update card_variants set market_price = 7777 where variant_id = ?", variant)
	must(t, err)
	lot := createLot(t, client, nil)
	client.PostJSON(lotPath(lot)+"/cards", obj{"variant_id": variant, "quantity": 4}).AssertValid()

	client.Get(lotPath(lot)).AssertProp("totals.value", 4*7777)
	client.Get(lotPath(lot) + "/cards.csv").AssertOK().
		AssertSee("Lightning Bolt").AssertSee("2.50").AssertDontSee("77.77")
}

func TestShoppersCannotBuyCardsInALot(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "singles", nil)
	client = signIn(client, models.RoleManager)
	variant := addSingles(t, client.Context(), "a", bolt(), nearMint(2, 250)).VariantIDs[0]
	lot := createLot(t, client, nil)
	client.PostJSON(lotPath(lot)+"/cards", obj{"variant_id": variant, "quantity": 2}).AssertValid()

	available, err := inventory.Available(client.Context(), []int64{variant})
	must(t, err)
	if available[variant] != 0 {
		t.Fatalf("available = %v", available)
	}
}

func TestOnlyManagersSeeLots(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "singles", nil)
	client = signIn(client, models.RoleFulfillment)

	client.Get(lotsPath).AssertForbidden()
}

func TestCardsOfATradeInGoInALot(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "singles", nil)
	ctx := client.Context()
	enable(t, ctx, "trade_ins", nil)
	bolts := addSingles(t, ctx, "a", bolt(), nearMint(1, 200)).VariantIDs[0]
	game := sell(t, ctx, "Star Racer", 2000, 1)
	tradeIn, err := tradeins.Record(ctx, tradeins.Offer{
		Key: "k", CustomerID: person(t, ctx, "seller@example.com").ID, LocationID: mainLocation(t, ctx),
		Items: []tradeins.Item{
			{VariantID: &bolts, Title: "Lightning Bolt", Quantity: 5, Price: 200, Cash: 100, Credit: 130},
			{VariantID: &game.ID, Title: "Star Racer", Quantity: 1, Price: 2000, Cash: 800, Credit: 1000},
		},
	}, models.PayoutCash, time.Now())
	must(t, err)
	path := "/admin/trade-ins/" + text(tradeIn.ID)

	signIn(client, models.RoleFulfillment).PostJSON(path+"/lot", obj{"lot_id": 0}).AssertForbidden()
	client = signIn(client, models.RoleManager)
	lot := createLot(t, client, obj{"cost": 50})
	client.Get(path).AssertProp("has_cards", true).AssertProp("lots.0.id", lot.ID)

	client.PostJSON(path+"/lot", obj{"lot_id": lot.ID}).AssertValid()
	client.PostJSON(path+"/lot", obj{"lot_id": lot.ID}).AssertInvalid("lot_id")
	assertLevel(t, client, bolts, 6, 5)
	assertLevel(t, client, game.ID, 2, 0)
	if card := lotCard(t, client, lot); card.Bought != 5 {
		t.Fatalf("lot card = %+v", card)
	}
	client.AssertDatabaseHas("lots", db.Values{"id": lot.ID, "cost": 550})
	client.Get(path).AssertProp("has_cards", false).AssertProp("trade_in.lot.id", lot.ID)

	// Without the lot, the cards can go in another one. One was sold...
	client.DeleteJSON(lotPath(lot)).AssertValid()
	_, err = db.Exec(ctx, "update inventory_levels set on_hand = 4 where variant_id = ?", bolts)
	must(t, err)
	client.PostJSON(path+"/lot", obj{"lot_id": 0}).AssertValid()
	client.AssertDatabaseHas("lots", db.Values{"name": "Trade-in " + tradeIn.Number, "cost": 400})
}

func TestALotIsSoldWithAnOrder(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "singles", nil)
	ctx := client.Context()
	company(t, ctx, models.Company{Name: "Bulk Co", PaymentDays: 30}, "bulk@example.com")
	buyer := customerByEmail(t, ctx, "bulk@example.com")
	played := singles.Copies{Condition: "lp", Finish: "Normal", Quantity: 3, Price: new(int64(100))}
	added := addSingles(t, ctx, "a", bolt(), nearMint(10, 200), played).VariantIDs
	client = signIn(client, models.RoleManager).WithoutRedirects()
	lot := createLot(t, client, nil)
	order := obj{"customer_id": buyer.ID, "price": 1000, "shipping_total": 700, "po_number": "PO-9", "address": home()}
	client.PostJSON(lotPath(lot)+"/order", order).AssertInvalid("lines")
	client.PostJSON(lotPath(lot)+"/cards", obj{"search": "bolt", "most": 7}).AssertValid()

	client.Get("/admin/orders/create?customer="+text(buyer.ID)+"&lot="+text(lot.ID)).AssertProp("lot.id", lot.ID).AssertProp("lot_totals.price", 1700)
	client.PostJSON(lotPath(lot)+"/order-quotes", order).AssertOK().
		AssertJSONPath("subtotal", 1000).AssertJSONPath("total", 1700).AssertJSONCount("problems", 0)
	assertLevel(t, client, added[0], 10, 7)

	client.PostJSON(lotPath(lot)+"/order", order).AssertFound()
	client.PostJSON(lotPath(lot)+"/order", order).AssertInvalid("lot")

	// 10.00 doesn't divide evenly over 17.00 of cards, but the lines add up to it...
	placed := onlyOrder(t, ctx)
	cards := map[int64]int64{}
	for _, item := range placed.Items {
		cards[*item.VariantID] += item.Quantity
	}
	if placed.Subtotal != 1000 || placed.Total != 1700 || !placed.Sendable() || cards[added[0]] != 7 || cards[added[1]] != 3 {
		t.Fatalf("the order is %+v", placed)
	}
	assertLevel(t, client, added[0], 10, 7)
	client.AssertDatabaseHas("lots", db.Values{"id": lot.ID, "status": models.LotSold, "price": 1000, "buyer": "Bulk Co", "order_id": placed.ID})

	client.DeleteJSON(lotPath(lot) + "/sale").AssertInvalid("lot")
	client.PostJSON(orderPath(placed)+"/cancel", obj{}).AssertFound()
	assertLevel(t, client, added[0], 10, 0)

	// Someone bought most of them before the cards went back in the lot...
	_, err := db.Exec(ctx, "update inventory_levels set on_hand = 4 where variant_id = ?", added[0])
	must(t, err)
	client.DeleteJSON(lotPath(lot) + "/sale").AssertValid()
	assertLevel(t, client, added[0], 4, 4)
	assertLevel(t, client, added[1], 3, 3)
	client.AssertDatabaseHas("lots", db.Values{"id": lot.ID, "status": models.LotOpen, "order_id": nil})
}

func TestARefusedOrderLeavesTheLotAsItWas(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "singles", nil)
	ctx := client.Context()
	company(t, ctx, models.Company{Name: "Bulk Co"}, "bulk@example.com")
	buyer := customerByEmail(t, ctx, "bulk@example.com")
	variant := addSingles(t, ctx, "a", bolt(), nearMint(5, 200)).VariantIDs[0]
	client = signIn(client, models.RoleManager).WithoutRedirects()
	lot := createLot(t, client, nil)
	client.PostJSON(lotPath(lot)+"/cards", obj{"variant_id": variant, "quantity": 5}).AssertValid()
	order := obj{"customer_id": buyer.ID, "price": 1000, "address": home()}

	_, err := db.Exec(ctx, "update locations set sells_online = false")
	must(t, err)
	client.PostJSON(lotPath(lot)+"/order", order).AssertInvalid("lines")
	_, err = db.Exec(ctx, "update locations set sells_online = true")
	must(t, err)
	_, err = db.Exec(ctx, "update inventory_levels set on_hand = 3 where variant_id = ?", variant)
	must(t, err)
	client.PostJSON(lotPath(lot)+"/order", order).AssertInvalid("lines")

	client.AssertDatabaseCount("orders", 0)
	assertLevel(t, client, variant, 3, 5)
	client.AssertDatabaseHas("lots", db.Values{"id": lot.ID, "status": models.LotOpen})
}
