package feature_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/tradeins"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const tradeInPath = "/admin/trade-ins"

func person(t testing.TB, ctx context.Context, email string) models.Customer {
	t.Helper()

	found := models.Customer{FirstName: "Sam", LastName: "Reed", Email: &email, Phone: "(260) 555-0100"}
	must(t, model.Create(ctx, &found))

	return found
}

func balance(t testing.TB, ctx context.Context, customerID int64) int64 {
	t.Helper()

	found, err := model.Find[models.Customer](ctx, customerID)
	must(t, err)
	sum, err := model.Query[models.CreditEntry]().WhereEq("customer_id", customerID).Sum[int64](ctx, "amount")
	must(t, err)

	if sum != found.StoreCredit {
		t.Fatalf("the entries come to %d, but the balance is %d", sum, found.StoreCredit)
	}

	return found.StoreCredit
}

func TestTradingInForStoreCredit(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	game := sell(t, ctx, "Star Racer", 2000, 1)
	sam := person(t, ctx, "sam@example.com")
	staff := signIn(client, models.RoleFulfillment)

	staff.Get(tradeInPath).AssertNotFound()
	enable(t, ctx, "trade_ins", nil)
	staff.Get(tradeInPath).AssertOK().AssertInertia("Admin/TradeIns/Index").AssertProp("rates.credit_ppm", 500000).AssertProp("desks", []any{"trade_ins"})
	staff.Get(tradeInPath+"/create").AssertOK().AssertProp("trade_in", nil)

	offer := obj{"key": "click", "customer_id": sam.ID, "location_id": mainLocation(t, ctx), "items": []obj{
		{"variant_id": game.ID, "title": "Star Racer", "quantity": 2, "price": 2000, "cash": 800, "credit": 1000},
		{"title": "Handheld console", "product_type": "Consoles", "condition": "Good", "quantity": 1, "price": 9000, "cash": 3600, "credit": 4500},
	}}
	staff.PostJSON(tradeInPath, obj{"customer_id": 0, "items": offer["items"]}).AssertInvalid("customer_id")
	staff.PostJSON(tradeInPath, obj{"customer_id": sam.ID, "location_id": offer["location_id"]}).AssertInvalid("items")
	staff.PostJSON(tradeInPath, obj{"customer_id": sam.ID, "location_id": offer["location_id"], "items": []obj{{"title": "Disc", "quantity": 0}}}).
		AssertInvalid("items.0.quantity")
	staff.WithoutRedirects().PostJSON(tradeInPath, offer).AssertFound()
	staff.WithoutRedirects().PostJSON(tradeInPath, offer).AssertFound()
	client.AssertDatabaseCount("trade_ins", 1)

	saved, err := model.Query[models.TradeIn]().First(ctx)
	must(t, err)
	path := tradeInPath + "/" + text(saved.ID)
	staff.Get(path).AssertProp("trade_in.items.1.title", "Handheld console").AssertProp("trade_in.customer.first_name", "Sam")

	// The customer is still thinking, so nothing has moved...
	if onHand, _ := level(t, ctx, game.ID); onHand != 1 || balance(t, ctx, sam.ID) != 0 {
		t.Fatal("an offer changed something before it was accepted")
	}

	staff.PostJSON(path+"/decision", obj{"payout": "shells"}).AssertInvalid("payout")
	staff.WithoutRedirects().PostJSON(path+"/decision", obj{"payout": "credit"}).AssertFound()
	staff.PostJSON(path+"/decision", obj{"payout": "credit"}).AssertInvalid("offer")
	staff.PutJSON(path, offer).AssertInvalid("offer")

	if got := balance(t, ctx, sam.ID); got != 6500 {
		t.Fatalf("balance is %d", got)
	}
	if onHand, _ := level(t, ctx, game.ID); onHand != 3 {
		t.Fatalf("%d on hand", onHand)
	}
	client.AssertDatabaseHas("inventory_movements", db.Values{"variant_id": game.ID, "kind": "received", "on_hand_delta": 2})

	added, err := model.Query[models.Product]().With("variants").WhereEq("title", "Handheld console").First(ctx)
	must(t, err)
	if v := added.Variants[0]; added.Status != models.ProductDraft || v.Title != "Good" || v.Price != 9000 || added.Options.V[0].Name != "Condition" {
		t.Fatalf("product: %+v", added)
	}
	if onHand, _ := level(t, ctx, added.Variants[0].ID); onHand != 1 {
		t.Fatalf("%d consoles on hand", onHand)
	}

	staff.Get(tradeInPath+"?search=reed&status=accepted").AssertProp("trade_ins.total", 1)
	staff.Get(tradeInPath+"?search=console").AssertProp("trade_ins.total", 1)
	staff.Get(tradeInPath+"?search=nothing").AssertProp("trade_ins.total", 0)
}

