package feature_test

import (
	"context"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/consignment"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// consign takes in items of 10 dollars, of which the owner gets 60%, and
// publishes them.
func consign(t testing.TB, client *laraveltest.Client, quantity int64) (models.Customer, models.ConsignmentItem) {
	t.Helper()

	ctx := client.Context()
	enable(t, ctx, "consignment", nil)
	owner := person(t, ctx, "owner@example.com")
	agreement, err := consignment.Create(ctx, consignment.Agreement{
		CustomerID: owner.ID, LocationID: mainLocation(t, ctx), WaitingDays: 14, EndsAt: date.Now(ctx).AddDate(0, 0, 90),
		Items: []consignment.Item{{Title: "Rare game", Condition: "Good", Quantity: quantity, Price: 1000, SharePPM: 600_000}},
	})
	must(t, err)

	item, err := model.Query[models.ConsignmentItem]().WhereEq("consignment_id", agreement.ID).First(ctx)
	must(t, err)
	_, err = model.Query[models.Product]().Update(ctx, db.Values{"status": models.ProductActive})
	must(t, err)

	return owner, item
}

func owes(t testing.TB, ctx context.Context, customerID, owed, payable int64) {
	t.Helper()

	got, err := consignment.BalanceOf(ctx, customerID)
	must(t, err)
	if got.Owed != owed || got.Payable != payable {
		t.Fatalf("owed %d and payable %d, want %d and %d", got.Owed, got.Payable, owed, payable)
	}
}

func TestAConsignedItemIsSoldAndItsOwnerPaid(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner, item := consign(t, client, 3)
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)

	pay(client, place(t, client, newCart(t, client, item.VariantID, 2), 2000), "yes")
	client.Get("/checkout/orders/" + onlyOrder(t, ctx).Token).AssertOK()
	deliverEvents(t, client)
	deliverEvents(t, client)
	must(t, client.Tick("module:consignment:sales"))
	owes(t, ctx, owner.ID, 1200, 0)
	client.AssertDatabaseCount("consignment_entries", 1)
	client.AssertDatabaseHas("consignment_items", db.Values{"id": item.ID, "sold_quantity": 2})

	// The buyer returns one, which takes that part away again on the same day...
	order := onlyOrder(t, ctx)
	manager := signIn(client, models.RoleManager)
	manager.WithoutRedirects().PostJSON("/admin/orders/"+text(order.ID)+"/refunds", obj{"amount": 1000, "restock": obj{text(order.Items[0].ID): 1}}).AssertFound()
	deliverEvents(t, client)
	owes(t, ctx, owner.ID, 600, 0)

	client.Travel(15 * 24 * time.Hour)
	owes(t, ctx, owner.ID, 600, 600)

	path := "/admin/consignors/" + text(owner.ID)
	signIn(client, models.RoleFulfillment).Get(path).AssertForbidden()
	manager = signIn(client, models.RoleManager)
	manager.Get("/admin/consignors").AssertOK().AssertInertia("Admin/Consignments/Owners").AssertProp("owners.0.payable", 600)
	manager.PostJSON(path+"/payouts", obj{"method": "credit", "amount": 601}).AssertInvalid("amount")
	manager.PostJSON(path+"/payouts", obj{"method": "shells", "amount": 600}).AssertInvalid("method")
	for range 2 {
		manager.WithoutRedirects().PostJSON(path+"/payouts", obj{"key": "click", "method": "credit", "amount": 600}).AssertFound()
	}
	owes(t, ctx, owner.ID, 0, 0)
	if got := balance(t, ctx, owner.ID); got != 600 {
		t.Fatalf("store credit is %d", got)
	}
	manager.Get(path).AssertOK().AssertInertia("Admin/Consignments/Owner").AssertProp("entries.total", 3)

	// A refund after the payout leaves the owner in debt until the next sale...
	manager.WithoutRedirects().PostJSON("/admin/orders/"+text(order.ID)+"/refunds", obj{"amount": 1000, "restock": obj{}}).AssertFound()
	deliverEvents(t, client)
	owes(t, ctx, owner.ID, -600, 0)
	manager.PostJSON(path+"/corrections", obj{"amount": 600}).AssertInvalid("note")
	manager.WithoutRedirects().PostJSON(path+"/corrections", obj{"amount": 600, "note": "Our mistake"}).AssertFound()
	owes(t, ctx, owner.ID, 0, 0)
}

