package feature_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// startRewards gives points for every dollar from an hour ago on.
func startRewards(t testing.TB, ctx context.Context, pointsPerDollar int64, skipped ...int64) {
	t.Helper()
	enable(t, ctx, "rewards", nil)
	must(t, rewards.SaveProgram(ctx, models.RewardProgram{RateMilli: pointsPerDollar * 1000, StartsAt: date.Now(ctx).Add(-time.Hour), LevelMonths: 12, SkippedConnections: db.NewJSON(skipped)}))
}

func changeProgram(t testing.TB, ctx context.Context, values db.Values) {
	t.Helper()
	_, err := model.Query[models.RewardProgram]().Update(ctx, values)
	must(t, err)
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

	found, err := rewards.Balance(client.Context(), customerID)
	must(t, err)
	sum, err := model.Query[models.PointsEntry]().WhereEq("customer_id", customerID).Sum[int64](client.Context(), "points")
	must(t, err)

	if sum != found {
		t.Fatalf("the entries come to %d, but there are %d points", sum, found)
	}

	return found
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
	changeProgram(t, ctx, db.Values{"rate_milli": 50_000})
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

func TestLevelsEarnMorePoints(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	startRewards(t, ctx, 1)
	manager := signIn(client.NewBrowser(), models.RoleManager)
	manager.PostJSON("/admin/rewards/levels", obj{"name": "", "spend": 0, "multiplier_milli": 900}).AssertInvalid("name", "multiplier_milli")
	for name, level := range map[string]obj{
		"Silver": {"name": "Silver", "spend": 100_00, "multiplier_milli": 1500},
		"Gold":   {"name": "Gold", "spend": 500_00, "multiplier_milli": 2000},
	} {
		manager.WithoutRedirects().PostJSON("/admin/rewards/levels", level).AssertFound()
		client.AssertDatabaseHas("reward_levels", db.Values{"name": name})
	}

	// What someone bought before the program counts for their level, as long as it isn't too long ago...
	sam := person(t, ctx, "sam@example.com")
	for id, age := range map[string]time.Duration{"old": 400 * 24 * time.Hour, "recent": 90 * 24 * time.Hour} {
		before := sold(t, ctx, id, nil, &sam.ID, 400_00)
		must(t, model.Update(ctx, &before, db.Values{"placed_at": date.Now(ctx).Add(-age)}))
	}

	sold(t, ctx, "1", nil, &sam.ID, 100_00)
	wantPoints(t, client, sam.ID, 150)
	client.Travel(time.Minute)
	sold(t, client.Context(), "2", nil, &sam.ID, 100_00)
	wantPoints(t, client, sam.ID, 350)
	client.Travel(time.Minute)

	manager = signIn(client, models.RoleManager)
	page := customer(t, client.NewBrowser(), *sam.Email).GetJSON(api + "/account/rewards").AssertOK()
	page.AssertJSONPath("standing.level", "Gold").AssertJSONPath("standing.multiplier", 2).AssertJSONPath("standing.next", nil)
	manager.Get("/admin/rewards/customers/"+text(sam.ID)).AssertOK().AssertProp("standing.spent", 600_00)

	gold, err := model.Query[models.RewardLevel]().WhereEq("name", "Gold").First(ctx)
	must(t, err)
	manager.WithoutRedirects().PutJSON("/admin/rewards/levels/"+text(gold.ID), obj{"name": "Gold", "spend": 900_00, "multiplier_milli": 2000}).AssertFound()
	manager.Get("/admin/rewards/customers/"+text(sam.ID)).AssertProp("standing.level.name", "Silver").AssertProp("standing.next.name", "Gold")
	manager.WithoutRedirects().Delete("/admin/rewards/levels/" + text(gold.ID)).AssertFound()
	client.AssertDatabaseCount("reward_levels", 1)
}

func TestBirthdaysAndNewAccountsGetPoints(t *testing.T) {
	// It's still February 28 in Indiana...
	client := tests.New(t).TravelTo(time.Date(2027, 3, 1, 3, 0, 0, 0, time.UTC))
	ctx := client.Context()
	sam := person(t, ctx, "sam@example.com")
	startRewards(t, ctx, 1)
	changeProgram(t, ctx, db.Values{"join_points": 25, "birthday_points": 50, "time_zone": "America/Indiana/Indianapolis"})
	wantPoints(t, client, sam.ID, 0)

	shopper := customer(t, client, *sam.Email)
	wantPoints(t, client, sam.ID, 25)
	shopper.PutJSON(api+"/account/birthday", obj{"birthday": "02-30"}).AssertInvalid("birthday")
	shopper.PutJSON(api+"/account/birthday", obj{"birthday": "02-29"}).AssertOK().AssertJSONPath("birthday.date", "02-29")
	shopper.PutJSON(api+"/account/birthday", obj{"birthday": "03-02"}).AssertInvalid("birthday")
	wantPoints(t, client, sam.ID, 75)
	wantPoints(t, client, sam.ID, 75)

	// 2028 has a February 29...
	client.TravelTo(time.Date(2028, 2, 28, 18, 0, 0, 0, time.UTC))
	wantPoints(t, client, sam.ID, 75)
	client.TravelTo(time.Date(2028, 3, 2, 18, 0, 0, 0, time.UTC))
	wantPoints(t, client, sam.ID, 125)

	path := "/admin/rewards/customers/" + text(sam.ID) + "/birthday"
	counter := signIn(client.NewBrowser(), models.RoleFulfillment)
	counter.PutJSON(path, obj{"birthday": "13-01"}).AssertInvalid("birthday")
	counter.WithoutRedirects().PutJSON(path, obj{"birthday": "03-01"}).AssertFound()
	wantPoints(t, client, sam.ID, 125)
}

func TestCustomersBringFriends(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sam, kim := person(t, ctx, "sam@example.com"), person(t, ctx, "kim@example.com")
	startRewards(t, ctx, 1)
	shopper := customer(t, client.NewBrowser(), *sam.Email)
	shopper.GetJSON(api+"/account/rewards").AssertJSONPath("referral", nil)
	changeProgram(t, ctx, db.Values{"referrer_points": 100, "friend_points": 40})

	code := shopper.GetJSON(api+"/account/rewards").AssertJSONPath("referral.takes_code", true).JSON[obj]()["referral"].(map[string]any)["code"].(string)
	shopper.PostJSON(api+"/account/referral", obj{"code": code}).AssertInvalid("code")
	friend := customer(t, client.NewBrowser(), *kim.Email)
	friend.PostJSON(api+"/account/referral", obj{"code": "NOBODY"}).AssertInvalid("code")
	friend.PostJSON(api+"/account/referral", obj{"code": " " + strings.ToLower(code)}).AssertOK().AssertJSONPath("referral.takes_code", false)
	friend.PostJSON(api+"/account/referral", obj{"code": code}).AssertInvalid("code")
	counter := signIn(client.NewBrowser(), models.RoleFulfillment)
	counter.PostJSON("/admin/rewards/customers/"+text(sam.ID)+"/referral", obj{"referrer_id": kim.ID}).AssertInvalid("referrer_id")
	wantPoints(t, client, sam.ID, 0)

	// What was promised stays the same until the first order...
	changeProgram(t, ctx, db.Values{"referrer_points": 1})
	sold(t, ctx, "1", nil, &kim.ID, 10_00)
	wantPoints(t, client, sam.ID, 100)
	wantPoints(t, client, kim.ID, 50)
	sold(t, ctx, "2", nil, &kim.ID, 10_00)
	wantPoints(t, client, sam.ID, 100)

	alex := person(t, ctx, "alex@example.com")
	old := sold(t, ctx, "3", nil, &alex.ID, 10_00)
	must(t, model.Update(ctx, &old, db.Values{"placed_at": date.Now(ctx).Add(-31 * 24 * time.Hour)}))
	path := "/admin/rewards/customers/" + text(alex.ID)
	counter.PostJSON(path+"/referral", obj{"referrer_id": sam.ID}).AssertInvalid("referrer_id")
	must(t, model.Update(ctx, &old, db.Values{"placed_at": date.Now(ctx).Add(-24 * time.Hour)}))
	counter.WithoutRedirects().PostJSON(path+"/referral", obj{"referrer_id": sam.ID}).AssertFound()
	counter.Get(path).AssertOK().AssertProp("referrer.name", "Sam Reed").AssertProp("referrer.rewarded", false)
}

func TestPointsMoveFromAnotherSystem(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sam := person(t, ctx, "sam@example.com")
	file := `First Name,Last Name,Email,Phone Number,Points,Birthday
Sam,Reed,SAM@example.com,,"1,250",2/29/1988
Pat,Lee,,+1 (260) 555-0199,80.0,1990-12-31
Kim,Vale,kim@example.com,,0,July 4
Lou,Ray,lou@example.com,,-4,
Jo,Poe,jo@example.com,,lots,
Max,Orr,max@example.com,,5,sometime
Nobody,New,new@example.com,,0,
`

	for range 2 {
		_, err := importer.Run(ctx, importer.Points, "tapmango.csv", strings.NewReader(file))
		must(t, err)
	}

	wantPoints(t, client, sam.ID, 1250)
	client.AssertDatabaseCount("points_entries", 3)
	client.AssertDatabaseCount("customers", 4)
	client.AssertDatabaseHas("reward_accounts", db.Values{"points": 80})
	client.AssertDatabaseHas("customers", db.Values{"id": sam.ID, "birthday": "02-29"})
	client.AssertDatabaseHas("customers", db.Values{"first_name": "Pat", "birthday": "12-31"})
	client.AssertDatabaseHas("customers", db.Values{"email": "kim@example.com", "birthday": "07-04"})
	client.AssertDatabaseHas("imports", db.Values{"created": 3, "updated": 1, "skipped": 3})
	client.AssertDatabaseHas("imports", db.Values{"created": 0, "updated": 0, "skipped": 7})

	again, err := importer.Run(ctx, importer.Points, "tapmango.csv", strings.NewReader("Email,Points\nsam@example.com,9\n"))
	must(t, err)
	if wantPoints(t, client, sam.ID, 1250); len(again.Problems.V) != 1 {
		t.Fatalf("problems: %v", again.Problems.V)
	}
}
