package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func giveStoresTheirMarketing(ctx context.Context) error {
	for _, table := range []string{
		"marketing_settings", "marketing_consents", "marketing_signups", "marketing_segments", "marketing_campaigns", "marketing_messages",
		"stock_alerts", "social_accounts", "social_posts",
	} {
		if err := schema.Alter(ctx, table, belongsToStore); err != nil {
			return err
		}
	}

	// Slate makes these by itself, so they mustn't keep a store that has
	// nothing else from being deleted...
	err := schema.Alter(ctx, "marketing_flows", func(table *schema.Blueprint) {
		table.ForeignID("store_id").Default(1).Constrained().CascadeOnDelete()
	})
	if err != nil {
		return err
	}

	// An address that can't get emails, or whose owner complained, gets none from
	// any store. Those rows have no store...
	err = schema.Alter(ctx, "email_suppressions", func(table *schema.Blueprint) {
		table.ForeignID("store_id").Nullable().Constrained().CascadeOnDelete()
	})
	if err != nil {
		return err
	}

	// Who agreed to emails from a store. For the first one, that is
	// customers.accepts_marketing...
	err = schema.Create(ctx, "marketing_subscriptions", func(table *schema.Blueprint) {
		table.ForeignID("store_id").Constrained().RestrictOnDelete()
		table.ForeignID("customer_id").Constrained().CascadeOnDelete()
		table.TimestampsTZ()
		table.Primary("store_id", "customer_id")
		table.Index("customer_id")
	})
	if err != nil {
		return err
	}

	return run(ctx,
		"update email_suppressions set store_id = 1 where reason = 'unsubscribed'",
		"alter table email_suppressions drop constraint email_suppressions_email_unique",
		"create unique index email_suppressions_everywhere_unique on email_suppressions (email) where store_id is null",
		"create unique index email_suppressions_store_unique on email_suppressions (email, store_id) where store_id is not null",
		"create unique index marketing_settings_store_unique on marketing_settings (store_id)",
		"alter table marketing_signups drop constraint marketing_signups_email_unique",
		"create unique index marketing_signups_store_unique on marketing_signups (store_id, email)",
		"alter table marketing_flows drop constraint marketing_flows_kind_unique",
		"create unique index marketing_flows_store_unique on marketing_flows (store_id, kind)",
		"drop index stock_alerts_waiting_unique",
		"create unique index stock_alerts_store_unique on stock_alerts (store_id, variant_id, email) where notified_at is null",
		"drop index social_accounts_account_unique",
		"create unique index social_accounts_store_unique on social_accounts (store_id, network, account) where account <> ''",
	)
}

// addMarketingSender lets a store send marketing from an address of its own,
// for installations with a second mail account for it.
func addMarketingSender(ctx context.Context) error {
	return schema.Alter(ctx, "marketing_settings", func(table *schema.Blueprint) {
		table.String("sender").Default("")
	})
}
