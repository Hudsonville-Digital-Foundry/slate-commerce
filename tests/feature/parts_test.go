package feature_test

import (
	"context"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func wantLevel(t testing.TB, ctx context.Context, variantID, onHand, committed int64) {
	t.Helper()

	if gotOnHand, gotCommitted := level(t, ctx, variantID); gotOnHand != onHand || gotCommitted != committed {
		t.Fatalf("%d on hand and %d committed, not %d and %d", gotOnHand, gotCommitted, onHand, committed)
	}
}

// usesPart is a ticket that takes some of a variant from stock.
func usesPart(t testing.TB, ctx context.Context, customerID, variantID, quantity int64) obj {
	form := ticket(t, ctx, customerID)
	form["items"] = []obj{
		{"kind": "labor", "title": "Labor", "quantity": 1, "price": 5000},
		{"kind": "part", "variant_id": variantID, "title": "Disc drive", "quantity": quantity, "price": 1500},
	}

	return form
}

func TestARepairTakesItsPartsFromStock(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "repairs", nil)
	drive := sell(t, ctx, "Disc drive", 1500, 5)
	staff := signIn(client, models.RoleFulfillment)
	form := usesPart(t, ctx, person(t, ctx, "sam@example.com").ID, drive.ID, 2)

	staff.WithoutRedirects().PostJSON("/admin/repairs", form).AssertFound()
	repair := theRepair(t, ctx)
	path := "/admin/repairs/" + text(repair.ID)
	status := func(to string) {
		t.Helper()
		staff.WithoutRedirects().PutJSON(path+"/status", obj{"status": to}).AssertFound()
	}

	status("estimated")
	wantLevel(t, ctx, drive.ID, 5, 0)

	client.WithoutRedirects().PostJSON("/repairs/"+repair.Token+"/answer", obj{"approved": true, "total": 8000}).AssertFound()
	wantLevel(t, ctx, drive.ID, 5, 2)
	status("waiting_for_parts")
	wantLevel(t, ctx, drive.ID, 5, 2)

	// The lines are written again on every save, and only the difference counts...
	form["items"].([]obj)[1]["quantity"] = 3
	for range 2 {
		staff.WithoutRedirects().PutJSON(path, form).AssertFound()
	}
	wantLevel(t, ctx, drive.ID, 5, 3)

	status("ready")
	wantLevel(t, ctx, drive.ID, 2, 0)
	status("picked_up")
	wantLevel(t, ctx, drive.ID, 2, 0)
	status("canceled")
	wantLevel(t, ctx, drive.ID, 5, 0)

	form["items"].([]obj)[1]["variant_id"] = 999
	status("received")
	staff.PutJSON(path, form).AssertInvalid("items.1.title")
}

func TestARepairThatMovesHoldsPartsAtItsNewLocation(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "repairs", nil)
	drive := sell(t, ctx, "Disc drive", 1500, 5)
	other := models.Location{Name: "Annex"}
	must(t, model.Create(ctx, &other))
	staff := signIn(client, models.RoleFulfillment)
	form := usesPart(t, ctx, person(t, ctx, "sam@example.com").ID, drive.ID, 1)

	staff.WithoutRedirects().PostJSON("/admin/repairs", form).AssertFound()
	path := "/admin/repairs/" + text(theRepair(t, ctx).ID)
	staff.WithoutRedirects().PutJSON(path+"/status", obj{"status": "working"}).AssertFound()
	wantLevel(t, ctx, drive.ID, 5, 1)

	form["location_id"] = other.ID
	staff.WithoutRedirects().PutJSON(path, form).AssertFound()
	client.AssertDatabaseHas("inventory_levels", db.Values{"variant_id": drive.ID, "location_id": mainLocation(t, ctx), "committed": 0})
	client.AssertDatabaseHas("inventory_levels", db.Values{"variant_id": drive.ID, "location_id": other.ID, "committed": 1})
	staff.Get(path).AssertProp("supplies.0.missing", 1)
}