func TestConsignedSalesFromAnotherSystemCount(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner, item := consign(t, client, 3)

	// Copied orders tell nobody that they were paid...
	order := models.Order{
		Number: "77", Token: "copied", Source: "lightspeed", Origin: "Till", Currency: "USD", Total: 1590, Subtotal: 1500, TaxTotal: 90,
		Status: models.OrderCompleted, PaymentStatus: models.PaymentPaid, FulfillmentStatus: models.Fulfilled, PlacedAt: date.Now(ctx).AddDate(0, 0, -20),
	}
	must(t, model.Create(ctx, &order))
	line := models.OrderItem{OrderID: order.ID, VariantID: &item.VariantID, Title: "Rare game", Price: 1000, Quantity: 2, Discount: 500, Tax: 90, Total: 1590, FulfilledQuantity: 2}
	must(t, model.Create(ctx, &line))
	must(t, client.Tick("module:consignment:sales"))
	owes(t, ctx, owner.ID, 900, 900)

	// ...and get new lines when they change there.
	client.Travel(time.Minute)
	must(t, model.Delete(ctx, &line))
	again := models.OrderItem{OrderID: order.ID, VariantID: &item.VariantID, Title: "Rare game", Price: 1000, Quantity: 2, Discount: 500, Tax: 90, Total: 1590, FulfilledQuantity: 2, ReturnedQuantity: 1}
	must(t, model.Create(ctx, &again))
	must(t, model.Update(ctx, &order, db.Values{"refunded_total": 795, "payment_status": models.PaymentPartiallyRefunded}))
	must(t, client.Tick("module:consignment:sales"))
	owes(t, ctx, owner.ID, 450, 450)
	client.AssertDatabaseHas("consignment_items", db.Values{"id": item.ID, "sold_quantity": 1})

	// A register can also sell a returned item for a negative price. That comes
	// off at once when the sale could be paid already...
	client.Travel(time.Minute)
	back := models.Order{
		Number: "78", Token: "back", Source: "lightspeed", Origin: "Till", Currency: "USD", Total: -750, Subtotal: -750,
		Status: models.OrderCompleted, PaymentStatus: models.PaymentPaid, FulfillmentStatus: models.Fulfilled, PlacedAt: date.Now(ctx),
	}
	must(t, model.Create(ctx, &back))
	must(t, model.Create(ctx, &models.OrderItem{OrderID: back.ID, VariantID: &item.VariantID, Title: "Rare game", Price: -750, Quantity: 1, Total: -750, FulfilledQuantity: 1}))
	for range 2 {
		must(t, client.Tick("module:consignment:sales"))
	}
	owes(t, ctx, owner.ID, 0, 0)
	client.AssertDatabaseHas("consignment_items", db.Values{"id": item.ID, "sold_quantity": 0})
}

func TestStaffTakeInExtendAndGiveBackConsignedItems(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner := person(t, ctx, "owner@example.com")
	staff := signIn(client, models.RoleFulfillment)

	staff.Get("/admin/consignments").AssertNotFound()
	enable(t, ctx, "consignment", nil)
	staff.Get("/admin/consignments/create").AssertOK().AssertProp("share_ppm", 600000).AssertProp("waiting_days", 14)

	agreement := obj{
		"key": "click", "customer_id": owner.ID, "location_id": mainLocation(t, ctx), "waiting_days": 7, "ends_on": "2999-01-31",
		"items": []obj{{"title": "Arcade cabinet", "quantity": 1, "price": 90000, "share_ppm": 750000}, {"title": "Comic", "quantity": 4, "price": 500, "share_ppm": 500000}},
	}
	for range 2 {
		staff.WithoutRedirects().PostJSON("/admin/consignments", agreement).AssertFound()
	}
	client.AssertDatabaseCount("consignments", 1)
	agreement["key"], agreement["ends_on"] = "other", "2001-01-31"
	staff.PostJSON("/admin/consignments", agreement).AssertInvalid("ends_at")
	agreement["ends_on"] = "soon"
	staff.PostJSON("/admin/consignments", agreement).AssertInvalid("ends_on")

	saved, err := model.Query[models.Consignment]().First(ctx)
	must(t, err)
	comic, err := model.Query[models.ConsignmentItem]().WhereEq("title", "Comic").With("variant.product").First(ctx)
	must(t, err)
	if comic.Variant.SKU != saved.Number+"-2" || comic.Variant.Product.Status != models.ProductDraft {
		t.Fatalf("variant: %+v", comic.Variant)
	}
	path, itemPath := "/admin/consignments/"+text(saved.ID), "/admin/consignment-items/"+text(comic.ID)
	staff.Get(path).AssertOK().AssertInertia("Admin/Consignments/Show").AssertProp("consignment.items.1.title", "Comic")

	staff.PutJSON(itemPath, obj{"share_ppm": 400000}).AssertForbidden()
	manager := signIn(client, models.RoleManager)
	manager.WithoutRedirects().PutJSON(itemPath, obj{"share_ppm": 400000}).AssertFound()

	staff = signIn(client, models.RoleFulfillment)
	staff.PostJSON(itemPath+"/returns", obj{"quantity": 5}).AssertInvalid("quantity")
	for range 2 {
		staff.WithoutRedirects().PostJSON(itemPath+"/returns", obj{"key": "back", "quantity": 1}).AssertFound()
		staff.WithoutRedirects().PostJSON(itemPath+"/sales", obj{"key": "till", "quantity": 2, "price": 450}).AssertFound()
	}
	staff.PostJSON(itemPath+"/sales", obj{"quantity": 2, "price": 450}).AssertInvalid("quantity")
	owes(t, ctx, owner.ID, 360, 0)
	if onHand, _ := level(t, ctx, comic.VariantID); onHand != 1 {
		t.Fatalf("%d on hand", onHand)
	}
	signIn(client, models.RoleManager).PutJSON(itemPath, obj{"share_ppm": 1}).AssertInvalid("share_ppm")

	staff = signIn(client, models.RoleFulfillment)
	staff.WithoutRedirects().PutJSON(path, obj{"waiting_days": 0, "ends_on": "2999-06-30", "note": "Asked for more time"}).AssertFound()
	staff.Get("/admin/consignments?state=ended").AssertProp("consignments.total", 0).AssertProp("ended", 0)
	staff.Get("/admin/consignments?state=selling&search=comic").AssertProp("consignments.total", 1)
	staff.Get("/admin/consignments?state=finished").AssertProp("consignments.total", 0)
}
