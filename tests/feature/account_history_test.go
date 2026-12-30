package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// histories are the lists in someone's account that are about them alone.
var histories = []string{"orders", "subscriptions", "repairs", "trade-ins", "consignments", "tickets", "store-credit"}

func TestAnAccountIsOnlyForItsOwner(t *testing.T) {
	client := tests.New(t)
	stranger := customer(t, client, "stranger@example.com")

	for _, history := range histories {
		client.GetJSON(api + "/account/" + history).AssertStatus(401)
		stranger.GetJSON(api+"/account/"+history).AssertOK().AssertJSONCount("data", 0).AssertHeader("Cache-Control", "private, no-store")
	}
}

func TestCustomersFollowTheirParcels(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, _ := paidOrder(t, client, 5, 2)
	robin := customer(t, client, order.Email)
	robin.GetJSON(api+"/account/orders").AssertOK().AssertJSONCount("data.0.parcels", 0)

	must(t, model.Create(ctx, &models.Fulfillment{OrderID: order.ID, Status: models.FulfillmentCanceled, TrackingNumber: "VOID"}))
	must(t, model.Create(ctx, &models.Fulfillment{
		OrderID: order.ID, Status: models.FulfillmentSent, TrackingCompany: "USPS", TrackingNumber: "9400", TrackingURL: "https://track.example/9400",
	}))
	orders := robin.GetJSON(api+"/account/orders").AssertOK().AssertJSONCount("data.0.parcels", 1).
		AssertJSONPath("data.0.parcels.0.number", "9400").AssertJSONPath("data.0.parcels.0.url", "https://track.example/9400").JSON[obj]()
	readSpec(t, "storefront").check(t, "Order", orders["data"].([]any)[0])
}

func TestCustomersSeeTheirRepairs(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "repairs", nil)
	sam := person(t, ctx, "sam@example.com")
	form := ticket(t, ctx, sam.ID)
	form["note"], form["notify"] = "Smells of smoke", false
	signIn(client, models.RoleManager).WithoutRedirects().PostJSON("/admin/repairs", form).AssertFound()

	// Nobody has told Sam a price yet...
	mine := customer(t, client, "sam@example.com")
	mine.GetJSON(api+"/account/repairs").AssertOK().AssertJSONCount("data", 1).AssertJSONPath("data.0.status", "received").
		AssertJSONPath("data.0.device", "Game console").AssertJSONPath("data.0.total", nil).AssertDontSee("smoke")

	repair := theRepair(t, ctx)
	_, err := model.Query[models.Repair]().Update(ctx, db.Values{"status": models.RepairWorking})
	must(t, err)
	repairs := mine.GetJSON(api+"/account/repairs").AssertOK().AssertJSONPath("data.0.total", 8000).AssertJSONPath("data.0.amount_due", 2000).
		AssertJSONPath("data.0.url", "http://localhost:8000/repairs/"+repair.Token).JSON[obj]()
	readSpec(t, "storefront").check(t, "Repair", repairs["data"].([]any)[0])

	// The page of a repair is gone while they are switched off...
	_, err = model.Query[models.ModuleInstall]().WhereEq("module", "repairs").Update(ctx, db.Values{"enabled": false})
	must(t, err)
	mine.GetJSON(api+"/account/repairs").AssertOK().AssertJSONCount("data", 0)
}

func TestCustomersSeeWhatTheyTradedIn(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sam := person(t, ctx, "sam@example.com")
	must(t, model.Create(ctx, &models.TradeIn{
		StoreID: models.FirstStore, Key: "one", Number: "T1", CustomerID: sam.ID, LocationID: mainLocation(t, ctx), Status: models.TradeInOffered,
		Currency: "USD", Note: "Haggles",
	}))
	trade, err := model.Query[models.TradeIn]().First(ctx)
	must(t, err)
	must(t, model.Create(ctx, &models.TradeInItem{
		TradeInID: trade.ID, Key: "a", Title: "Star Racer", Condition: "Good", Quantity: 2, Price: 2000, Cash: 800, Credit: 1000,
	}))

	trades := customer(t, client, "sam@example.com").GetJSON(api+"/account/trade-ins").AssertOK().AssertJSONCount("data", 1).
		AssertJSONPath("data.0.cash", 1600).AssertJSONPath("data.0.credit", 2000).AssertJSONPath("data.0.items.0.title", "Star Racer").
		AssertDontSee("Haggles").AssertDontSee("price").JSON[obj]()
	readSpec(t, "storefront").check(t, "TradeIn", trades["data"].([]any)[0])
}

