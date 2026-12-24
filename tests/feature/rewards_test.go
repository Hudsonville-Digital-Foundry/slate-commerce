package feature_test

import (
	"context"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// startRewards gives points for every dollar from an hour ago on.
func startRewards(t testing.TB, ctx context.Context, pointsPerDollar int64, skipped ...int64) {
	t.Helper()
	enable(t, ctx, "rewards", nil)
	must(t, rewards.SaveProgram(ctx, pointsPerDollar*1000, date.Now(ctx).Add(-time.Hour), skipped))
}

func offer(t testing.TB, ctx context.Context, name string, points, amount int64) models.Reward {
	t.Helper()

	reward := models.Reward{Name: name, Points: points, Amount: amount, Active: true}
	must(t, model.Create(ctx, &reward))

	return reward
}

// points gives customers what they earned, and returns what someone has.
func points(t testing.TB, client *laraveltest.Client, customerID int64) int64 {
	t.Helper()
	must(t, client.Tick("rewards"))

	found, err := model.Find[models.Customer](client.Context(), customerID)
	must(t, err)
	sum, err := model.Query[models.PointsEntry]().WhereEq("customer_id", customerID).Sum[int64](client.Context(), "points")
	must(t, err)

	if sum != found.Points {
		t.Fatalf("the entries come to %d, but there are %d points", sum, found.Points)
	}

	return found.Points
}

func wantPoints(t testing.TB, client *laraveltest.Client, customerID, want int64) {
	t.Helper()

	if got := points(t, client, customerID); got != want {
		t.Fatalf("%d points, want %d", got, want)
	}
}

func TestOrdersEarnPointsAndRefundsTakeThemBack(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	startRewards(t, ctx, 2)
	order, _ := paidOrder(t, client, 5, 2)
	robin := *order.CustomerID

	// 20 dollars of shirts, without the 5 dollars for delivery...
	wantPoints(t, client, robin, 40)
	wantPoints(t, client, robin, 40)

	// What an order earned doesn't change with the program...
	must(t, rewards.SaveProgram(ctx, 50_000, date.Now(ctx).Add(-time.Hour), nil))
	manager := signIn(client, models.RoleManager)
	path := "/admin/orders/" + text(order.ID)
	manager.WithoutRedirects().PostJSON(path+"/refunds", obj{"amount": 1250}).AssertFound()
	wantPoints(t, client, robin, 20)

	must(t, rewards.Adjust(ctx, robin, -15, "Spent", "spent", nil))
	manager.WithoutRedirects().PostJSON(path+"/cancel", obj{}).AssertFound()
	wantPoints(t, client, robin, -15)
}

func TestEarlierOrdersAndUnpaidOnesEarnNothing(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, shirt := paidOrder(t, client, 5, 1)
	enable(t, ctx, "rewards", nil)
	wantPoints(t, client, *order.CustomerID, 0)

	client.Travel(2 * time.Hour)
	startRewards(t, ctx, 1)
	place(t, client, newCart(t, client, shirt.ID, 1), 1500)
	wantPoints(t, client, *order.CustomerID, 0)
}

func TestWhatIsPaidWithStoreCreditEarnsNothing(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	startRewards(t, ctx, 1)
	sam, _, token := creditCart(t, client, 1250)

	page := client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+token, creditForm(1250)).Header.Get("X-Inertia-Location")
	pay(client, page[len("http://localhost:8000"):], "yes")
	client.Get("/checkout/orders/" + onlyOrder(t, ctx).Token).AssertOK()

	// Half of the order is 10 dollars of the shirts...
	wantPoints(t, client, sam.ID, 10)

	signIn(client, models.RoleManager).WithoutRedirects().PostJSON("/admin/orders/"+text(onlyOrder(t, ctx).ID)+"/refunds", obj{"amount": 1250}).AssertFound()
	wantPoints(t, client, sam.ID, 0)
	signIn(client, models.RoleManager).WithoutRedirects().PostJSON("/admin/orders/"+text(onlyOrder(t, ctx).ID)+"/refunds", obj{"amount": 625}).AssertFound()
	wantPoints(t, client, sam.ID, 0)
}

