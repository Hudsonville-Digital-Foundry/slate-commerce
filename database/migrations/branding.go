package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createBrandingTables(ctx context.Context) error {
	err := schema.Create(ctx, "brand_files", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("store_id").Default(1).Constrained().CascadeOnDelete()
		table.String("name")
		table.String("kind")
		table.Boolean("variable").Default(false)
		table.Binary("contents")
		table.TimestampsTZ()

		table.Unique("store_id", "name")
		table.Index("name")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "brandings", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("store_id").Default(1).Unique().Constrained().CascadeOnDelete()
		for _, file := range []string{"logo_id", "icon_id", "heading_font_id", "body_font_id"} {
			table.ForeignID(file).Nullable().Index().References("brand_files").NullOnDelete()
		}
		for _, color := range []string{"page_color", "text_color", "button_color", "header_color"} {
			table.String(color).Default("")
		}
		table.String("corners").Default("soft")
		table.Boolean("credits_slate").Default(true)
		table.TimestampsTZ()
	})
}