func TestTradingInForCashOrNotAtAll(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	game := sell(t, ctx, "Star Racer", 2000, 0)
	sam := person(t, ctx, "sam@example.com")
	enable(t, ctx, "trade_ins", nil)

	offer := tradeins.Offer{CustomerID: sam.ID, LocationID: mainLocation(t, ctx), Items: []tradeins.Item{
		{VariantID: &game.ID, Title: "Star Racer", Quantity: 1, Price: 2000, Cash: 800, Credit: 1000},
	}}
	declined, err := tradeins.Create(ctx, offer)
	must(t, err)
	must(t, tradeins.Decline(ctx, declined.ID))

	accepted, err := tradeins.Create(ctx, offer)
	must(t, err)
	accepted, err = tradeins.Accept(ctx, accepted.ID, models.PayoutCash, nil)
	must(t, err)

	if accepted.Total != 800 || accepted.Payout != models.PayoutCash || balance(t, ctx, sam.ID) != 0 {
		t.Fatalf("trade-in: %+v", accepted)
	}
	if onHand, _ := level(t, ctx, game.ID); onHand != 1 {
		t.Fatalf("%d on hand", onHand)
	}
}

func TestATradeInFromARegisterThatWasOffline(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sam := person(t, ctx, "sam@example.com")
	yesterday := date.Now(ctx).Add(-24 * time.Hour).Truncate(time.Second)

	offer := tradeins.Offer{Key: "till-1-17", CustomerID: sam.ID, LocationID: mainLocation(t, ctx), Items: []tradeins.Item{
		{Key: "till-1-17-1", Title: "Dragon figure", Quantity: 1, Price: 3000, Cash: 1, Credit: 1234},
	}}
	for range 2 {
		recorded, err := tradeins.Record(ctx, offer, models.PayoutCredit, yesterday)
		must(t, err)
		if recorded.Total != 1234 || recorded.DecidedAt == nil || !recorded.DecidedAt.Equal(yesterday) {
			t.Fatalf("trade-in: %+v", recorded)
		}
	}
	client.AssertDatabaseCount("trade_ins", 1)
	client.AssertDatabaseCount("products", 1)

	// The same credit was spent online and at the register before either knew...
	spend := credit.Entry{CustomerID: sam.ID, Amount: -2000, Kind: models.CreditUsed, Key: "till-1-18", HappenedAt: yesterday}
	if err := credit.Add(ctx, spend); err == nil {
		t.Fatal("more credit was spent than there is")
	}
	spend.Done = true
	must(t, credit.Add(ctx, spend))
	must(t, credit.Add(ctx, spend))
	if got := balance(t, ctx, sam.ID); got != -766 {
		t.Fatalf("balance is %d", got)
	}
}

