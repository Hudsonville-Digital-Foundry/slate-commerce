package feature_test

import (
	"testing"

	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func TestDeletedProductsKeepTheirHistory(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, shirt := paidOrder(t, client, 5, 2)
	manager := signIn(client, models.RoleManager)
	product := "/admin/products/" + text(shirt.ProductID)

	manager.Delete(product).AssertInvalid("variants")
	manager.WithoutRedirects().PostJSON("/admin/orders/"+text(order.ID)+"/fulfillments", obj{}).AssertFound()
	other := newCart(t, client, shirt.ID, 1)
	manager.WithoutRedirects().Delete(product).AssertFound()

	client.GetJSON("/api/storefront/products/shirt").AssertNotFound()
	client.GetJSON("/api/storefront/products").AssertJSONCount("data", 0)
	client.GetJSON("/api/storefront/carts/"+other).AssertJSONCount("lines", 0)
	manager.Get(product).AssertNotFound()
	manager.Get("/admin/inventory").AssertPropCount("variants.data", 0)
	withKey(t, client, "read_inventory").GetJSON("/api/admin/inventory").AssertJSONCount("data", 0)

	// The order still says which product it was, and the ledger is complete...
	if item := onlyOrder(t, ctx).Items[0]; item.VariantID == nil || *item.VariantID != shirt.ID || *item.ProductID != shirt.ProductID {
		t.Fatalf("item: %+v", item)
	}
	kinds, err := model.Query[models.InventoryMovement]().WhereEq("variant_id", shirt.ID).OrderBy("id").Pluck[string](ctx, "kind")
	must(t, err)
	if len(kinds) != 3 || kinds[0] != models.MovementCounted || kinds[1] != models.MovementReserved || kinds[2] != models.MovementSent {
		t.Fatalf("kinds: %v", kinds)
	}

	// A new product can take its address and its SKU...
	again, err := catalog.Save(ctx, catalog.Product{Title: "Shirt", Status: models.ProductActive, Variants: []catalog.Variant{{SKU: "shirt", Price: 900}}})
	must(t, err)
	if again.Handle != "shirt" {
		t.Fatalf("handle: %s", again.Handle)
	}
	client.GetJSON("/api/storefront/products/shirt").AssertJSONPath("price_min", 900)
}

func TestWhatComesBackToADeletedLocationIsNotLost(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, shirt := paidOrder(t, client, 2, 2)
	old := mainLocation(t, ctx)
	shop := models.Location{Name: "Shop", SellsOnline: true, Position: 1}
	must(t, model.Create(ctx, &shop))
	owner := signIn(client, models.RoleOwner)
	path := "/admin/orders/" + text(order.ID)

	owner.Delete("/admin/settings/locations/" + text(old)).AssertInvalid("location")
	owner.WithoutRedirects().PostJSON(path+"/fulfillments", obj{}).AssertFound()
	owner.WithoutRedirects().Delete("/admin/settings/locations/" + text(old)).AssertFound()
	owner.WithoutRedirects().PostJSON(path+"/refunds", obj{"amount": 1000, "restock": obj{text(order.Items[0].ID): 1}}).AssertFound()

	level, err := model.Query[models.InventoryLevel]().WhereEq("variant_id", shirt.ID).WhereEq("location_id", shop.ID).First(ctx)
	must(t, err)
	if level.OnHand != 1 {
		t.Fatalf("level: %+v", level)
	}

	back, err := model.Query[models.InventoryMovement]().WhereEq("kind", models.MovementReturned).First(ctx)
	must(t, err)
	if back.OrderID == nil || *back.OrderID != order.ID || back.RefundID == nil || back.UserID == nil {
		t.Fatalf("movement: %+v", back)
	}
}
