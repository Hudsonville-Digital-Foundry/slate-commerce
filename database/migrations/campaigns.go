package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCampaignTables(ctx context.Context) error {
	err := schema.Alter(ctx, "marketing_settings", func(table *schema.Blueprint) {
		table.Boolean("signup_form").Default(false)
		table.String("signup_text").Default("Get news and offers by email. You can unsubscribe at any time.")
		table.String("product_path").Default("/products/{handle}")
		table.Text("webhook_secret").Nullable()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "marketing_signups", func(table *schema.Blueprint) {
		table.ID()
		table.String("email").Unique()
		table.String("token").Unique()
		table.Text("wording").Default("")
		// How many confirmation emails were sent, and when the last one was...
		table.Integer("requests").Default(1)
		table.TimestampTZ("requested_at").Index()
		table.TimestampTZ("confirmed_at").Nullable()
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "marketing_segments", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.JSONB("conditions").Default("[]")
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "marketing_campaigns", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("subject").Default("")
		table.String("preview_text").Default("")
		table.JSONB("blocks").Default("[]")
		// Without a segment, a campaign goes to every subscriber. So a segment can't
		// disappear from under one...
		table.ForeignID("marketing_segment_id").Nullable().Constrained().RestrictOnDelete()
		table.String("status").Default("draft")
		table.Text("problem").Default("")
		table.TimestampTZ("scheduled_at").Nullable()
		table.TimestampTZ("started_at").Nullable()
		table.TimestampTZ("finished_at").Nullable()
		table.Integer("recipients").Default(0)
		table.TimestampsTZ()
		table.Index("status", "scheduled_at")
		table.Index("marketing_segment_id")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "marketing_messages", func(table *schema.Blueprint) {
		table.ForeignID("marketing_campaign_id").Nullable().Constrained().NullOnDelete()
		table.Unique("marketing_campaign_id", "email")
	})
	if err != nil {
		return err
	}

	return run(ctx, "create index marketing_messages_queued_index on marketing_messages (next_attempt_at) where status = 'queued'")
}
