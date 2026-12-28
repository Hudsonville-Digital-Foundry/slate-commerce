package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createCatalogTables(ctx context.Context) error {
	err := schema.Create(ctx, "products", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
		table.String("handle").Unique()
		table.Text("description").Default("")
		table.String("status").Default("draft")
		table.String("vendor").Default("")
		table.String("product_type").Default("")
		table.JSONB("tags").Default("[]")
		table.JSONB("options").Default("[]")
		table.JSONB("metafields").Default("{}")
		table.String("seo_title").Default("")
		table.Text("seo_description").Default("")
		table.Timestamps()
		table.Index("status", "id")
		table.Check("products_status_check", "status in ('draft', 'active', 'archived')")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "product_images", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("product_id").Constrained().CascadeOnDelete()
		table.Text("url")
		table.Text("alt").Default("")
		table.Integer("position").Default(0)
		table.Timestamps()
		table.Index("product_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "variants", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("product_id").Constrained().CascadeOnDelete()
		table.String("title")
		table.String("sku").Default("").Index()
		table.String("barcode").Default("")
		table.BigInteger("price")
		table.BigInteger("compare_at_price").Nullable()
		table.JSONB("option_values").Default("[]")
		table.Integer("position").Default(0)
		table.Boolean("track_inventory").Default(true)
		table.Boolean("requires_shipping").Default(true)
		table.Boolean("taxable").Default(true)
		table.Timestamps()
		table.Index("product_id")
		table.Check("variants_price_check", "price >= 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "collections", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
		table.String("handle").Unique()
		table.Text("description").Default("")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "collection_product", func(table *schema.Blueprint) {
		table.ForeignID("collection_id").Constrained().CascadeOnDelete()
		table.ForeignID("product_id").Constrained().CascadeOnDelete()
		table.Primary("collection_id", "product_id")
		table.Index("product_id")
	})
}

func createInventoryTables(ctx context.Context) error {
	err := schema.Create(ctx, "locations", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Boolean("sells_online").Default(true)
		table.Integer("position").Default(0)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	// Stock always has a place to go, so every store starts with one location...
	_, err = db.Exec(ctx, "insert into locations (name, created_at, updated_at) values ('Main location', now(), now())")
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "inventory_levels", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("variant_id").Constrained().CascadeOnDelete()
		table.ForeignID("location_id").Constrained().CascadeOnDelete()
		// On hand may go below zero, because a shop can sell an item in person that Slate thought was gone...
		table.BigInteger("on_hand").Default(0)
		table.BigInteger("committed").Default(0)
		table.Timestamps()
		table.Unique("variant_id", "location_id")
		table.Check("inventory_levels_committed_check", "committed >= 0")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "inventory_movements", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("variant_id").Constrained().CascadeOnDelete()
		table.ForeignID("location_id").Constrained().CascadeOnDelete()
		table.BigInteger("on_hand_delta").Default(0)
		table.BigInteger("committed_delta").Default(0)
		table.String("reason")
		table.String("source").Default("slate")
		table.String("key").Unique()
		table.Timestamp("created_at").UseCurrent()
		table.Index("variant_id", "id")
	})
}

func addImageToVariantsTable(ctx context.Context) error {
	return schema.Alter(ctx, "variants", func(table *schema.Blueprint) {
		table.ForeignID("image_id").Nullable().References("product_images").NullOnDelete()
		table.Index("image_id")
	})
}

func addWeights(ctx context.Context) error {
	err := schema.Alter(ctx, "variants", func(table *schema.Blueprint) {
		table.BigInteger("weight_grams").Default(0)
		table.Check("variants_weight_check", "weight_grams >= 0")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "order_items", func(table *schema.Blueprint) {
		table.BigInteger("weight_grams").Default(0)
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "shipping_rates", func(table *schema.Blueprint) {
		table.BigInteger("minimum_weight_grams").Default(0)
		table.BigInteger("maximum_weight_grams").Nullable()
	})
}

func addRegionsToShippingRates(ctx context.Context) error {
	return schema.Alter(ctx, "shipping_rates", func(table *schema.Blueprint) {
		table.JSONB("regions").Default("[]")
	})
}

func addExcludedRegionsToShippingRates(ctx context.Context) error {
	return schema.Alter(ctx, "shipping_rates", func(table *schema.Blueprint) {
		table.JSONB("excluded_regions").Default("[]")
	})
}

func createDownloadTables(ctx context.Context) error {
	err := schema.Create(ctx, "downloads", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("variant_id").Nullable().Constrained().NullOnDelete()
		table.String("name")
		table.Text("path").Default("").Index()
		table.BigInteger("size").Default(0)
		table.Text("source").Default("")
		table.Integer("position").Default(0)
		table.Timestamps()
		table.Index("variant_id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "order_item_downloads", func(table *schema.Blueprint) {
		table.ForeignID("order_item_id").Constrained().CascadeOnDelete()
		table.ForeignID("download_id").Constrained().CascadeOnDelete()
		table.Primary("order_item_id", "download_id")
		table.Index("download_id")
	})
}
