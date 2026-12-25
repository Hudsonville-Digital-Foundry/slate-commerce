package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWholesaleTables(ctx context.Context) error {
	err := schema.Create(ctx, "price_lists", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.ForeignID("based_on_id").Nullable().Constrained().References("price_lists").RestrictOnDelete()
		// Hundredths of a percent, like discounts...
		table.Integer("percent_off").Default(0)
		table.BigInteger("minimum_order").Default(0)
		table.Boolean("allows_discounts").Default(false)
		table.TimestampsTZ()
		table.Index("based_on_id")
		table.Check("price_lists_percent_off_check", "percent_off between 0 and 10000")
		table.Check("price_lists_minimum_order_check", "minimum_order >= 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "price_list_prices", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("price_list_id").Constrained().CascadeOnDelete()
		table.ForeignID("variant_id").Constrained().RestrictOnDelete()
		table.BigInteger("quantity").Default(1)
		table.BigInteger("price")
		table.TimestampsTZ()
		table.Unique("price_list_id", "variant_id", "quantity")
		table.Index("variant_id")
		table.Check("price_list_prices_check", "quantity > 0 and price >= 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "price_list_rules", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("price_list_id").Constrained().CascadeOnDelete()
		table.ForeignID("variant_id").Constrained().RestrictOnDelete()
		table.BigInteger("minimum_quantity").Default(1)
		table.BigInteger("case_quantity").Default(1)
		table.TimestampsTZ()
		table.Unique("price_list_id", "variant_id")
		table.Index("variant_id")
		table.Check("price_list_rules_check", "minimum_quantity > 0 and case_quantity > 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "companies", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.ForeignID("price_list_id").Nullable().Constrained().RestrictOnDelete()
		table.Boolean("tax_exempt").Default(false)
		table.String("tax_certificate").Default("")
		table.Text("note").Default("")
		table.TimestampsTZ()
		table.Index("price_list_id")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "customers", func(table *schema.Blueprint) {
		table.ForeignID("company_id").Nullable().Constrained().NullOnDelete()
		table.Index("company_id")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "orders", func(table *schema.Blueprint) {
		table.ForeignID("company_id").Nullable().Constrained().RestrictOnDelete()
		table.Boolean("tax_exempt").Default(false)
		table.String("tax_certificate").Default("")
		table.Index("company_id")
	})
}

func createCompanyApplicationTables(ctx context.Context) error {
	err := schema.Create(ctx, "company_applications", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("store_id").Default(1).Index()
		table.String("status").Default("pending").Index()
		table.String("name")
		table.String("email").Index()
		table.JSONB("address")
		table.String("website").Default("")
		table.String("tax_certificate").Default("")
		table.Text("message").Default("")
		table.Text("reply").Default("")
		table.ForeignID("company_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.TimestampTZ("decided_at").Nullable()
		table.TimestampsTZ()
		table.Index("company_id")
		table.Index("user_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "wholesale_settings", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("store_id").Default(1).Unique()
		table.Boolean("takes_applications").Default(false)
		table.Text("introduction").Default("")
		table.String("notify_email").Default("")
		table.ForeignID("price_list_id").Nullable().Constrained().NullOnDelete()
		table.TimestampsTZ()
		table.Index("price_list_id")
	})
	if err != nil {
		return err
	}

	return run(ctx, `insert into wholesale_settings (introduction, created_at, updated_at)
		values ('Do you want to sell our products? Tell us about your business. We''ll email you when your account is ready.', now(), now())`)
}

func addPaymentTerms(ctx context.Context) error {
	err := schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
		table.Integer("payment_days").Default(0)
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "orders", func(table *schema.Blueprint) {
		table.TimestampTZ("due_at").Nullable().Index()
		table.String("po_number").Default("")
		table.ForeignID("placed_by_id").Nullable().Constrained().References("users").NullOnDelete()
		table.Index("placed_by_id")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "payments", func(table *schema.Blueprint) {
		table.String("note").Default("")
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Index("user_id")
	})
}