// sold adds an order as sync copies it from a counter.
func sold(t testing.TB, ctx context.Context, id string, connection, customerID *int64, total int64) models.Order {
	t.Helper()
	number, err := checkout.NextNumber(ctx)
	must(t, err)

	now := date.Now(ctx)
	order := models.Order{
		Number: number, Token: id, Source: "lightspeed", ExternalID: &id, SyncConnectionID: connection, CustomerID: customerID, Currency: "USD",
		Subtotal: total, Total: total, Status: models.OrderCompleted, PaymentStatus: models.PaymentPaid, FulfillmentStatus: models.Fulfilled, PlacedAt: now, PaidAt: &now,
	}
	must(t, model.Create(ctx, &order))

	return order
}

func TestSalesAtTheCounterEarnPoints(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sam, kim := person(t, ctx, "sam@example.com"), person(t, ctx, "kim@example.com")
	connection := models.SyncConnection{Connector: "shopify", Name: "Shopify", Account: "a", DueAt: date.Now(ctx)}
	must(t, model.Create(ctx, &connection))
	startRewards(t, ctx, 1, connection.ID)

	sale := sold(t, ctx, "1", nil, &sam.ID, 2099)
	sold(t, ctx, "2", &connection.ID, &sam.ID, 5000)
	wantPoints(t, client, sam.ID, 20)

	// A return is a sale of its own there...
	sold(t, ctx, "3", nil, &sam.ID, -1000)
	wantPoints(t, client, sam.ID, 10)

	client.Travel(time.Minute)
	must(t, model.Update(ctx, &sale, db.Values{"customer_id": kim.ID}))
	wantPoints(t, client, kim.ID, 20)
	wantPoints(t, client, sam.ID, -10)
}

func TestCustomersOfACounterAreFoundByPhone(t *testing.T) {
	ctx := tests.New(t).Context()
	sam := person(t, ctx, "sam@example.com")

	find := func(first, last, phone string) *models.Customer {
		t.Helper()
		found, err := checkout.CustomerByPhone(ctx, models.Address{FirstName: first, LastName: last, Phone: phone})
		must(t, err)

		return found
	}

	if found := find("S", "reed", "+1 260-555-0100"); found == nil || found.ID != sam.ID {
		t.Fatalf("found %+v", found)
	}
	// Anyone can type this number in their account, so the name has to match...
	other := find("Alex", "Stone", "2605550100")
	if other == nil || other.ID == sam.ID || other.Email != nil {
		t.Fatalf("found %+v", other)
	}
	if again := find("", "", "260.555.0100"); again.ID != other.ID {
		t.Fatalf("found %+v", again)
	}
	if nobody := find("Alex", "Stone", "n/a"); nobody != nil {
		t.Fatalf("found %+v", nobody)
	}
}

func TestStaffRedeemPointsAtTheCounter(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	startRewards(t, ctx, 1)
	sam := person(t, ctx, "sam@example.com")
	five, pack := offer(t, ctx, "5 dollars off", 100, 500), offer(t, ctx, "Free booster pack", 80, 0)
	path := "/admin/rewards/customers/" + text(sam.ID)

	counter := signIn(client, models.RoleFulfillment)
	counter.PostJSON(path+"/adjustments", obj{"key": "a", "points": 250, "note": "From TapMango"}).AssertForbidden()
	manager := signIn(client, models.RoleManager)
	manager.WithoutRedirects().PostJSON(path+"/adjustments", obj{"key": "a", "points": 250, "note": "From TapMango"}).AssertFound()
	manager.PostJSON(path+"/adjustments", obj{"key": "b", "points": -251, "note": "Oops"}).AssertInvalid("points")
	wantPoints(t, client, sam.ID, 250)

	counter = signIn(client, models.RoleFulfillment)
	counter.Get(path).AssertOK().AssertProp("customer.points", 250)
	counter.WithoutRedirects().PostJSON(path+"/redemptions", obj{"key": "c", "reward_id": five.ID}).AssertFound()
	counter.WithoutRedirects().PostJSON(path+"/redemptions", obj{"key": "c", "reward_id": five.ID}).AssertFound()
	if wantPoints(t, client, sam.ID, 150); balance(t, ctx, sam.ID) != 0 {
		t.Fatal("a reward that was given at the counter became store credit too")
	}

	counter.WithoutRedirects().PostJSON(path+"/redemptions", obj{"key": "d", "reward_id": five.ID, "as_credit": true}).AssertFound()
	counter.PostJSON(path+"/redemptions", obj{"key": "e", "reward_id": pack.ID}).AssertInvalidMessage("points", "That takes 80 points, and there are 50.")
	if wantPoints(t, client, sam.ID, 50); balance(t, ctx, sam.ID) != 500 {
		t.Fatal("the reward isn't in the store credit")
	}
}

