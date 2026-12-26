package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createSyncChoicesTable(ctx context.Context) error {
	err := schema.Create(ctx, "sync_choices", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_connection_id").Constrained().CascadeOnDelete()
		table.ForeignID("sync_product_id").Constrained().CascadeOnDelete()
		table.Boolean("offered")
		table.Boolean("anyway").Default(false)
		table.Boolean("pending").Default(false)
		table.TimestampsTZ()
		table.Unique("sync_product_id", "sync_connection_id")
		table.Index("sync_connection_id", "offered")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "sync_connections", func(table *schema.Blueprint) {
		table.TimestampTZ("adds_since").Nullable()
		table.JSONB("adds_rules").Default("[]")
		table.Boolean("adds_any_rule").Default(false)
		table.Boolean("adds_live").Default(true)
		table.JSONB("channels").Default("[]")
		// An earlier version doesn't know about this one. It sees that sends is
		// off, and sends nothing.
		table.Boolean("sends_chosen").Default(false)
	})
	if err != nil {
		return err
	}

	for _, statement := range []string{
		// Until now, new products always started as drafts...
		"update sync_connections set adds_live = false where creates or connector = 'slate'",
		`create function slate_plain_title(title text) returns text language sql immutable parallel safe as $$
			select btrim(regexp_replace(regexp_replace(lower(title), '[''’]', '', 'g'), '[^[:alnum:]]+', ' ', 'g'))
		$$`,
		"create index sync_products_plain_title_index on sync_products (slate_plain_title(fields->>'title'))",
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}

	return nil
}
