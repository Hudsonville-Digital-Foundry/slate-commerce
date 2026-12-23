package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createVideosTable(ctx context.Context) error {
	err := schema.Create(ctx, "videos", func(table *schema.Blueprint) {
		table.ID()
		table.String("path").Default("")
		table.String("disk").Default("")
		table.String("original").Default("")
		table.Text("source").Default("")
		table.String("provider").Default("")
		table.String("external_id").Default("")
		table.String("key").Default("")
		table.JSONB("sizes").Default("[]")
		table.Double("seconds").Default(0)
		table.ForeignID("poster_id").Nullable().References("stored_images").NullOnDelete()
		table.Timestamp("used_at")
		table.Timestamps()
		table.Index("path")
		table.Index("source")
		table.Index("provider", "external_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "conversions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("video_id").Nullable().Unique().Constrained().CascadeOnDelete()
		table.ForeignID("stored_image_id").Nullable().Unique().Constrained().CascadeOnDelete()
		table.String("status")
		table.Integer("progress").Default(0)
		table.Text("problem").Default("")
		table.Integer("attempts").Default(0)
		table.Timestamp("seen_at").Nullable()
		table.Timestamps()
		table.Index("status")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "product_images", func(table *schema.Blueprint) {
		table.ForeignID("video_id").Nullable().Constrained().RestrictOnDelete()
		table.Boolean("loops").Default(false)
		table.Index("video_id")
	})
}
