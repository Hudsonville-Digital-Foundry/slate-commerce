package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createMarketingTables(ctx context.Context) error {
	err := schema.Alter(ctx, "carts", func(table *schema.Blueprint) {
		table.String("email").Default("")
		table.Boolean("accepts_marketing").Default(false)
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "marketing_settings", func(table *schema.Blueprint) {
		table.ID()
		table.Text("postal_address").Default("")
		table.String("reply_to").Default("")
		table.Boolean("ask_at_checkout").Default(false)
		table.String("consent_text").Default("Email me with news and offers")
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "marketing_consents", func(table *schema.Blueprint) {
		table.ID()
		table.String("email").Index()
		table.Boolean("granted")
		table.String("source")
		table.Text("wording").Default("")
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "email_suppressions", func(table *schema.Blueprint) {
		table.ID()
		table.String("email").Unique()
		table.String("reason")
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "marketing_flows", func(table *schema.Blueprint) {
		table.ID()
		table.String("kind").Unique()
		table.Boolean("active").Default(false)
		table.TimestampTZ("activated_at").Nullable()
		table.String("audience").Default("subscribers")
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "marketing_flow_steps", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("marketing_flow_id").Constrained().CascadeOnDelete()
		table.Integer("delay_minutes")
		table.String("subject")
		table.String("preview_text").Default("")
		table.String("heading")
		table.Text("body").Default("")
		table.String("button")
		table.String("discount_code").Default("")
		table.TimestampsTZ()
		table.Index("marketing_flow_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "marketing_messages", func(table *schema.Blueprint) {
		table.ID()
		table.String("token").Unique()
		table.String("email")
		table.String("subject").Default("")
		table.ForeignID("marketing_flow_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("marketing_flow_step_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("cart_id").Nullable().Constrained().NullOnDelete()
		// The order that came of it...
		table.ForeignID("order_id").Nullable().Constrained().NullOnDelete()
		table.String("status").Default("waiting")
		table.Text("reason").Default("")
		table.Integer("attempts").Default(0)
		table.TimestampTZ("next_attempt_at")
		table.TimestampTZ("sent_at").Nullable()
		table.TimestampTZ("clicked_at").Nullable()
		table.TimestampTZ("unsubscribed_at").Nullable()
		table.TimestampsTZ()
		table.Unique("marketing_flow_step_id", "cart_id")
		table.Index("email", "created_at")
		table.Index("marketing_flow_id", "id")
		table.Index("cart_id")
		table.Index("order_id")
	})
	if err != nil {
		return err
	}

	return run(ctx,
		"create index carts_email_updated_at_index on carts (email, updated_at) where email <> ''",
		"create index marketing_messages_next_attempt_at_index on marketing_messages (next_attempt_at) where status = 'waiting'",
		"insert into marketing_settings (created_at, updated_at) values (now(), now())",
		"insert into marketing_flows (kind, created_at, updated_at) values ('abandoned_cart', now(), now())",
		`insert into marketing_flow_steps (marketing_flow_id, delay_minutes, subject, preview_text, heading, body, button, created_at, updated_at)
			select f.id, s.delay, s.subject, s.preview, s.heading, s.body, 'Go to checkout', now(), now()
			from marketing_flows f cross join (values
				(60, 'You left something in your cart', 'We saved it for you.', 'Still thinking it over?',
					'We saved your cart, so you can pick up where you left off.'),
				(1440, 'Your cart is still here', 'Pick up where you left off.', 'Your cart is waiting',
					'Everything you picked is still in your cart. We can''t set items aside, so they may sell out.')
			) as s (delay, subject, preview, heading, body)`,
	)
}
