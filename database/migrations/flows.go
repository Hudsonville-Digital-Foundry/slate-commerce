package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addMarketingFlows(ctx context.Context) error {
	err := schema.Alter(ctx, "marketing_flow_steps", func(table *schema.Blueprint) {
		table.Boolean("shows_products").Default(false)
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "marketing_messages", func(table *schema.Blueprint) {
		// The consent, order or stock alert that the email is about. The kind of the
		// flow says which...
		table.BigInteger("about_id").Nullable()
		table.Unique("marketing_flow_step_id", "about_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "stock_alerts", func(table *schema.Blueprint) {
		table.ID()
		table.String("email")
		table.ForeignID("variant_id").Constrained().RestrictOnDelete()
		table.TimestampTZ("notified_at").Nullable()
		table.TimestampsTZ()
		table.Index("created_at")
	})
	if err != nil {
		return err
	}

	return run(ctx,
		"create unique index stock_alerts_waiting_unique on stock_alerts (variant_id, email) where notified_at is null",
		"create index stock_alerts_email_index on stock_alerts (email) where notified_at is null",
		"create index marketing_messages_planned_index on marketing_messages (next_attempt_at) where status = 'planned'",
		"create index marketing_consents_created_at_index on marketing_consents (created_at)",
		"create index orders_paid_at_index on orders (paid_at)",
		"create index fulfillments_created_at_index on fulfillments (created_at)",
		`insert into marketing_flows (kind, created_at, updated_at)
			select kind, now(), now() from unnest(array['welcome', 'after_purchase', 'review_request', 'win_back', 'back_in_stock']) kind`,
		`insert into marketing_flow_steps (marketing_flow_id, delay_minutes, subject, preview_text, heading, body, button, shows_products, created_at, updated_at)
			select f.id, s.delay, s.subject, s.preview, s.heading, s.body, s.button, s.products, now(), now()
			from marketing_flows f join (values
				('welcome', 0, 'Thanks for signing up', 'Good to have you here.', 'Good to have you here',
					E'Hi {first_name|there},\n\nThanks for signing up. You''ll be among the first to hear about new products and offers.', 'Visit the shop', true),
				('after_purchase', 14400, 'How is your order?', 'And a few things you might like.', 'Thank you for your order',
					E'Hi {first_name|there},\n\nWe hope that you''re happy with what you bought. If anything isn''t right, reply to this email and we''ll help.', 'Visit the shop', true),
				('review_request', 20160, 'What do you think of your order?', 'Your review helps other shoppers choose.', 'What do you think?',
					E'Hi {first_name|there},\n\nYou''ve had some time with your order now. Would you tell other shoppers what you think of it? It only takes a minute.', 'Write a review', false),
				('win_back', 86400, 'It''s been a while', 'See what''s new in the shop.', 'It''s been a while',
					E'Hi {first_name|there},\n\nThere is more in the shop since your last order. Here is what others like right now.', 'See what''s new', true),
				('back_in_stock', 0, '{product} is back in stock', 'You asked us to tell you.', 'It''s back',
					'You asked us to tell you when {product} is back in stock. It is now, but we can''t set one aside for you.', 'Go to the product', false)
			) as s (kind, delay, subject, preview, heading, body, button, products) on s.kind = f.kind`,
	)
}