func TestManagersSetWhatTradeInsPay(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "trade_ins", nil)
	rate := obj{"product_type": "Consoles", "cash_ppm": 300000, "credit_ppm": 400000}

	signIn(client, models.RoleFulfillment).PostJSON("/admin/trade-in-rates", rate).AssertForbidden()
	manager := signIn(client, models.RoleManager)
	manager.PostJSON("/admin/trade-in-rates", obj{"product_type": "Consoles", "cash_ppm": 2000000}).AssertInvalid("cash_ppm")
	manager.WithoutRedirects().PostJSON("/admin/trade-in-rates", rate).AssertFound()
	rate["cash_ppm"] = 0
	manager.WithoutRedirects().PostJSON("/admin/trade-in-rates", rate).AssertFound()
	manager.Get(tradeInPath).AssertProp("rates.types.0.cash_ppm", 0)

	rate["product_type"] = ""
	manager.PostJSON("/admin/trade-in-rates", rate).AssertInvalid("product_type")
	rate["condition"], rate["minimum_stock"] = "Damaged", 5
	manager.WithoutRedirects().PostJSON("/admin/trade-in-rates", rate).AssertFound()
	manager.Get(tradeInPath).AssertProp("rates.types.0.condition", "Damaged").AssertProp("rates.types.0.minimum_stock", 5)
	_, err := model.Query[models.TradeInRate]().WhereEq("condition", "Damaged").Delete(ctx)
	must(t, err)

	saved, err := model.Query[models.TradeInRate]().First(ctx)
	must(t, err)
	manager.WithoutRedirects().DeleteJSON("/admin/trade-in-rates/" + text(saved.ID)).AssertFound()
	client.AssertDatabaseCount("trade_in_rates", 0)

	owner := signIn(client, models.RoleOwner)
	owner.PutJSON("/admin/modules/trade_ins", obj{"enabled": true, "values": obj{"cash_percent": "half"}}).AssertInvalid("cash_percent")
}

func TestStaffLookUpPeopleAndProducts(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sell(t, ctx, "Star Racer", 2000, 4)
	person(t, ctx, "sam@example.com")
	staff := signIn(client, models.RoleFulfillment)

	client.GetJSON("/admin/lookups/customers").AssertUnauthorized()
	staff.GetJSON("/admin/lookups/customers?search=sam+re").AssertJSONPath("data.0.name", "Sam Reed")
	staff.GetJSON("/admin/lookups/customers?search=555-0100").AssertJSONCount("data", 1)
	staff.GetJSON("/admin/lookups/customers?search=nobody").AssertJSONCount("data", 0)
	staff.GetJSON("/admin/lookups/variants?search=racer").AssertJSONPath("data.0.on_hand", 4).AssertJSONPath("data.0.variant", "")

	staff.PostJSON("/admin/lookups/customers", obj{"first_name": "Al", "email": "SAM@example.com"}).AssertInvalid("email")
	staff.PostJSON("/admin/lookups/customers", obj{"first_name": "Al", "phone": "1"}).AssertCreated().AssertJSONPath("name", "Al")
	staff.PostJSON("/admin/lookups/customers", obj{"first_name": "Bo"}).AssertCreated()
}

func TestCardsAreOfferedByTheRulesForSingles(t *testing.T) {
	client := tests.New(t)
	newMarket(t, client)
	ctx := client.Context()
	enable(t, ctx, "trade_ins", nil)
	copies := nearMint(2, 200)
	copies.FollowsMarket = true
	added := addSingles(t, ctx, "a", bolt(), copies)
	want, err := singles.OfferOf(ctx, added.VariantIDs[0])
	must(t, err)
	staff := signIn(client, models.RoleFulfillment)

	staff.GetJSON("/admin/lookups/variants?search=lightning").AssertJSONPath("data.0.offer.cash", want.Cash).AssertJSONPath("data.0.offer.credit", want.Credit)

	seller := person(t, ctx, "seller@example.com")
	tradeIn, err := tradeins.Create(ctx, tradeins.Offer{
		CustomerID: seller.ID, LocationID: mainLocation(t, ctx),
		Items: []tradeins.Item{{Key: "bolt", VariantID: &added.VariantIDs[0], Title: "Lightning Bolt", Quantity: 1, Price: 200, Cash: want.Cash, Credit: want.Credit}},
	})
	must(t, err)
	staff.Get(fmt.Sprintf("/admin/trade-ins/%d", tradeIn.ID)).AssertProp("offers.bolt.cash", want.Cash)
}
