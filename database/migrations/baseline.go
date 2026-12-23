package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// These migrations are the last ones that rename and drop things. They settle
// the structure that the first release starts with, and convert the stores that
// were made before it.

func run(ctx context.Context, statements ...string) error {
	for _, statement := range statements {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}

	return nil
}

// restrict refuses to delete a record as long as this table refers to it.
func restrict(ctx context.Context, table string, columns map[string]string) error {
	return schema.Alter(ctx, table, func(blueprint *schema.Blueprint) {
		for column, parent := range columns {
			blueprint.DropForeign(table + "_" + column + "_foreign")
			blueprint.Foreign(column).References(parent).RestrictOnDelete()
		}
	})
}

func renameMediaAndSource(ctx context.Context) error {
	return run(ctx,
		"alter table product_images rename to product_media",
		"alter sequence product_images_id_seq rename to product_media_id_seq",
		"alter index product_images_pkey rename to product_media_pkey",
		"alter index product_images_product_id_index rename to product_media_product_id_index",
		"alter index product_images_stored_image_id_index rename to product_media_stored_image_id_index",
		"alter index product_images_video_id_index rename to product_media_video_id_index",
		"alter table product_media rename constraint product_images_product_id_foreign to product_media_product_id_foreign",
		"alter table product_media rename constraint product_images_stored_image_id_foreign to product_media_stored_image_id_foreign",
		"alter table product_media rename constraint product_images_video_id_foreign to product_media_video_id_foreign",
		"alter table orders rename column channel to source",
		"alter table orders rename constraint orders_channel_external_id_unique to orders_source_external_id_unique",
	)
}

// keepDeletedRecords marks products, variants and locations as deleted instead
// of deleting them, because the stock ledger and old orders refer to them.
func keepDeletedRecords(ctx context.Context) error {
	for _, table := range []string{"products", "variants", "locations"} {
		err := schema.Alter(ctx, table, func(blueprint *schema.Blueprint) { blueprint.SoftDeletesTZ() })
		if err != nil {
			return err
		}
	}

	for table, columns := range map[string]map[string]string{
		"variants":            {"product_id": "products"},
		"inventory_levels":    {"variant_id": "variants", "location_id": "locations"},
		"inventory_movements": {"variant_id": "variants", "location_id": "locations"},
		"allocations":         {"variant_id": "variants", "location_id": "locations", "order_item_id": "order_items"},
		"order_items":         {"variant_id": "variants", "order_id": "orders"},
		"fulfillments":        {"order_id": "orders"},
		"refunds":             {"order_id": "orders"},
	} {
		if err := restrict(ctx, table, columns); err != nil {
			return err
		}
	}

	return run(ctx,
		"alter table products drop constraint products_handle_unique",
		// The address of a deleted product is free for another one...
		"create unique index products_handle_unique on products (handle) where deleted_at is null",
	)
}

func createPaymentsTable(ctx context.Context) error {
	err := schema.Create(ctx, "payments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("order_id").Constrained().RestrictOnDelete()
		table.String("provider")
		table.String("ref").Default("")
		table.Text("url").Default("")
		table.String("status").Default("pending")
		table.BigInteger("amount")
		table.Char("currency").Length(3)
		table.TimestampTZ("paid_at").Nullable()
		table.TimestampsTZ()
		table.Index("order_id")
		table.Check("payments_status_check", "status in ('pending', 'authorized', 'paid', 'failed', 'canceled')")
		table.Check("payments_amount_check", "amount > 0")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "refunds", func(table *schema.Blueprint) {
		table.ForeignID("payment_id").Nullable().Constrained().RestrictOnDelete()
		table.Index("payment_id")
	})
	if err != nil {
		return err
	}

	err = run(ctx,
		"create unique index payments_ref_unique on payments (provider, ref) where ref <> ''",
		`insert into payments (order_id, provider, ref, url, status, amount, currency, paid_at, created_at, updated_at)
			select id, payment_provider, payment_ref, payment_url,
				case payment_status when 'pending' then 'pending' when 'canceled' then 'canceled' else 'paid' end,
				total, currency, paid_at at time zone 'UTC', created_at at time zone 'UTC', updated_at at time zone 'UTC'
			from orders where payment_provider <> '' and total > 0 order by id`,
		"update refunds r set payment_id = p.id from payments p where p.order_id = r.order_id",
		"drop index orders_payment_unique",
	)
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "orders", func(table *schema.Blueprint) {
		table.DropColumn("payment_provider", "payment_ref", "payment_url")
	})
}

