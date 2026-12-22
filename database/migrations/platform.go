package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addRoleToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("role").Default("fulfillment")
		table.Check("users_role_check", "role in ('owner', 'manager', 'fulfillment')")
	})
}

func createEventTables(ctx context.Context) error {
	err := schema.Create(ctx, "outbox_events", func(table *schema.Blueprint) {
		table.ID()
		table.String("topic").Index()
		table.JSONB("payload")
		table.Timestamp("created_at").UseCurrent().Index()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "outbox_deliveries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("outbox_event_id").Constrained().CascadeOnDelete()
		table.String("subscriber")
		table.String("status").Default("pending")
		table.Integer("attempts").Default(0)
		table.Timestamp("next_attempt_at").UseCurrent()
		table.Text("last_error").Default("")
		table.Timestamps()
		table.Unique("outbox_event_id", "subscriber")
		table.Check("outbox_deliveries_status_check", "status in ('pending', 'delivered', 'failed')")
	})
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, "create index outbox_deliveries_due_index on outbox_deliveries (next_attempt_at) where status = 'pending'")

	return err
}

func createIntegrationTables(ctx context.Context) error {
	err := schema.Create(ctx, "api_keys", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("prefix")
		table.String("hash").Unique()
		table.JSONB("scopes")
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "webhook_endpoints", func(table *schema.Blueprint) {
		table.ID()
		table.Text("url")
		table.Text("secret")
		table.JSONB("topics")
		table.Boolean("active").Default(true)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "module_installs", func(table *schema.Blueprint) {
		table.ID()
		table.String("module").Unique()
		table.Boolean("enabled").Default(false)
		table.Text("settings")
		table.JSONB("state").Default("{}")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "external_links", func(table *schema.Blueprint) {
		table.ID()
		table.String("module")
		table.String("kind")
		table.String("external_id")
		table.BigInteger("local_id")
		table.BigInteger("mark").Default(0)
		table.Timestamps()
		table.Unique("module", "kind", "external_id")
		table.Unique("module", "kind", "local_id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "sync_issues", func(table *schema.Blueprint) {
		table.ID()
		table.String("module")
		table.String("key")
		table.Text("message")
		table.Timestamps()
		table.Unique("module", "key")
	})
}

func createOperationsTables(ctx context.Context) error {
	err := schema.Create(ctx, "site_releases", func(table *schema.Blueprint) {
		table.ID()
		table.String("directory").Unique()
		table.String("source").Default("")
		table.Integer("files")
		table.BigInteger("bytes")
		table.Boolean("active").Default(false)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, "create unique index site_releases_active_unique on site_releases (active) where active")
	if err != nil {
		return err
	}

	return schema.Create(ctx, "imports", func(table *schema.Blueprint) {
		table.ID()
		table.String("kind")
		table.String("filename")
		table.Integer("created").Default(0)
		table.Integer("updated").Default(0)
		table.Integer("skipped").Default(0)
		table.JSONB("problems").Default("[]")
		table.Timestamps()
	})
}
