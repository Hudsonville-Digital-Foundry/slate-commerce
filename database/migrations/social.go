package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSocialTables(ctx context.Context) error {
	err := schema.Create(ctx, "social_accounts", func(table *schema.Blueprint) {
		table.ID()
		table.String("network")
		table.String("name")
		table.Text("account").Default("")
		table.Text("settings")
		table.Text("secrets")
		table.Text("problem").Default("")
		table.TimestampTZ("check_at").Nullable()
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "social_posts", func(table *schema.Blueprint) {
		table.ID()
		table.Text("text").Default("")
		table.Text("link").Default("")
		table.Text("link_title").Default("")
		table.JSONB("images").Default("[]")
		table.String("status").Default("draft")
		table.TimestampTZ("scheduled_at").Nullable()
		table.TimestampsTZ()
		table.Index("scheduled_at")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "social_deliveries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("social_post_id").Constrained().CascadeOnDelete()
		// What was posted stays on the calendar when an account is removed...
		table.ForeignID("social_account_id").Nullable().Constrained().NullOnDelete()
		table.String("network")
		table.String("account_name")
		table.Text("text").Default("")
		table.String("status").Default("draft")
		table.JSONB("progress").Default("{}")
		table.Integer("attempts").Default(0)
		table.TimestampTZ("due_at").Nullable()
		table.TimestampTZ("next_attempt_at").Nullable()
		table.Text("reason").Default("")
		table.Text("url").Default("")
		table.TimestampTZ("posted_at").Nullable()
		table.TimestampsTZ()
		table.Unique("social_post_id", "social_account_id")
		table.Index("social_account_id")
	})
	if err != nil {
		return err
	}

	return run(ctx,
		"create unique index social_accounts_account_unique on social_accounts (network, account) where account <> ''",
		"create index social_deliveries_waiting_index on social_deliveries (next_attempt_at) where status = 'waiting'",
	)
}