func addStatusToOrders(ctx context.Context) error {
	err := schema.Alter(ctx, "orders", func(table *schema.Blueprint) { table.String("status").Default("open") })
	if err != nil {
		return err
	}

	return run(ctx,
		"drop index orders_open_cart_unique",
		"alter table orders drop constraint orders_payment_status_check",
		`with units as (
			select order_id, sum(fulfilled_quantity) as sent, sum(quantity - fulfilled_quantity - removed_quantity) as unsent
			from order_items group by order_id
		), described as (
			select o.id, u.sent = 0 and u.unsent = 0 as removed,
				case
					when o.payment_status = 'canceled' or o.canceled_at is not null then 'canceled'
					when o.payment_status = 'pending' and o.source = 'online' then 'pending'
					when o.payment_status = 'pending' or u.unsent > 0 then 'open'
					when u.sent = 0 and o.payment_status = 'refunded' then 'canceled'
					when u.unsent = 0 or o.fulfillment_status = 'fulfilled' then 'completed'
					else 'open'
				end as status
			from orders o left join units u on u.order_id = o.id
		)
		update orders o set
			status = d.status,
			canceled_at = case when d.status = 'canceled' then coalesce(o.canceled_at, o.updated_at) end,
			payment_status = case o.payment_status when 'canceled' then 'voided' else o.payment_status end,
			fulfillment_status = case when d.removed then 'unfulfilled' else o.fulfillment_status end
		from described d where d.id = o.id`,
		"alter table orders add constraint orders_status_check check (status in ('pending', 'open', 'completed', 'canceled'))",
		`alter table orders add constraint orders_payment_status_check check (payment_status in
			('pending', 'authorized', 'partially_paid', 'paid', 'partially_refunded', 'refunded', 'voided', 'expired'))`,
		// One cart becomes at most one order, however many times checkout is submitted...
		"create unique index orders_open_cart_unique on orders (cart_id) where status <> 'canceled'",
		"drop index orders_payment_status_expires_at_index",
		"create index orders_expires_at_index on orders (expires_at) where status = 'pending'",
	)
}

