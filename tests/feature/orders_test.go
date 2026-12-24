package feature_test

import (
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func paidOrder(t testing.TB, client *laraveltest.Client, stock, quantity int64) (models.Order, models.Variant) {
	t.Helper()

	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 500)
	shirt := sell(t, ctx, "Shirt", 1000, stock)

	pay(client, place(t, client, newCart(t, client, shirt.ID, quantity), 1000*quantity+500), "yes")
	client.Get("/checkout/orders/" + onlyOrder(t, ctx).Token).AssertOK()

	return onlyOrder(t, ctx), shirt
}

func TestStaffFulfillAnOrderInTwoParts(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, shirt := paidOrder(t, client, 5, 3)
	item := strconv.FormatInt(order.Items[0].ID, 10)
	path := "/admin/orders/" + strconv.FormatInt(order.ID, 10) + "/fulfillments"
	staff := signIn(client, models.RoleFulfillment)

	staff.PostJSON(path, obj{"quantities": obj{item: 4}}).AssertInvalid("quantities")
	staff.WithoutRedirects().PostJSON(path, obj{"quantities": obj{item: 1}, "tracking_number": "1Z"}).AssertFound()

	if got := onlyOrder(t, ctx); got.FulfillmentStatus != models.PartiallyFulfilled || got.Items[0].FulfilledQuantity != 1 {
		t.Fatalf("order: %+v", got)
	}

	staff.WithoutRedirects().PostJSON(path, obj{}).AssertFound()
	if got := onlyOrder(t, ctx); got.FulfillmentStatus != models.Fulfilled {
		t.Fatalf("status is %s", got.FulfillmentStatus)
	}
	if onHand, committed := level(t, ctx, shirt.ID); onHand != 2 || committed != 0 {
		t.Fatalf("%d on hand, %d committed", onHand, committed)
	}

	staff.PostJSON(path, obj{}).AssertInvalid("quantities")
}

func TestRefundsReturnMoneyAndStock(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, shirt := paidOrder(t, client, 5, 3)
	item := strconv.FormatInt(order.Items[0].ID, 10)
	path := "/admin/orders/" + strconv.FormatInt(order.ID, 10)
	manager := signIn(client, models.RoleManager)

	manager.WithoutRedirects().PostJSON(path+"/fulfillments", obj{"quantities": obj{item: 1}}).AssertFound()

	manager.PostJSON(path+"/refunds", obj{"amount": 3501}).AssertInvalidMessage("amount", "You can refund up to 35.00 USD.")
	manager.PostJSON(path+"/refunds", obj{"amount": 100, "restock": obj{item: 4}}).AssertInvalid("restock")

	// Two units were never sent and one comes back. A repeated click counts once...
	refund := obj{"key": "click-1", "amount": 3000, "restock": obj{item: 3}}
	manager.WithoutRedirects().PostJSON(path+"/refunds", refund).AssertFound()
	manager.WithoutRedirects().PostJSON(path+"/refunds", refund).AssertFound()

	got := onlyOrder(t, ctx)
	if got.RefundedTotal != 3000 || got.PaymentStatus != models.PaymentPartiallyRefunded || got.FulfillmentStatus != models.Fulfilled {
		t.Fatalf("order: %+v", got)
	}
	if onHand, committed := level(t, ctx, shirt.ID); onHand != 5 || committed != 0 {
		t.Fatalf("%d on hand, %d committed", onHand, committed)
	}

	manager.WithoutRedirects().PostJSON(path+"/refunds", obj{"amount": 500}).AssertFound()
	if got := onlyOrder(t, ctx); got.PaymentStatus != models.PaymentRefunded {
		t.Fatalf("status is %s", got.PaymentStatus)
	}
}