func TestOwnersFollowWhatTheStoreSellsForThem(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner, item := consign(t, client, 3)
	must(t, model.Create(ctx, &models.ConsignmentEntry{
		StoreID: models.FirstStore, CustomerID: owner.ID, ConsignmentItemID: &item.ID, Kind: models.ConsignmentSale, Quantity: 1, Amount: 600, Key: "sale",
		PayableAt: date.Now(ctx).Add(time.Hour), HappenedAt: date.Now(ctx),
	}))
	_, err := model.Query[models.ConsignmentItem]().Update(ctx, db.Values{"sold_quantity": 1})
	must(t, err)

	mine := customer(t, client, "owner@example.com")
	found := mine.GetJSON(api+"/account/consignments").AssertOK().AssertJSONPath("owed", 600).AssertJSONPath("payable", 0).
		AssertJSONPath("data.0.items.0.sold", 1).AssertJSONPath("data.0.items.0.share_percent", 60).JSON[any]()
	spec := readSpec(t, "storefront")
	spec.check(t, "ConsignmentPage", found)

	client.Travel(2 * time.Hour)
	signIn(client, models.RoleManager).WithoutRedirects().
		PostJSON("/admin/consignors/"+text(owner.ID)+"/payouts", obj{"method": "cash", "amount": 600, "note": "Late again"}).AssertFound()
	found = mine.GetJSON(api+"/account/consignments").AssertOK().AssertJSONPath("owed", 0).AssertJSONPath("payouts.0.amount", 600).
		AssertDontSee("Late again").JSON[any]()
	spec.check(t, "ConsignmentPage", found)
}

func TestCustomersFindTheirTickets(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	event := addEvent(t, client, "Draft night", obj{"admission": "tickets", "seats": 8, "per_booking": 4})
	d, err := model.Query[models.EventDate]().WhereEq("event_id", event.ID).First(ctx)
	must(t, err)

	// Nobody has to sign in to get a free ticket, so only its address says whose it is...
	client.WithoutRedirects().WithHeader("X-Inertia", "true").
		PostJSON("/book/"+text(d.ID), obj{"name": "Sam Reed", "email": "Sam@example.com", "quantity": 2, "price": 0}).AssertStatus(409)

	sam := customer(t, client, "sam@example.com")
	tickets := sam.GetJSON(api+"/account/tickets").AssertOK().AssertJSONCount("data", 1).AssertJSONPath("data.0.title", "Draft night").
		AssertJSONPath("data.0.tickets", 2).AssertJSONPath("data.0.over", false).JSON[obj]()
	readSpec(t, "storefront").check(t, "Booking", tickets["data"].([]any)[0])

	_, err = model.Query[models.EventDate]().WhereEq("id", d.ID).Update(ctx, db.Values{"canceled_at": date.Now(ctx)})
	must(t, err)
	sam.GetJSON(api+"/account/tickets").AssertJSONPath("data.0.canceled", true).AssertJSONPath("data.0.tickets", 0)
}

func TestCustomersSeeWhereTheirStoreCreditCameFrom(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sam := person(t, ctx, "sam@example.com")
	must(t, credit.Add(ctx, credit.Entry{CustomerID: sam.ID, Amount: 2000, Kind: models.CreditTradeIn, Note: "Trade-in T1", Key: "a"}))
	client.Travel(time.Minute)
	must(t, credit.Add(ctx, credit.Entry{CustomerID: sam.ID, Amount: -500, Kind: models.CreditAdjusted, Note: "Counted it wrong, sigh", Key: "b"}))

	changes := customer(t, client, "sam@example.com").GetJSON(api+"/account/store-credit").AssertOK().AssertJSONCount("data", 2).
		AssertJSONPath("data.0.amount", -500).AssertJSONPath("data.1.kind", "trade_in").AssertDontSee("sigh").JSON[obj]()
	readSpec(t, "storefront").check(t, "CreditChange", changes["data"].([]any)[0])
}

func TestAnAccountKeepsToItsStore(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "repairs", nil)
	sam := person(t, ctx, "sam@example.com")
	signIn(client, models.RoleManager).WithoutRedirects().PostJSON("/admin/repairs", ticket(t, ctx, sam.ID)).AssertFound()

	sodas, _ := secondStore(t, client)
	_, err := model.Query[models.Repair]().Update(ctx, db.Values{"store_id": sodas.ID})
	must(t, err)
	customer(t, client, "sam@example.com").GetJSON(api+"/account/repairs").AssertOK().AssertJSONCount("data", 0)
}

func TestSlateHasAnAccountPageOfItsOwn(t *testing.T) {
	client := tests.New(t)
	address := client.GetJSON(api + "/store").AssertOK().JSON[obj]()["account_url"].(string)
	if address != "http://localhost:8000/my-account" {
		t.Fatalf("the account is at %s", address)
	}

	client.Get("/my-account").AssertOK().AssertInertia("Account/Show").AssertProp("store.name", "Corner Shop").AssertHeader("X-Robots-Tag", "noindex")
}
