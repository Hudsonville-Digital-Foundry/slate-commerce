package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createPricingTables(ctx context.Context) error {
	err := schema.Create(ctx, "discounts", func(table *schema.Blueprint) {
		table.ID()
		table.String("code").Unique()
		table.String("kind")
		table.BigInteger("value").Default(0)
		table.BigInteger("minimum_subtotal").Default(0)
		table.Integer("usage_limit").Nullable()
		table.Integer("used_count").Default(0)
		table.Boolean("active").Default(true)
		table.Timestamp("starts_at").Nullable()
		table.Timestamp("ends_at").Nullable()
		table.Timestamps()
		table.Check("discounts_kind_check", "kind in ('percentage', 'fixed_amount', 'free_shipping')")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "shipping_rates", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.BigInteger("amount")
		table.JSONB("countries").Default("[]")
		table.BigInteger("minimum_subtotal").Default(0)
		table.Boolean("active").Default(true)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "tax_rates", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Char("country").Length(2)
		table.String("region").Default("")
		table.Integer("rate_ppm")
		table.Boolean("applies_to_shipping").Default(false)
		table.Timestamps()
		table.Unique("country", "region", "name")
	})
}

func createOrderTables(ctx context.Context) error {
	err := schema.Create(ctx, "customers", func(table *schema.Blueprint) {
		table.ID()
		table.String("email").Nullable().Unique()
		table.String("first_name").Default("")
		table.String("last_name").Default("")
		table.String("phone").Default("")
		table.JSONB("address").Nullable()
		table.Boolean("accepts_marketing").Default(false)
		table.Text("note").Default("")
		table.JSONB("tags").Default("[]")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "carts", func(table *schema.Blueprint) {
		table.ID()
		table.String("token").Unique()
		table.String("discount_code").Default("")
		table.Timestamps()
		table.Index("updated_at")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "cart_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("cart_id").Constrained().CascadeOnDelete()
		table.ForeignID("variant_id").Constrained().CascadeOnDelete()
		table.BigInteger("quantity")
		table.Timestamps()
		table.Unique("cart_id", "variant_id")
		table.Check("cart_items_quantity_check", "quantity > 0")
	})
	if err != nil {
		return err
	}

	if _, err := db.Exec(ctx, "create sequence order_numbers start 1001"); err != nil {
		return err
	}

	err = schema.Create(ctx, "orders", func(table *schema.Blueprint) {
		table.ID()
		table.String("number").Unique()
		table.String("token").Unique()
		table.String("channel").Default("online")
		table.String("external_id").Nullable()
		table.ForeignID("cart_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("customer_id").Nullable().Constrained().NullOnDelete()
		table.String("email").Default("").Index()
		table.Char("currency").Length(3)
		table.BigInteger("subtotal")
		table.BigInteger("discount_total").Default(0)
		table.BigInteger("shipping_total").Default(0)
		table.BigInteger("tax_total").Default(0)
		table.BigInteger("total")
		table.BigInteger("refunded_total").Default(0)
		table.String("discount_code").Default("")
		table.String("shipping_method").Default("")
		table.JSONB("shipping_address").Nullable()
		table.String("payment_status")
		table.String("fulfillment_status").Default("unfulfilled")
		table.String("payment_provider").Default("")
		table.String("payment_ref").Default("")
		table.Text("payment_url").Default("")
		table.Text("attention").Default("")
		table.Text("note").Default("")
		table.Timestamp("placed_at")
		table.Timestamp("expires_at").Nullable()
		table.Timestamp("paid_at").Nullable()
		table.Timestamp("canceled_at").Nullable()
		table.Timestamps()
		table.Unique("channel", "external_id")
		table.Index("payment_status", "expires_at")
		table.Index("placed_at")
		table.Check("orders_payment_status_check",
			"payment_status in ('pending', 'paid', 'partially_refunded', 'refunded', 'canceled')")
		table.Check("orders_fulfillment_status_check", "fulfillment_status in ('unfulfilled', 'partial', 'fulfilled')")
		table.Check("orders_refunded_total_check", "refunded_total between 0 and total")
	})
	if err != nil {
		return err
	}

	// One cart becomes at most one order, however many times checkout is submitted...
	_, err = db.Exec(ctx, "create unique index orders_open_cart_unique on orders (cart_id) where payment_status <> 'canceled'")
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, "create unique index orders_payment_unique on orders (payment_provider, payment_ref) where payment_ref <> ''")
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "order_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("order_id").Constrained().CascadeOnDelete()
		table.ForeignID("variant_id").Nullable().Constrained().NullOnDelete()
		table.String("title")
		table.String("variant_title").Default("")
		table.String("sku").Default("")
		table.BigInteger("price")
		table.BigInteger("quantity")
		table.BigInteger("discount").Default(0)
		table.BigInteger("tax").Default(0)
		table.BigInteger("total")
		table.Boolean("requires_shipping").Default(true)
		table.BigInteger("fulfilled_quantity").Default(0)
		table.BigInteger("removed_quantity").Default(0)
		table.BigInteger("returned_quantity").Default(0)
		table.Timestamps()
		table.Index("order_id")
		table.Check("order_items_quantities_check",
			"fulfilled_quantity >= 0 and removed_quantity >= 0 and fulfilled_quantity + removed_quantity <= quantity and returned_quantity between 0 and fulfilled_quantity")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "allocations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("order_item_id").Constrained().CascadeOnDelete()
		table.ForeignID("variant_id").Constrained().CascadeOnDelete()
		table.ForeignID("location_id").Constrained().CascadeOnDelete()
		table.BigInteger("quantity")
		table.Timestamps()
		table.Unique("order_item_id", "location_id")
		table.Check("allocations_quantity_check", "quantity >= 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "fulfillments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("order_id").Constrained().CascadeOnDelete()
		table.String("tracking_company").Default("")
		table.String("tracking_number").Default("")
		table.Text("tracking_url").Default("")
		table.JSONB("items")
		table.Timestamps()
		table.Index("order_id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "refunds", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("order_id").Constrained().CascadeOnDelete()
		table.String("key").Unique()
		table.BigInteger("amount")
		table.String("reason").Default("")
		table.String("status").Default("pending")
		table.String("provider_ref").Default("")
		table.Text("error").Default("")
		table.JSONB("restock").Default("{}")
		table.Timestamps()
		table.Index("order_id")
		table.Check("refunds_status_check", "status in ('pending', 'succeeded', 'failed')")
		table.Check("refunds_amount_check", "amount > 0")
	})
}
