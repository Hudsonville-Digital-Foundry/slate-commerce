package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTCGplayerTables(ctx context.Context) error {
	err := schema.Create(ctx, "tcgplayer_settings", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("store_id").Default(1).Unique().Constrained().RestrictOnDelete()
		table.BigInteger("keep").Default(1)
		table.BigInteger("most").Default(0)
		table.Integer("percent").Default(100)
		table.BigInteger("minimum_price").Default(0)
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "tcgplayer_files", func(table *schema.Blueprint) {
		table.ID()
		belongsToStore(table)
		table.String("status")
		table.String("filename").Default("")
		table.JSONB("header").Default("[]")
		table.BigInteger("unknown").Default(0)
		table.JSONB("oversold").Default("[]")
		table.TimestampTZ("downloaded_at").Nullable()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.TimestampsTZ()
		table.Index("user_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "tcgplayer_listings", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("store_id").Default(1).Constrained().RestrictOnDelete()
		table.ForeignID("variant_id").Constrained().RestrictOnDelete()
		table.String("sku")
		table.BigInteger("quantity").Default(0)
		table.BigInteger("price").Nullable()
		table.BigInteger("seen").Nullable()
		table.BigInteger("missing").Default(0)
		table.BigInteger("change").Default(0)
		table.BigInteger("new_price").Nullable()
		table.JSONB("row").Default("{}")
		table.TimestampsTZ()
		table.Unique("store_id", "variant_id")
		table.Unique("store_id", "sku")
		table.Index("variant_id")
	})
	if err != nil {
		return err
	}

	return run(ctx, "create unique index tcgplayer_files_open_unique on tcgplayer_files (store_id) where status in ('review', 'ready')")
}