func TestStockAlwaysEqualsItsLedger(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, shirt := paidOrder(t, client, 9, 2)
	staff := signIn(client, models.RoleOwner)
	staff.WithoutRedirects().PostJSON("/admin/orders/"+strconv.FormatInt(order.ID, 10)+"/fulfillments", obj{}).AssertFound()
	staff.WithoutRedirects().PutJSON("/admin/inventory", obj{"variant_id": shirt.ID, "location_id": mainLocation(t, ctx), "on_hand": 4}).AssertFound()

	onHand, err := model.Query[models.InventoryMovement]().WhereEq("variant_id", shirt.ID).Sum[int64](ctx, "on_hand_delta")
	must(t, err)
	committed, err := model.Query[models.InventoryMovement]().WhereEq("variant_id", shirt.ID).Sum[int64](ctx, "committed_delta")
	must(t, err)

	if gotOnHand, gotCommitted := level(t, ctx, shirt.ID); gotOnHand != onHand || gotCommitted != committed || onHand != 4 {
		t.Fatalf("the level says %d/%d and the ledger %d/%d", gotOnHand, gotCommitted, onHand, committed)
	}
}

func TestStaffCancelAPaidOrder(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, shirt := paidOrder(t, client, 5, 2)
	path := "/admin/orders/" + strconv.FormatInt(order.ID, 10)
	manager := signIn(client, models.RoleManager)

	manager.WithoutRedirects().Post(path+"/cancel", nil).AssertFound()

	got := onlyOrder(t, ctx)
	if got.Status != models.OrderCanceled || got.PaymentStatus != models.PaymentRefunded || got.FulfillmentStatus != models.Unfulfilled ||
		got.RefundedTotal != 2500 || got.CanceledAt == nil {
		t.Fatalf("order: %+v", got)
	}
	if onHand, committed := level(t, ctx, shirt.ID); onHand != 5 || committed != 0 {
		t.Fatalf("%d on hand, %d committed", onHand, committed)
	}
	client.AssertDatabaseHas("refund_items", db.Values{"order_item_id": got.Items[0].ID, "quantity": 2})

	manager.PostJSON(path+"/fulfillments", obj{}).AssertInvalid("order")
	manager.Post(path+"/cancel", nil).AssertInvalid("order")
}

func TestAnOrderThatWasPartlySentIsNotCanceled(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, _ := paidOrder(t, client, 5, 2)
	item := strconv.FormatInt(order.Items[0].ID, 10)
	path := "/admin/orders/" + strconv.FormatInt(order.ID, 10)
	manager := signIn(client, models.RoleManager)

	manager.WithoutRedirects().PostJSON(path+"/fulfillments", obj{"quantities": obj{item: 1}, "service": "Express"}).AssertFound()
	manager.Post(path+"/cancel", nil).AssertInvalid("order")
	if got := onlyOrder(t, ctx); got.Status != models.OrderOpen {
		t.Fatalf("status is %s", got.Status)
	}

	parcel, err := model.Query[models.Fulfillment]().With("items").First(ctx)
	must(t, err)
	if parcel.Service != "Express" || parcel.UserID == nil || parcel.LocationID == nil || len(parcel.Items) != 1 || parcel.Items[0].Quantity != 1 {
		t.Fatalf("parcel: %+v", parcel)
	}

	manager.WithoutRedirects().PostJSON(path+"/fulfillments", obj{}).AssertFound()
	if got := onlyOrder(t, ctx); got.Status != models.OrderCompleted {
		t.Fatalf("status is %s", got.Status)
	}
}

func TestRefundingEverythingThatWasNotSentCancelsTheOrder(t *testing.T) {
	client := tests.New(t)
	order, _ := paidOrder(t, client, 5, 2)
	refund := obj{"amount": 2500, "restock": obj{strconv.FormatInt(order.Items[0].ID, 10): 2}}
	signIn(client, models.RoleManager).WithoutRedirects().PostJSON("/admin/orders/"+strconv.FormatInt(order.ID, 10)+"/refunds", refund).AssertFound()

	if got := onlyOrder(t, client.Context()); got.Status != models.OrderCanceled || got.FulfillmentStatus != models.Unfulfilled {
		t.Fatalf("order: %+v", got)
	}
}