func TestPartsThatRepairsWaitForAreOrderedAndReceived(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "repairs", nil)
	sam := person(t, ctx, "sam@example.com")
	drive := sell(t, ctx, "Disc drive", 1500, 1)
	staff := signIn(client, models.RoleFulfillment)

	var paths []string
	for range 2 {
		staff.WithoutRedirects().PostJSON("/admin/repairs", usesPart(t, ctx, sam.ID, drive.ID, 1)).AssertFound()
		repair, err := model.Query[models.Repair]().OrderByDesc("id").First(ctx)
		must(t, err)
		paths = append(paths, "/admin/repairs/"+text(repair.ID))
		staff.WithoutRedirects().PutJSON(paths[len(paths)-1]+"/status", obj{"status": "waiting_for_parts"}).AssertFound()
	}

	// The older repair gets the one that is there...
	first, err := model.Query[models.Repair]().OrderBy("id").First(ctx)
	must(t, err)
	staff.Get(paths[0]).AssertProp("supplies.0.missing", 0)
	staff.Get(paths[1]).AssertProp("supplies.0.missing", 1).AssertProp("supplies.0.on_order", 0)
	staff.Get("/admin/repairs").AssertProp("supplied", []any{first.ID})

	staff.Get("/admin/parts/orders/create").AssertOK().AssertInertia("Admin/Parts/NewOrder").
		AssertProp("needs.0.variant_id", drive.ID).AssertProp("needs.0.quantity", 1)

	order := obj{"key": "click", "location_id": mainLocation(t, ctx), "items": []obj{{"variant_id": drive.ID, "quantity": 3, "cost": 700}}}
	staff.PostJSON("/admin/parts/orders", obj{"location_id": mainLocation(t, ctx)}).AssertInvalid("items")
	for range 2 {
		staff.WithoutRedirects().PostJSON("/admin/parts/orders", order).AssertFound()
	}
	client.AssertDatabaseCount("part_orders", 1)
	placed, err := model.Query[models.PartOrder]().With("items").First(ctx)
	must(t, err)
	path, item := "/admin/parts/orders/"+text(placed.ID), placed.Items[0].ID

	staff.Get(paths[1]).AssertProp("supplies.0.on_order", 3)
	staff.Get("/admin/parts/orders/create").AssertProp("needs", []any{})

	staff.PostJSON(path+"/receipts", obj{"items": []obj{}}).AssertInvalid("items")
	for range 2 {
		staff.WithoutRedirects().PostJSON(path+"/receipts", obj{"key": "box", "items": []obj{{"id": item, "quantity": 1}}}).AssertFound()
	}
	wantLevel(t, ctx, drive.ID, 2, 2)
	staff.Get(paths[1]).AssertProp("supplies.0.missing", 0)
	staff.Get(path).AssertOK().AssertProp("order.status", "ordered").AssertProp("order.items.0.received_quantity", 1)
	client.AssertDatabaseHas("parts", db.Values{"variant_id": drive.ID, "cost": 700})

	for range 2 {
		staff.WithoutRedirects().PostJSON(path+"/receipts", obj{"key": "rest", "items": []obj{{"id": item, "quantity": 2}}}).AssertFound()
	}
	wantLevel(t, ctx, drive.ID, 4, 2)
	staff.Get(path).AssertProp("order.status", "received")
	staff.PostJSON(path+"/receipts", obj{"key": "more", "items": []obj{{"id": item, "quantity": 2}}}).AssertInvalid("items")
	staff.Get("/admin/parts/orders").AssertOK().AssertProp("orders.total", 1)
}

func TestPartsAreReorderedBeforeTheyRunOut(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "repairs", nil)
	manager := signIn(client, models.RoleManager)

	manager.WithoutRedirects().PostJSON("/admin/suppliers", obj{"name": "Parts Depot"}).AssertFound()
	manager.PostJSON("/admin/suppliers", obj{"name": "Parts Depot"}).AssertInvalid("name")
	supplier, err := model.Query[models.Supplier]().First(ctx)
	must(t, err)

	form := obj{"title": "Joystick", "sku": "JOY-1", "price": 900, "supplier_id": supplier.ID, "supplier_sku": "X9", "cost": 250, "reorder_level": 2, "reorder_quantity": 10}
	manager.PostJSON("/admin/parts", obj{"title": "Joystick", "reorder_quantity": 0}).AssertInvalid("reorder_quantity")
	manager.WithoutRedirects().PostJSON("/admin/parts", form).AssertFound()
	client.AssertDatabaseHas("products", db.Values{"title": "Joystick", "status": "draft", "product_type": models.PartType})

	part, err := model.Query[models.Part]().First(ctx)
	must(t, err)
	manager.PostJSON("/admin/parts", obj{"variant_id": part.VariantID, "reorder_quantity": 1}).AssertInvalid("variant_id")

	manager.Get("/admin/parts?search=x9").AssertOK().AssertProp("parts.total", 1).AssertProp("needed", 1)
	manager.Get("/admin/parts/orders/create").AssertProp("needs.0.quantity", 10).AssertProp("needs.0.supplier_id", supplier.ID)

	form["reorder_level"] = nil
	manager.WithoutRedirects().PutJSON("/admin/parts/"+text(part.ID), form).AssertFound()
	manager.Get("/admin/parts").AssertProp("needed", 0)

	// What never arrives isn't waited for...
	order := obj{"location_id": mainLocation(t, ctx), "items": []obj{{"variant_id": part.VariantID, "quantity": 5, "cost": 250}}}
	manager.WithoutRedirects().PostJSON("/admin/parts/orders", order).AssertFound()
	placed, err := model.Query[models.PartOrder]().First(ctx)
	must(t, err)
	must(t, model.Create(ctx, &models.Location{Name: "Annex"}))
	manager.Delete("/admin/settings/locations/" + text(placed.LocationID)).AssertInvalid("location")
	manager.WithoutRedirects().Delete("/admin/parts/orders/" + text(placed.ID)).AssertFound()
	manager.WithoutRedirects().Delete("/admin/settings/locations/" + text(placed.LocationID)).AssertFound()
	client.AssertDatabaseHas("part_orders", db.Values{"id": placed.ID, "status": models.PartsCanceled})

	manager.WithoutRedirects().Delete("/admin/parts/" + text(part.ID)).AssertFound()
	client.AssertDatabaseCount("parts", 0)
	client.AssertDatabaseCount("variants", 1)

	staff := signIn(client, models.RoleFulfillment)
	staff.PostJSON("/admin/parts", form).AssertForbidden()
	staff.Get("/admin/parts").AssertOK()
}