func createItemTables(ctx context.Context) error {
	err := schema.Alter(ctx, "fulfillments", func(table *schema.Blueprint) {
		table.String("status").Default("sent")
		table.ForeignID("location_id").Nullable().Constrained().RestrictOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("service").Default("")
		table.Index("location_id")
		table.Check("fulfillments_status_check", "status in ('pending', 'sent', 'delivered', 'canceled')")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "refunds", func(table *schema.Blueprint) {
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
	})
	if err != nil {
		return err
	}

	for table, parent := range map[string]string{"fulfillment_items": "fulfillment_id", "refund_items": "refund_id"} {
		err := schema.Create(ctx, table, func(blueprint *schema.Blueprint) {
			blueprint.ID()
			blueprint.ForeignID(parent).Constrained().RestrictOnDelete()
			blueprint.ForeignID("order_item_id").Constrained().RestrictOnDelete()
			blueprint.BigInteger("quantity")
			blueprint.TimestampsTZ()
			blueprint.Unique(parent, "order_item_id")
			blueprint.Index("order_item_id")
			blueprint.Check(table+"_quantity_check", "quantity > 0")
		})
		if err != nil {
			return err
		}
	}

	return run(ctx,
		`insert into fulfillment_items (fulfillment_id, order_item_id, quantity, created_at, updated_at)
			select f.id, i.id, (item->>'quantity')::bigint, f.created_at at time zone 'UTC', f.updated_at at time zone 'UTC'
			from fulfillments f cross join jsonb_array_elements(f.items) item
			join order_items i on i.id = (item->>'order_item_id')::bigint order by f.id, i.id`,
		`insert into refund_items (refund_id, order_item_id, quantity, created_at, updated_at)
			select r.id, i.id, item.value::bigint, r.created_at at time zone 'UTC', r.updated_at at time zone 'UTC'
			from refunds r cross join jsonb_each_text(r.restock) item
			join order_items i on i.id = item.key::bigint order by r.id, i.id`,
		"alter table fulfillments drop column items",
		"alter table refunds drop column restock",
	)
}

func addDetailsToOrders(ctx context.Context) error {
	err := schema.Alter(ctx, "orders", func(table *schema.Blueprint) {
		table.JSONB("billing_address").Nullable()
		table.String("shipping_rate_id").Default("")
		table.Boolean("taxes_included").Default(false)
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "order_items", func(table *schema.Blueprint) {
		table.ForeignID("product_id").Nullable().Constrained().RestrictOnDelete()
		table.JSONB("options").Default("[]")
		table.JSONB("properties").Default("[]")
		table.String("external_id").Default("")
		table.Index("product_id")
	})
	if err != nil {
		return err
	}

	return run(ctx,
		`update order_items i set product_id = v.product_id, options = coalesce((
			select jsonb_agg(jsonb_build_object('name', o.option->>'name', 'value', v.option_values->>(o.position::int - 1)) order by o.position)
			from jsonb_array_elements(p.options) with ordinality as o (option, position)
			where i.variant_title = v.title and jsonb_array_length(p.options) = jsonb_array_length(v.option_values)
		), '[]')
		from variants v join products p on p.id = v.product_id where v.id = i.variant_id`,
	)
}

func createTaxLinesTable(ctx context.Context) error {
	err := schema.Create(ctx, "tax_lines", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("order_id").Constrained().RestrictOnDelete()
		// Tax on the delivery has no item...
		table.ForeignID("order_item_id").Nullable().Constrained().RestrictOnDelete()
		table.String("name")
		table.String("jurisdiction").Default("")
		table.Integer("rate_ppm").Nullable()
		table.BigInteger("amount")
		table.TimestampsTZ()
		table.Index("order_id")
		table.Index("order_item_id")
	})
	if err != nil {
		return err
	}

	return run(ctx,
		`insert into tax_lines (order_id, order_item_id, name, amount, created_at, updated_at)
			select o.id, i.id, 'Tax', i.tax, o.created_at at time zone 'UTC', o.created_at at time zone 'UTC'
			from orders o join order_items i on i.order_id = o.id where o.source = 'online' and i.tax <> 0 order by i.id`,
		`insert into tax_lines (order_id, name, amount, created_at, updated_at)
			select o.id, 'Tax', o.tax_total - i.tax, o.created_at at time zone 'UTC', o.created_at at time zone 'UTC'
			from orders o join (select order_id, sum(tax) as tax from order_items group by order_id) i on i.order_id = o.id
			where o.source = 'online' and o.tax_total <> i.tax order by o.id`,
	)
}

func createDiscountCodes(ctx context.Context) error {
	err := schema.Create(ctx, "discount_codes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("discount_id").Constrained().CascadeOnDelete()
		table.String("code").Unique()
		table.Integer("used_count").Default(0)
		table.TimestampsTZ()
		table.Index("discount_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "order_discounts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("order_id").Constrained().RestrictOnDelete()
		table.ForeignID("discount_id").Nullable().Constrained().NullOnDelete()
		// A discount that a shopper didn't have to ask for has no code...
		table.String("code").Default("")
		table.String("title").Default("")
		table.BigInteger("amount")
		table.TimestampsTZ()
		table.Index("order_id")
		table.Index("discount_id")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "discounts", func(table *schema.Blueprint) { table.String("title").Default("") })
	if err != nil {
		return err
	}

	return run(ctx,
		"update discounts set title = code",
		`insert into discount_codes (discount_id, code, used_count, created_at, updated_at)
			select id, code, used_count, created_at at time zone 'UTC', updated_at at time zone 'UTC' from discounts order by id`,
		`insert into order_discounts (order_id, discount_id, code, title, amount, created_at, updated_at)
			select o.id, d.id, o.discount_code, coalesce(d.title, o.discount_code), o.discount_total,
				o.created_at at time zone 'UTC', o.created_at at time zone 'UTC'
			from orders o left join discounts d on o.source = 'online' and d.code = o.discount_code
			where o.discount_code <> '' or o.discount_total > 0 order by o.id`,
		"alter table discounts drop column code",
		"alter table orders drop column discount_code",
	)
}

func createCustomerAddressesTable(ctx context.Context) error {
	err := schema.Create(ctx, "customer_addresses", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("customer_id").Constrained().CascadeOnDelete()
		for _, column := range []string{
			"first_name", "last_name", "company", "address1", "address2", "city", "region", "postal_code", "country", "phone",
		} {
			table.String(column).Default("")
		}
		table.Boolean("is_default").Default(false)
		table.TimestampsTZ()
		table.Index("customer_id")
	})
	if err != nil {
		return err
	}

	return run(ctx,
		"create unique index customer_addresses_default_unique on customer_addresses (customer_id) where is_default",
		`insert into customer_addresses (customer_id, first_name, last_name, company, address1, address2, city, region, postal_code, country, phone,
				is_default, created_at, updated_at)
			select id, coalesce(address->>'first_name', ''), coalesce(address->>'last_name', ''), coalesce(address->>'company', ''),
				coalesce(address->>'address1', ''), coalesce(address->>'address2', ''), coalesce(address->>'city', ''),
				coalesce(address->>'region', ''), coalesce(address->>'postal_code', ''), coalesce(address->>'country', ''),
				coalesce(address->>'phone', ''), true, created_at at time zone 'UTC', updated_at at time zone 'UTC'
			from customers
			where concat(address->>'address1', address->>'address2', address->>'city', address->>'region', address->>'postal_code', address->>'country') <> ''
			order by id`,
		"alter table customers drop column address",
	)
}

func addPropertiesToCartItems(ctx context.Context) error {
	err := schema.Alter(ctx, "cart_items", func(table *schema.Blueprint) {
		table.JSONB("properties").Default("[]")
		table.DropUnique("cart_items_cart_id_variant_id_unique")
	})
	if err != nil {
		return err
	}

	// The properties can be longer than an index entry, so their hash stands in for them...
	return run(ctx, "create unique index cart_items_line_unique on cart_items (cart_id, variant_id, md5(properties::text))")
}

func addKindToInventoryMovements(ctx context.Context) error {
	err := schema.Alter(ctx, "inventory_movements", func(table *schema.Blueprint) {
		table.String("kind").Default("adjusted")
		table.ForeignID("order_id").Nullable().Constrained().RestrictOnDelete()
		table.ForeignID("fulfillment_id").Nullable().Constrained().RestrictOnDelete()
		table.ForeignID("refund_id").Nullable().Constrained().RestrictOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("reason").Default("").Change()
	})
	if err != nil {
		return err
	}

	return run(ctx,
		`update inventory_movements m set order_id = i.order_id
			from allocations a join order_items i on i.id = a.order_item_id
			where a.id = case when m.key ~ '^((reserve|cancel|download)|(fulfill|refund):\d+):\d+$' then substring(m.key from '\d+$')::bigint end`,
		`update inventory_movements m set order_id = i.order_id
			from order_items i where i.id = substring(m.key from '^refund:\d+:returned:(\d+)$')::bigint`,
		`update inventory_movements m set fulfillment_id = f.id
			from fulfillments f where f.id = substring(m.key from '^fulfill:(\d+):\d+$')::bigint`,
		`update inventory_movements m set refund_id = r.id
			from refunds r where r.id = substring(m.key from '^refund:(\d+):')::bigint`,
		`update inventory_movements set kind = case
				when key like 'reserve:%' then 'reserved'
				when key ~ '^(fulfill|download):' then 'sent'
				when key ~ '^refund:\d+:returned:' then 'returned'
				when key ~ '^(cancel|refund):' then 'released'
				when reason = 'sold in person' then 'sold'
				when reason in ('counted', 'counted in Square', 'first count from Square', 'imported', 'synced')
					or key like 'count:%' then 'counted'
				else 'adjusted'
			end`,
		"update inventory_movements set reason = '' where order_id is not null or reason in ('counted', 'adjusted', 'sold in person')",
		"alter table inventory_movements alter column kind drop default",
		`alter table inventory_movements add constraint inventory_movements_kind_check check (kind in
			('reserved', 'released', 'sent', 'returned', 'sold', 'counted', 'adjusted', 'received', 'transferred'))`,
	)
}

func indexForeignKeys(ctx context.Context) error {
	for table, columns := range map[string][]string{
		"orders":              {"customer_id"},
		"order_items":         {"variant_id"},
		"allocations":         {"variant_id", "location_id"},
		"cart_items":          {"variant_id"},
		"inventory_levels":    {"location_id"},
		"inventory_movements": {"location_id", "order_id"},
	} {
		err := schema.Alter(ctx, table, func(blueprint *schema.Blueprint) {
			for _, column := range columns {
				blueprint.Index(column)
			}
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// useTimeZones makes every moment say which time zone it is in, so that no
// program that reads the database has to know that they are all in UTC.
func useTimeZones(ctx context.Context) error {
	return run(ctx, `
		do $$
		declare changed record;
		begin
			for changed in
				select table_name, string_agg(format('alter column %I type timestamptz using %I at time zone ''UTC''', column_name, column_name), ', ') as columns
				from information_schema.columns join information_schema.tables using (table_schema, table_name)
				where table_schema = current_schema() and table_type = 'BASE TABLE' and data_type = 'timestamp without time zone'
				group by table_name order by table_name
			loop
				execute format('alter table %I %s', changed.table_name, changed.columns);
			end loop;
		end $$`)
}
