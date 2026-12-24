package seeders

import (
	"context"
	"errors"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

var All = []laravel.Seeder{
	{Name: "demo", Run: demo},
}

type product struct {
	title, image, description, collection string
	options                               []string
	variants                              []catalog.Variant
	stock                                 int64
}

func variant(sku string, price int64, values ...string) catalog.Variant {
	if values == nil {
		values = []string{}
	}

	return catalog.Variant{SKU: sku, Price: price, OptionValues: values, TrackInventory: true, RequiresShipping: true, Taxable: true}
}

var products = []product{
	{"Stoneware mug", "mug", "<p>Holds 12 ounces and survives the dishwasher.</p>", "Kitchen", nil, []catalog.Variant{variant("MUG", 1800)}, 24},
	{"Everyday tee", "tee", "<p>Heavy cotton that keeps its shape.</p>", "Clothing", []string{"Size"}, []catalog.Variant{
		variant("TEE-S", 2800, "Small"), variant("TEE-M", 2800, "Medium"), variant("TEE-L", 2800, "Large"), variant("TEE-XL", 3000, "Extra large"),
	}, 12},
	{"Market tote", "tote", "<p>Carries a week of groceries.</p>", "Clothing", nil, []catalog.Variant{variant("TOTE", 2200)}, 3},
	{"Dot grid notebook", "notebook", "<p>160 pages that lie flat.</p>", "Desk", nil, []catalog.Variant{variant("NOTE", 1400)}, 40},
	{"Cedar candle", "candle", "<p>Burns for about 45 hours.</p>", "Home", nil, []catalog.Variant{variant("CANDLE", 2400)}, 0},
	{"Lakeshore poster", "poster", "<p>Printed on thick matte paper.</p>", "Home", []string{"Size"}, []catalog.Variant{
		variant("POSTER-12", 2600, "12 x 16"), variant("POSTER-18", 3600, "18 x 24"),
	}, 9},
}

// demo fills a new installation with things to click on. Its password is
// public, so it refuses to run in production.
func demo(ctx context.Context) error {
	if store.From(ctx).Production {
		return errors.New("the demo store is only for trying Slate out, not for production")
	}

	password, err := hash.Make(ctx, "password")
	if err != nil {
		return err
	}

	owner := models.User{Name: "Demo Owner", Email: "owner@example.com", Role: models.RoleOwner, Password: password}
	if err := model.Create(ctx, &owner); err != nil {
		return err
	}

	location, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").First(ctx)
	if err != nil {
		return err
	}

	for _, p := range products {
		if err := add(ctx, p, location.ID); err != nil {
			return fmt.Errorf("%s: %w", p.title, err)
		}
	}

	for _, rate := range []models.ShippingRate{
		{Name: "Standard", Amount: 600, Active: true},
		{Name: "Free over 75", MinimumSubtotal: 7500, Active: true},
	} {
		if err := model.Create(ctx, &rate); err != nil {
			return err
		}
	}

	if err := model.Create(ctx, &models.TaxRate{Name: "Sales tax", Country: "US", Region: "MI", RatePPM: 60_000}); err != nil {
		return err
	}

	welcome := models.Discount{Title: "Welcome discount", Kind: models.DiscountPercentage, Value: 1000, Active: true}
	if _, err := checkout.SaveDiscount(ctx, welcome, []string{"WELCOME10"}); err != nil {
		return err
	}

	return module.From(ctx).Configure(ctx, "test_payments", true, nil)
}

func add(ctx context.Context, p product, locationID int64) error {
	collection, err := catalog.Collection(ctx, p.collection)
	if err != nil {
		return err
	}

	saved, err := catalog.Save(ctx, catalog.Product{
		Title: p.title, Description: p.description, Status: models.ProductActive, Vendor: "Slate Goods", Options: p.options,
		Media: []catalog.Medium{{URL: "/demo/" + p.image + ".svg", Alt: p.title}}, Variants: p.variants, CollectionIDs: []int64{collection.ID},
	})
	if err != nil {
		return err
	}

	ids, err := models.Kept[models.Variant]().WhereEq("product_id", saved.ID).Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}

	for _, id := range ids {
		if err := inventory.SetOnHand(ctx, p.stock, inventory.Movement{VariantID: id, LocationID: locationID, Key: fmt.Sprintf("demo:%d", id)}); err != nil {
			return err
		}
	}

	return nil
}
