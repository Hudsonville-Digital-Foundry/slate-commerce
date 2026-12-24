package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTextTables(ctx context.Context) error {
	err := schema.Create(ctx, "text_settings", func(table *schema.Blueprint) {
		table.ID()
		table.String("keyword").Default("JOIN")
		table.Text("consent_text")
		table.String("time_zone").Default("")
		table.BigInteger("from_hour").Default(10)
		table.BigInteger("until_hour").Default(20)
		table.TimestampTZ("birthday_since").Nullable()
		table.Text("birthday_text")
		table.TimestampTZ("reward_since").Nullable()
		table.Text("reward_text")
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "text_subscriptions", func(table *schema.Blueprint) {
		table.ID()
		table.String("phone").Unique()
		table.Boolean("granted").Default(false)
		table.ForeignID("customer_id").Nullable().Unique().Constrained().NullOnDelete()
		table.ForeignID("invited_customer_id").Nullable().References("customers").NullOnDelete()
		table.BigInteger("invites").Default(0)
		table.TimestampTZ("invited_at").Nullable()
		table.TimestampTZ("joined_at").Nullable()
		table.TimestampTZ("stopped_at").Nullable()
		table.TimestampsTZ()
		table.Index("invited_customer_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "text_consents", func(table *schema.Blueprint) {
		table.ID()
		table.String("phone")
		table.Boolean("granted")
		table.String("source")
		table.Text("wording").Default("")
		table.TimestampsTZ()
		table.Index("phone")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "text_campaigns", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Text("body").Default("")
		table.ForeignID("marketing_segment_id").Nullable().Constrained().NullOnDelete()
		table.String("status").Default("draft")
		table.Text("problem").Default("")
		table.TimestampTZ("scheduled_at").Nullable()
		table.TimestampTZ("started_at").Nullable()
		table.TimestampTZ("finished_at").Nullable()
		table.BigInteger("recipients").Default(0)
		table.TimestampsTZ()
		table.Index("marketing_segment_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "text_messages", func(table *schema.Blueprint) {
		table.ID()
		table.String("key").Unique()
		table.String("phone")
		table.String("kind")
		table.Text("body")
		table.ForeignID("text_campaign_id").Nullable().Constrained().CascadeOnDelete()
		table.String("status").Default("waiting")
		table.Text("reason").Default("")
		table.TimestampTZ("next_attempt_at")
		table.TimestampTZ("expires_at")
		table.TimestampTZ("sent_at").Nullable()
		table.TimestampsTZ()
		table.Index("text_campaign_id")
		table.Index("phone")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "text_replies", func(table *schema.Blueprint) {
		table.ID()
		table.String("provider")
		table.String("ref")
		table.String("phone")
		table.Text("body")
		table.TimestampsTZ()
		table.Unique("provider", "ref")
	})
	if err != nil {
		return err
	}

	return run(ctx,
		"create index text_messages_unsent_index on text_messages (next_attempt_at) where status in ('waiting', 'sending')",
		`insert into text_settings (consent_text, birthday_text, reward_text, created_at, updated_at) values (
			'By texting {keyword}, you agree to get recurring automated marketing texts from {store} at this number. You don''t have to agree to buy anything. How often we text varies. Message and data rates may apply. Reply STOP to stop and HELP for help.',
			'Happy birthday, {first_name|friend}! All of us wish you a great day. We hope to see you soon.',
			'Hi {first_name|there}, you have {points} points now. That is enough for: {reward}.', now(), now())`,
	)
}
