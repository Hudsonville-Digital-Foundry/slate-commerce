package feature_test

import (
	"context"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/apikeys"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// sellMugs adds a product with a red and a blue variant, of which only the
// blue one has an image of its own.
func sellMugs(t testing.TB, ctx context.Context) (red, blue models.Variant) {
	t.Helper()

	product, err := catalog.Save(ctx, catalog.Product{
		Title: "Mug", Status: models.ProductActive, Options: []string{"Color"},
		Images: []catalog.Image{{URL: "/storage/red.jpg"}, {URL: "/storage/blue.jpg", Alt: "A blue mug"}},
		Variants: []catalog.Variant{
			{SKU: "RED", Price: 1000, OptionValues: []string{"Red"}, RequiresShipping: true, WeightGrams: 400},
			{SKU: "BLUE", Price: 1000, OptionValues: []string{"Blue"}, RequiresShipping: true, WeightGrams: 600, ImageURL: "/storage/blue.jpg"},
		},
	})
	must(t, err)

	variants, err := model.Query[models.Variant]().WhereEq("product_id", product.ID).OrderBy("position").Get(ctx)
	must(t, err)

	return variants[0], variants[1]
}

func TestVariantsShowTheirOwnImage(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	_, blue := sellMugs(t, ctx)
	const address = "http://localhost:8000/storage/blue.jpg"

	client.GetJSON("/api/storefront/products/mug").
		AssertJSONPath("variants.0.image", nil).
		AssertJSONPath("variants.1.image.url", address).
		AssertJSONPath("variants.1.image.alt", "A blue mug").
		AssertJSONPath("variants.1.weight_grams", 600)
	client.GetJSON("/api/storefront/carts/"+newCart(t, client, blue.ID, 1)).AssertJSONPath("lines.0.image_url", address)

	enable(t, ctx, "google_feed", nil)
	client.Get("/feeds/google.xml").AssertOK().AssertSee("<g:image_link>" + address + "</g:image_link>").
		AssertSee("<g:additional_image_link>http://localhost:8000/storage/red.jpg</g:additional_image_link>").
		AssertSee("<g:shipping_weight>600 g</g:shipping_weight>")
}

func TestAVariantCanOnlyShowAnImageOfItsProduct(t *testing.T) {
	client := tests.New(t)
	_, blue := sellMugs(t, client.Context())
	writer := withKey(t, client, apikeys.WriteProducts)
	product := func(image string, weight int) obj {
		return obj{"title": "Mug", "images": list{obj{"url": "/storage/red.jpg"}}, "variants": list{obj{"id": blue.ID, "price": 1000, "image_url": image, "weight_grams": weight}}}
	}
	path := "/api/admin/products/" + text(blue.ProductID)

	writer.PutJSON(path, product("/storage/blue.jpg", 0)).AssertInvalid("variants.0.image_url")
	writer.PutJSON(path, product("", -1)).AssertInvalid("variants.0.weight_grams")
	writer.PutJSON(path, product("/storage/red.jpg", 5)).AssertOK()
	client.AssertDatabaseMissing("variants", db.Values{"id": blue.ID, "image_id": nil})

	// The API answers with full addresses, so those work too...
	writer.PutJSON(path, product("", 5)).AssertOK()
	writer.PutJSON(path, product("http://localhost:8000/storage/red.jpg", 5)).AssertOK()
	client.AssertDatabaseMissing("variants", db.Values{"id": blue.ID, "image_id": nil})
}

func TestDeliveryRatesDependOnWeight(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	red, blue := sellMugs(t, ctx)
	must(t, model.Create(ctx, &models.ShippingRate{Name: "Letter", Amount: 200, Active: true, MaximumWeightGrams: new(int64(500))}))
	must(t, model.Create(ctx, &models.ShippingRate{Name: "Parcel", Amount: 900, Active: true, MinimumWeightGrams: 501}))

	offered := func(variant models.Variant, quantity int64) string {
		quote := client.PostJSON("/api/storefront/carts/"+newCart(t, client, variant.ID, quantity)+"/quote", obj{"address": obj{"country": "US"}}).AssertOK().JSON[obj]()
		rates := quote["shipping_rates"].([]any)
		if len(rates) != 1 {
			t.Fatalf("rates: %+v", rates)
		}

		return rates[0].(obj)["name"].(string)
	}

	if got := []string{offered(red, 1), offered(red, 2), offered(blue, 1)}; got[0] != "Letter" || got[1] != "Parcel" || got[2] != "Parcel" {
		t.Fatalf("offered: %v", got)
	}

	manager := signIn(client, models.RoleManager)
	manager.PostJSON("/admin/settings/shipping-rates", obj{"name": "Odd", "minimum_weight_grams": 10, "maximum_weight_grams": 5}).AssertInvalid("maximum_weight_grams")
	manager.WithoutRedirects().PostJSON("/admin/settings/shipping-rates", obj{"name": "Pallet", "minimum_weight_grams": 9000}).AssertFound()
	client.AssertDatabaseHas("shipping_rates", db.Values{"name": "Pallet", "minimum_weight_grams": 9000, "maximum_weight_grams": nil})
}