func TestCustomersTurnPointsIntoStoreCredit(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sam := person(t, ctx, "sam@example.com")
	five, pack := offer(t, ctx, "5 dollars off", 100, 500), offer(t, ctx, "Free booster pack", 80, 0)
	must(t, rewards.Adjust(ctx, sam.ID, 190, "Because they complained", "start", nil))

	shopper := customer(t, client, *sam.Email)
	shopper.GetJSON(api + "/account/rewards").AssertNotFound()
	startRewards(t, ctx, 1)
	client.GetJSON(api + "/account/rewards").AssertUnauthorized()
	shopper.GetJSON(api+"/account/rewards").AssertJSONPath("points", 190).AssertJSONPath("changes.0.note", "Changed by the store")

	redeem := obj{"reward_id": five.ID, "key": "one"}
	shopper.PostJSON(api+"/account/redemptions", redeem).AssertOK().AssertJSONPath("points", 90)
	shopper.PostJSON(api+"/account/redemptions", redeem).AssertOK().AssertJSONPath("points", 90)
	shopper.PostJSON(api+"/account/redemptions", obj{"reward_id": five.ID, "key": "two"}).AssertInvalid("points")
	shopper.PostJSON(api+"/account/redemptions", obj{"reward_id": pack.ID, "key": "three"}).AssertInvalid("reward_id")

	if got := balance(t, ctx, sam.ID); got != 500 {
		t.Fatalf("balance is %d", got)
	}
	client.AssertDatabaseHas("credit_entries", db.Values{"kind": models.CreditReward, "amount": 500})
	must(t, credit.Add(ctx, credit.Entry{CustomerID: sam.ID, Amount: -500, Kind: models.CreditUsed, Key: "used"}))
}

func TestManagersSetUpRewards(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	manager := signIn(client, models.RoleManager)
	manager.Get("/admin/rewards").AssertNotFound()
	enable(t, ctx, "rewards", nil)
	manager.Get("/admin/rewards").AssertOK().AssertProp("program", nil)

	program := obj{"rate_milli": 1500, "starts_at": "2026-12-01T00:00:00Z", "skipped_connections": []int64{}}
	manager.WithoutRedirects().PutJSON("/admin/rewards/program", program).AssertFound()
	manager.WithoutRedirects().PutJSON("/admin/rewards/program", program).AssertFound()
	client.AssertDatabaseCount("reward_programs", 1)

	manager.PostJSON("/admin/rewards", obj{"name": "", "points": 0}).AssertInvalid("name", "points")
	manager.WithoutRedirects().PostJSON("/admin/rewards", obj{"name": "Sticker", "points": 10, "active": true}).AssertFound()
	reward, err := model.Query[models.Reward]().First(ctx)
	must(t, err)
	manager.WithoutRedirects().PutJSON("/admin/rewards/"+text(reward.ID), obj{"name": "Sticker", "points": 20, "active": false}).AssertFound()
	client.AssertDatabaseHas("rewards", db.Values{"points": 20, "active": false})
	manager.WithoutRedirects().Delete("/admin/rewards/" + text(reward.ID)).AssertFound()
	client.AssertDatabaseCount("rewards", 0)

	signIn(client, models.RoleFulfillment).PutJSON("/admin/rewards/program", program).AssertForbidden()
}
