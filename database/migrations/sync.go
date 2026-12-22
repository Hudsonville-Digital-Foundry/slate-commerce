package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createSyncTables(ctx context.Context) error {
	err := schema.Create(ctx, "sync_connections", func(table *schema.Blueprint) {
		table.ID()
		table.String("connector")
		table.String("name")
		table.Text("account").Default("")
		table.Text("settings")
		table.Text("secrets")
		table.Boolean("enabled").Default(false)
		table.Boolean("sends").Default(false)
		table.Boolean("creates").Default(false)
		table.Boolean("held").Default(false)
		table.Boolean("approved").Default(false)
		table.Timestamp("read_since").Nullable()
		table.Timestamp("first_read_at").Nullable()
		table.Timestamp("full_read_at").Nullable()
		table.Timestamp("last_read_at").Nullable()
		table.Timestamp("due_at").UseCurrent()
		table.Boolean("copies_orders").Default(true)
		table.Timestamp("orders_since").Nullable()
		table.Boolean("orders_behind").Default(false)
		table.Text("orders_error").Default("")
		table.Integer("failures").Default(0)
		table.Text("last_error").Default("")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "sync_rules", func(table *schema.Blueprint) {
		table.ID()
		table.String("field").Unique()
		table.String("mode")
		table.ForeignID("sync_connection_id").Nullable().Constrained().CascadeOnDelete()
		table.Timestamps()
		table.Check("sync_rules_mode_check", "mode in ('off', 'one_way', 'two_ways') and (mode = 'off' or sync_connection_id is not null)")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "sync_products", func(table *schema.Blueprint) {
		table.ID()
		table.JSONB("fields").Default("{}")
		table.JSONB("options").Default("[]")
		table.Boolean("paused").Default(false)
		table.JSONB("reseed").Default("[]")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "sync_variants", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_product_id").Constrained().CascadeOnDelete()
		table.JSONB("fields").Default("{}")
		table.JSONB("option_values").Default("[]")
		table.Timestamps()
		table.Index("sync_product_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "sync_records", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_connection_id").Constrained().CascadeOnDelete()
		table.ForeignID("sync_product_id").Constrained().CascadeOnDelete()
		table.ForeignID("sync_variant_id").Nullable().Constrained().CascadeOnDelete()
		table.String("external_id").Nullable()
		table.String("parent_id").Default("")
		table.String("stock_id").Default("")
		table.Boolean("tracked").Default(true)
		table.JSONB("seen").Default("{}")
		table.JSONB("agreed").Default("{}")
		table.JSONB("waiting").Default("[]")
		table.Boolean("missing").Default(false)
		table.Text("note").Default("")
		table.Text("error").Default("")
		table.Integer("attempts").Default(0)
		table.Timestamp("retry_at").Nullable()
		table.Timestamps()
		table.Index("sync_product_id")
		table.Unique("sync_connection_id", "sync_variant_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "sync_places", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Boolean("offered").Default(false)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "sync_locations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_connection_id").Constrained().CascadeOnDelete()
		table.String("external_id")
		table.String("name")
		table.ForeignID("sync_place_id").Nullable().Constrained().NullOnDelete()
		table.Timestamps()
		table.Unique("sync_connection_id", "external_id")
		table.Unique("sync_connection_id", "sync_place_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "sync_stocks", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_variant_id").Constrained().CascadeOnDelete()
		table.ForeignID("sync_place_id").Constrained().CascadeOnDelete()
		table.BigInteger("quantity")
		table.Timestamps()
		table.Unique("sync_variant_id", "sync_place_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "sync_levels", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_record_id").Constrained().CascadeOnDelete()
		table.ForeignID("sync_location_id").Constrained().CascadeOnDelete()
		table.BigInteger("quantity").Nullable()
		table.BigInteger("sending").Nullable()
		table.BigInteger("sent_from").Nullable()
		table.Timestamp("sent_at").Nullable()
		table.Boolean("waiting").Default(false)
		table.Text("error").Default("")
		table.Integer("attempts").Default(0)
		table.Timestamp("retry_at").Nullable()
		table.Timestamps()
		table.Unique("sync_record_id", "sync_location_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "sync_jobs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_connection_id").Constrained().CascadeOnDelete()
		table.String("kind")
		table.String("status")
		table.Integer("checked").Default(0)
		table.Integer("received").Default(0)
		table.Integer("sent").Default(0)
		table.Integer("orders").Default(0)
		table.Integer("failed").Default(0)
		table.Text("error").Default("")
		table.Timestamp("started_at")
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()
		table.Index("sync_connection_id", "id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "sync_changes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_job_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("sync_connection_id").Constrained().CascadeOnDelete()
		table.ForeignID("sync_product_id").Constrained().CascadeOnDelete()
		table.ForeignID("sync_variant_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("sync_place_id").Nullable().Constrained().NullOnDelete()
		table.String("kind")
		table.String("field").Default("")
		table.Text("before").Default("")
		table.Text("after").Default("")
		table.Text("message").Default("")
		table.Timestamp("created_at").UseCurrent().Index()
		table.Index("sync_product_id", "id")
		table.Index("sync_job_id")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "orders", func(table *schema.Blueprint) {
		table.ForeignID("sync_connection_id").Nullable().Constrained().NullOnDelete()
		table.String("origin").Default("")
		table.String("origin_place").Default("")
		table.String("external_number").Default("")
		table.Text("external_url").Default("")
		table.String("external_digest").Default("")
		table.Index("sync_connection_id")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "order_items", func(table *schema.Blueprint) {
		table.String("external_variant_id").Default("")
	})
	if err != nil {
		return err
	}

	for _, statement := range []string{
		// A point of sale keeps a return as a sale with a negative total...
		"alter table orders drop constraint orders_refunded_total_check",
		"alter table orders add constraint orders_refunded_total_check check (refunded_total between 0 and greatest(total, 0))",
		"create index order_items_unlinked_index on order_items (order_id) where variant_id is null and external_variant_id <> ''",
		"create unique index sync_connections_account_unique on sync_connections (connector, account) where account <> ''",
		"create unique index sync_records_external_unique on sync_records (sync_connection_id, (sync_variant_id is null), external_id) where external_id is not null",
		"create index sync_products_reseed_index on sync_products (id) where reseed <> '[]'",
		"create index sync_records_waiting_index on sync_records (sync_connection_id) where waiting <> '[]'",
		"create index sync_levels_waiting_index on sync_levels (sync_record_id) where waiting",
		"create index sync_variants_sku_index on sync_variants (lower(fields->>'sku'))",
		"create index sync_variants_barcode_index on sync_variants (lower(fields->>'barcode'))",
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}

	return nil
}
