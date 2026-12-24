package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createCustomerAccountTables(ctx context.Context) error {
	// A code that was emailed to someone who wants to sign in...
	err := schema.Create(ctx, "customer_sign_ins", func(table *schema.Blueprint) {
		table.ID()
		table.String("email")
		table.String("hash").Unique()
		table.String("code_hash")
		table.Integer("attempts").Default(0)
		table.TimestampTZ("expires_at").Index()
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "customer_sessions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("customer_id").Constrained().CascadeOnDelete()
		table.String("hash").Unique()
		table.TimestampTZ("expires_at").Index()
		table.TimestampsTZ()
		table.Index("customer_id")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "customers", func(table *schema.Blueprint) { table.TimestampTZ("signed_in_at").Nullable() })
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "carts", func(table *schema.Blueprint) {
		table.ForeignID("customer_id").Nullable().Constrained().NullOnDelete()
		table.Index("customer_id")
	})
}

func createReviewsTable(ctx context.Context) error {
	err := schema.Create(ctx, "reviews", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("product_id").Constrained().RestrictOnDelete()
		// Reviews from another system may have no customer here...
		table.ForeignID("customer_id").Nullable().Constrained().NullOnDelete()
		table.String("external_id").Nullable().Unique()
		table.String("name")
		table.Integer("rating")
		table.String("title").Default("")
		table.Text("body").Default("")
		table.Boolean("verified").Default(false)
		table.String("status").Default("pending")
		table.Text("reply").Default("")
		table.TimestampTZ("reviewed_at")
		table.TimestampsTZ()
		table.Index("product_id", "status")
		table.Index("customer_id")
		table.Index("status", "reviewed_at")
		table.Check("reviews_rating_check", "rating between 1 and 5")
		table.Check("reviews_status_check", "status in ('pending', 'published', 'rejected')")
	})
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, "create unique index reviews_customer_unique on reviews (product_id, customer_id) where customer_id is not null")

	return err
}
