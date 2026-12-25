package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createStoreEventTables(ctx context.Context) error {
	err := schema.Create(ctx, "events", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("article_id").Unique().Constrained().CascadeOnDelete()
		table.String("place").Default("")
		table.Text("address").Default("")
		table.String("time_zone").Default("UTC")
		table.String("admission").Default("open")
		table.BigInteger("price").Default(0)
		table.Boolean("taxable").Default(false)
		table.BigInteger("seats").Nullable()
		table.BigInteger("per_booking").Default(10)
		table.TimestampTZ("starts_at")
		table.TimestampTZ("ends_at").Nullable()
		table.String("repeats").Default("")
		table.TimestampTZ("repeats_until").Nullable()
		table.TimestampsTZ()
		table.Check("events_amounts_check", "price >= 0 and seats >= 0 and per_booking > 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "event_dates", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("event_id").Constrained().CascadeOnDelete()
		table.TimestampTZ("planned_at").Nullable()
		table.TimestampTZ("starts_at")
		table.TimestampTZ("ends_at").Nullable()
		table.BigInteger("seats").Nullable()
		table.TimestampTZ("canceled_at").Nullable()
		table.TimestampsTZ()
		// Several servers may add the dates of a repeating event at once...
		table.Unique("event_id", "planned_at")
		table.Index("starts_at")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "bookings", func(table *schema.Blueprint) {
		table.ID()
		belongsToStore(table)
		table.ForeignID("event_date_id").Constrained().RestrictOnDelete()
		table.String("token").Unique()
		table.ForeignID("customer_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("order_id").Nullable().Unique().Constrained().RestrictOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("name")
		table.String("email").Default("")
		table.String("status")
		table.TimestampsTZ()
		table.Index("event_date_id")
		table.Index("customer_id")
		table.Index("user_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "tickets", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("booking_id").Constrained().CascadeOnDelete()
		table.String("code").Unique()
		table.TimestampTZ("canceled_at").Nullable()
		table.TimestampTZ("checked_in_at").Nullable()
		table.ForeignID("checked_in_by").Nullable().References("users").NullOnDelete()
		table.String("check_in_key").Default("")
		table.TimestampsTZ()
		table.Index("booking_id")
		table.Index("checked_in_by")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "wallet_accounts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("store_id").Unique().Constrained().RestrictOnDelete()
		table.Text("apple_key")
		table.Text("apple_certificate").Default("")
		table.Text("apple_issuer").Default("")
		table.String("google_issuer").Default("")
		table.Text("google_key")
		table.TimestampsTZ()
	})
}
