package feature_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func ticket(t testing.TB, ctx context.Context, customerID int64) obj {
	return obj{
		"customer_id": customerID, "location_id": mainLocation(t, ctx), "device": "Game console", "serial": "X-1", "problem": "Won't start",
		"belongings": "Charger", "deposit": 2000, "notify": true, "items": []obj{
			{"kind": "labor", "title": "Labor", "quantity": 1, "price": 5000},
			{"kind": "part", "title": "Disc drive", "quantity": 2, "price": 1500, "taxable": true},
		},
	}
}

// taxedLocation puts the main location in a state with a tax of 7%.
func taxedLocation(t testing.TB, ctx context.Context) {
	t.Helper()

	_, err := model.Query[models.Location]().WhereEq("id", mainLocation(t, ctx)).
		Update(ctx, db.Values{"address": db.NewJSON(models.Address{Country: "US", Region: "IN", PostalCode: "46750"})})
	must(t, err)
	must(t, model.Create(ctx, &models.TaxRate{Name: "Sales tax", Country: "US", Region: "IN", RatePPM: 70_000}))
}

func theRepair(t testing.TB, ctx context.Context) models.Repair {
	t.Helper()

	repair, err := model.Query[models.Repair]().With("items", "payments", "events").First(ctx)
	must(t, err)

	return repair
}

// payRepair pays what is due on the customer's page.
func payRepair(t testing.TB, client *laraveltest.Client, page string, amount int64) {
	t.Helper()

	next := client.WithoutRedirects().WithHeader("X-Inertia", "true").
		PostJSON(page+"/payments", obj{"provider": "test_payments", "amount": amount}).Header.Get("X-Inertia-Location")
	pay(client, strings.TrimPrefix(next, "http://localhost:8000"), "yes")

	order, err := model.Query[models.Order]().OrderByDesc("id").First(client.Context())
	must(t, err)
	client.Get("/checkout/orders/"+order.Token).AssertOK().AssertProp("order.payment_status", "paid")
}

func TestARepairFromIntakeToPickup(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	taxedLocation(t, ctx)
	enable(t, ctx, "test_payments", nil)
	sam := person(t, ctx, "sam@example.com")
	staff := signIn(client, models.RoleFulfillment)

	staff.Get("/admin/repairs").AssertNotFound()
	enable(t, ctx, "repairs", nil)
	staff.Get("/admin/repairs/create").AssertOK().AssertProp("taxable.part", true).AssertProp("taxable.labor", false)

	form := ticket(t, ctx, sam.ID)
	form["key"] = "click"
	staff.PostJSON("/admin/repairs", obj{"device": "Console", "location_id": form["location_id"]}).AssertInvalid("customer_id")
	for range 2 {
		staff.WithoutRedirects().PostJSON("/admin/repairs", form).AssertFound()
	}
	client.AssertDatabaseCount("repairs", 1)

	repair := theRepair(t, ctx)
	path, page := "/admin/repairs/"+text(repair.ID), "/repairs/"+repair.Token
	if repair.Total() != 8210 || repair.TaxTotal != 210 {
		t.Fatalf("total is %d with %d of tax", repair.Total(), repair.TaxTotal)
	}

	// What staff are still working out isn't shown yet...
	client.Get(page).AssertOK().AssertInertia("Repairs/Show").AssertProp("repair.items", []any{}).AssertProp("due", 0)
	client.PostJSON(page+"/answer", obj{"approved": true, "total": 8210}).AssertInvalid("answer")

	staff.WithoutRedirects().PutJSON(path+"/status", obj{"status": "estimated", "notify": true}).AssertFound()
	client.Get(page).AssertProp("repair.total", 8210).AssertProp("due", 0)
	client.PostJSON(page+"/answer", obj{"approved": true, "total": 1}).AssertInvalid("answer")
	client.WithoutRedirects().PostJSON(page+"/answer", obj{"approved": true, "total": 8210}).AssertFound()

	// The deposit first, and trying again after changing one's mind...
	client.Get(page).AssertProp("repair.status", "working").AssertProp("due", 2000).AssertProp("due_is_deposit", true)
	client.PostJSON(page+"/payments", obj{"provider": "test_payments", "amount": 1}).AssertInvalid("payment")
	client.PostJSON(page+"/payments", obj{"provider": "nothing", "amount": 2000}).AssertInvalid("provider")
	client.WithoutRedirects().PostJSON(page+"/payments", obj{"provider": "test_payments", "amount": 2000})
	payRepair(t, client, page, 2000)
	client.Get(page).AssertProp("repair.paid", 2000).AssertProp("due", 0)
	deliverEvents(t, client)
	deliverEvents(t, client)
	client.AssertDatabaseCount("repair_payments", 1)

	staff.WithoutRedirects().PostJSON(path+"/payments", obj{"key": "till", "method": "cash", "amount": 1000}).AssertFound()
	staff.WithoutRedirects().PostJSON(path+"/payments", obj{"key": "till", "method": "cash", "amount": 1000}).AssertFound()
	staff.PostJSON(path+"/payments", obj{"method": "cash", "amount": 5211}).AssertInvalid("amount")
	staff.PostJSON(path+"/payments", obj{"method": "cash", "amount": -100}).AssertInvalid("amount")

	staff.WithoutRedirects().PutJSON(path+"/status", obj{"status": "ready", "notify": true}).AssertFound()
	client.Get(page).AssertProp("due", 5210).AssertProp("due_is_deposit", false)
	payRepair(t, client, page, 5210)
	client.Get(page).AssertProp("due", 0).AssertProp("repair.paid", 8210)

	order, err := model.Query[models.Order]().With("items", "tax_lines", "discounts").OrderByDesc("id").First(ctx)
	must(t, err)
	if order.Total != 5210 || order.TaxTotal != 210 || order.DiscountTotal != 3000 || order.Status != models.OrderCompleted || len(order.TaxLines) != 1 {
		t.Fatalf("order: %+v", order)
	}
	client.Get("/checkout/orders/" + order.Token).AssertOK()
	client.AssertDatabaseCount("inventory_movements", 0)

	staff.WithoutRedirects().PutJSON(path+"/status", obj{"status": "picked_up"}).AssertFound()
	staff.PutJSON(path, form).AssertInvalid("repair")
	staff.Get(path).AssertOK().AssertInertia("Admin/Repairs/Show").AssertProp("repair.status", "picked_up")
	staff.Get("/admin/repairs").AssertProp("repairs.total", 0)
	staff.Get("/admin/repairs?search=console").AssertProp("repairs.total", 1)

	// The money goes back through the order...
	signIn(client, models.RoleManager).WithoutRedirects().PostJSON("/admin/orders/"+text(order.ID)+"/refunds", obj{"amount": 210}).AssertFound()
	deliverEvents(t, client)
	if got := theRepair(t, ctx).Paid(); got != 8000 {
		t.Fatalf("paid %d", got)
	}
}

