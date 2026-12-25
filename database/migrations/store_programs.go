package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// giveStoresTheirOwnPrograms lets every store have its own rewards and texts.
// No release has the tables yet, so their unique rules can still change.
func giveStoresTheirOwnPrograms(ctx context.Context) error {
	for _, table := range []string{
		"reward_programs", "rewards", "reward_levels", "referrals", "points_entries",
		"text_settings", "text_subscriptions", "text_consents", "text_campaigns", "text_messages", "text_replies",
	} {
		if err := schema.Alter(ctx, table, belongsToStore); err != nil {
			return err
		}
	}

	err := schema.Alter(ctx, "text_settings", func(table *schema.Blueprint) { table.String("number").Default("") })
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "reward_accounts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("customer_id").Constrained().RestrictOnDelete()
		table.ForeignID("store_id").Constrained().RestrictOnDelete()
		// It goes below zero when an order is refunded after its points were spent...
		table.BigInteger("points").Default(0)
		table.TimestampTZ("signed_in_at").Nullable()
		table.TimestampsTZ()
		table.Unique("store_id", "customer_id")
		table.Index("customer_id")
	})
	if err != nil {
		return err
	}

	return run(ctx,
		`insert into reward_accounts (customer_id, store_id, points, signed_in_at, created_at, updated_at)
			select id, 1, points, signed_in_at, now(), now() from customers c
			where signed_in_at is not null or birthday <> '' or exists (select 1 from points_entries p where p.customer_id = c.id)`,
		"alter table customers drop column points",

		"alter table reward_programs add constraint reward_programs_store_id_unique unique (store_id)",
		"alter table referrals drop constraint referrals_customer_id_unique, add constraint referrals_store_id_customer_id_unique unique (store_id, customer_id)",
		"create index referrals_customer_id_index on referrals (customer_id)",
		"alter table points_entries drop constraint points_entries_key_unique, add constraint points_entries_store_id_key_unique unique (store_id, key)",

		"alter table text_settings add constraint text_settings_store_id_unique unique (store_id)",
		"create unique index text_settings_number_unique on text_settings (number) where number <> ''",
		`alter table text_subscriptions drop constraint text_subscriptions_phone_unique, drop constraint text_subscriptions_customer_id_unique,
			add constraint text_subscriptions_store_id_phone_unique unique (store_id, phone),
			add constraint text_subscriptions_store_id_customer_id_unique unique (store_id, customer_id)`,
		"create index text_subscriptions_customer_id_index on text_subscriptions (customer_id)",
		"alter table text_messages drop constraint text_messages_key_unique, add constraint text_messages_store_id_key_unique unique (store_id, key)",
	)
}
