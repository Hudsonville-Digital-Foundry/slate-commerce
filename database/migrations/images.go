package migrations

import (
	"context"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// Images used to be stored with the store's full address, which broke them
// when that address changed.
func shortenProductImageAddresses(ctx context.Context) error {
	_, host, _ := strings.Cut(config.From(ctx).App.URL, "://")

	// An upload through a proxy that Slate didn't trust was stored with http.
	for _, own := range []string{"https://" + host, "http://" + host} {
		_, err := db.Exec(ctx, "update product_images set url = substr(url, length(?) + 1) where starts_with(url, ?)", own, own+"/")
		if err != nil {
			return err
		}
	}

	return nil
}

func createStoredImagesTable(ctx context.Context) error {
	err := schema.Create(ctx, "stored_images", func(table *schema.Blueprint) {
		table.ID()
		table.String("path").Unique()
		table.String("disk")
		table.Integer("width").Default(0)
		table.Integer("height").Default(0)
		table.JSONB("widths").Default("[]")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "product_images", func(table *schema.Blueprint) {
		table.ForeignID("stored_image_id").Nullable().Constrained().NullOnDelete()
		table.Index("stored_image_id")
	})
}

func addCleanedToStoredImagesTable(ctx context.Context) error {
	return schema.Alter(ctx, "stored_images", func(table *schema.Blueprint) {
		table.Boolean("cleaned").Default(false)
	})
}
