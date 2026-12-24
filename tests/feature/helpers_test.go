package feature_test

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

type obj = map[string]any

func must(t testing.TB, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// sell adds an active product with one variant and some stock.
func sell(t testing.TB, ctx context.Context, title string, price, stock int64) models.Variant {
	t.Helper()

	product, err := catalog.Save(ctx, catalog.Product{
		Title: title, Status: models.ProductActive,
		Variants: []catalog.Variant{{SKU: catalog.Handle(title), Price: price, TrackInventory: true, RequiresShipping: true, Taxable: true}},
	})
	must(t, err)

	variant, err := model.Query[models.Variant]().WhereEq("product_id", product.ID).First(ctx)
	must(t, err)
	must(t, inventory.SetOnHand(ctx, stock, inventory.Movement{
		VariantID: variant.ID, LocationID: mainLocation(t, ctx), Key: fmt.Sprintf("test:%d", variant.ID),
	}))

	return variant
}

func mainLocation(t testing.TB, ctx context.Context) int64 {
	t.Helper()

	location, err := model.Query[models.Location]().OrderBy("id").First(ctx)
	must(t, err)

	return location.ID
}

func level(t testing.TB, ctx context.Context, variantID int64) (onHand, committed int64) {
	t.Helper()

	found, err := model.Query[models.InventoryLevel]().WhereEq("variant_id", variantID).First(ctx)
	must(t, err)

	return found.OnHand, found.Committed
}

func enable(t testing.TB, ctx context.Context, id string, settings module.Settings) {
	t.Helper()
	must(t, module.From(ctx).Configure(ctx, id, true, settings))
}

// newCart fills a cart through the storefront API and returns its token.
func newCart(t testing.TB, client *laraveltest.Client, variantID, quantity int64) string {
	t.Helper()

	token := client.PostJSON("/api/storefront/carts", obj{}).AssertCreated().JSON[obj]()["token"].(string)
	client.PostJSON("/api/storefront/carts/"+token+"/items", obj{"variant_id": variantID, "quantity": quantity}).AssertOK()

	return token
}

func checkoutForm(total int64) obj {
	return obj{
		"email": "shopper@example.com", "provider": "test_payments", "expected_total": total,
		"address": obj{
			"first_name": "Robin", "last_name": "Vale", "address1": "1 Main St", "city": "Hudsonville",
			"region": "MI", "postal_code": "49426", "country": "US",
		},
	}
}

func flatRate(t testing.TB, ctx context.Context, amount int64) {
	t.Helper()
	must(t, model.Create(ctx, &models.ShippingRate{Name: "Standard", Amount: amount, Active: true}))
}

func onlyOrder(t testing.TB, ctx context.Context) models.Order {
	t.Helper()

	order, err := model.Query[models.Order]().OrderByDesc("id").First(ctx)
	must(t, err)
	must(t, model.Load(ctx, &order, "items"))

	return order
}

func signIn(client *laraveltest.Client, role string) *laraveltest.Client {
	user := client.Create(factories.User, func(u *models.User) { u.Role = role })

	return client.ActingAs(&user)
}

func text(id int64) string { return strconv.FormatInt(id, 10) }

func addDiscount(ctx context.Context, discount models.Discount, codes ...string) error {
	_, err := checkout.SaveDiscount(ctx, discount, codes)

	return err
}