func TestCustomersGetEmailsAboutTheirRepair(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	enable(t, ctx, "repairs", nil)
	sam := person(t, ctx, "sam@example.com")
	staff := signIn(client, models.RoleFulfillment)

	staff.WithoutRedirects().PostJSON("/admin/repairs", ticket(t, ctx, sam.ID)).AssertFound()
	deliverEvents(t, client)
	path := "/admin/repairs/" + text(theRepair(t, ctx).ID)
	staff.WithoutRedirects().PutJSON(path+"/status", obj{"status": "estimated", "notify": true}).AssertFound()
	deliverEvents(t, client)
	staff.WithoutRedirects().PutJSON(path+"/status", obj{"status": "ready"}).AssertFound()
	deliverEvents(t, client)

	sent.AssertSentTimes[mails.Repair](2)
	sent.AssertSent(func(m mails.Repair, email *mail.Email) bool {
		return m.Total == "80.00 USD" && strings.Contains(m.URL, "/repairs/")
	})
}

func TestDeclinedEstimatesAndRepairsWithoutATaxAddress(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "repairs", nil)
	sam := person(t, ctx, "sam@example.com")
	staff := signIn(client, models.RoleFulfillment)

	staff.WithoutRedirects().PostJSON("/admin/repairs", ticket(t, ctx, sam.ID)).AssertFound()
	repair := theRepair(t, ctx)
	if !repair.TaxPending {
		t.Fatal("the tax is known without an address")
	}
	path, page := "/admin/repairs/"+text(repair.ID), "/repairs/"+repair.Token
	staff.WithoutRedirects().PutJSON(path+"/status", obj{"status": "estimated"}).AssertFound()
	client.WithoutRedirects().PostJSON(page+"/answer", obj{"approved": false, "total": 8000}).AssertFound()
	client.Get(page).AssertProp("repair.status", "received")

	// Store credit pays for repairs too, and comes back when they are canceled...
	must(t, credit.Add(ctx, credit.Entry{CustomerID: sam.ID, Amount: 1500, Kind: models.CreditAdjusted, Key: "start"}))
	staff.PostJSON(path+"/payments", obj{"method": "credit", "amount": 1600}).AssertInvalid("amount")
	staff.WithoutRedirects().PostJSON(path+"/payments", obj{"method": "credit", "amount": 1500}).AssertFound()
	if got := balance(t, ctx, sam.ID); got != 0 {
		t.Fatalf("balance is %d", got)
	}
	signIn(client, models.RoleManager).WithoutRedirects().PostJSON(path+"/payments", obj{"method": "credit", "amount": -1500}).AssertFound()
	if got := balance(t, ctx, sam.ID); got != 1500 || theRepair(t, ctx).Paid() != 0 {
		t.Fatalf("balance is %d", got)
	}
}

func TestExemptAccountsPayNoTaxOnRepairs(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	taxedLocation(t, ctx)
	enable(t, ctx, "test_payments", nil)
	enable(t, ctx, "repairs", nil)
	company(t, ctx, models.Company{Name: "Arcade", TaxExempt: true, TaxCertificate: "IN-1"}, "arcade@example.com")
	buyer, err := model.Query[models.Customer]().WhereEq("email", "arcade@example.com").First(ctx)
	must(t, err)

	signIn(client, models.RoleFulfillment).WithoutRedirects().PostJSON("/admin/repairs", ticket(t, ctx, buyer.ID)).AssertFound()
	repair := theRepair(t, ctx)
	if repair.TaxTotal != 0 || repair.TaxPending {
		t.Fatalf("tax is %d", repair.TaxTotal)
	}

	signIn(client, models.RoleFulfillment).WithoutRedirects().PutJSON("/admin/repairs/"+text(repair.ID)+"/status", obj{"status": "ready"}).AssertFound()
	payRepair(t, client, "/repairs/"+repair.Token, 8000)
	client.AssertDatabaseHas("orders", db.Values{"tax_exempt": true, "tax_certificate": "IN-1", "total": 8000})
}
