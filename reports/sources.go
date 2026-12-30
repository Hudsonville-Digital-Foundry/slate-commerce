package reports

import (
	"maps"
	"slices"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const productGroup = "Products and stock"

// settled finds the orders o whose money came in and that weren't canceled, in
// the store's currency.
const settled = "o.payment_status in ('paid', 'partially_refunded', 'refunded') and o.currency = {currency}"

// Of the items i that a customer kept, these are how many there are, and what
// they were sold for without tax. Some systems write a return as a sale at a
// price below zero, so what was moved then counts the other way.
const (
	keptUnits = "(i.quantity - i.removed_quantity - i.returned_quantity)"
	moved     = "(" + keptUnits + " * case when i.price < 0 then -1 else 1 end)"
	keptSales = "((i.price * i.quantity - i.discount - case when o.taxes_included then i.tax else 0 end) * " + keptUnits + "::numeric / nullif(i.quantity, 0))"
	costKnown = "o.currency = {currency} and i.cost is not null"
)

var (
	statuses = []Option{{"open", "Open"}, {"completed", "Completed"}, {"canceled", "Canceled"}}
	payment  = []Option{
		{"pending", "Payment pending"}, {"authorized", "Payment authorized"}, {"partially_paid", "Partly paid"}, {"paid", "Paid"},
		{"partially_refunded", "Partly refunded"}, {"refunded", "Refunded"}, {"voided", "Not charged"}, {"expired", "Not paid in time"},
	}
	fulfillment     = []Option{{"unfulfilled", "Not sent"}, {"partial", "Partly sent"}, {"fulfilled", "Sent"}}
	productStatuses = []Option{{"active", "Active"}, {"draft", "Draft"}, {"archived", "Archived"}}
	discountKinds   = []Option{{"percentage", "Percentage"}, {"fixed_amount", "Fixed amount"}, {"free_shipping", "Free shipping"}}
)

// ofOrder joins everything that says more about an order o.
var ofOrder = map[string]string{
	"customer":   "left join customers c on c.id = o.customer_id",
	"company":    "left join companies b on b.id = o.company_id",
	"store":      "left join stores s on s.id = o.store_id",
	"connection": "left join sync_connections n on n.id = o.sync_connection_id",
	"staff":      "left join users u on u.id = o.placed_by_id",
}

func with(joins map[string]string, more map[string]string) map[string]string {
	all := maps.Clone(joins)
	maps.Copy(all, more)

	return all
}

// aboutOrder are the fields that sources share when their records have an order o.
var aboutOrder = []Field{
	{ID: "store", Name: "Store", Kind: Text, sql: "coalesce(nullif(s.name, ''), {first_store})", join: "store"},
	{ID: "number", Name: "Order number", Kind: Text, sql: "o.number"},
	{ID: "channel", Name: "Where it was sold", Kind: Text, sql: "case when n.name is not null then n.name when o.source = 'online' then 'Your website' when o.source = 'import' then 'Imported' else o.source end", join: "connection"},
	{ID: "status", Name: "Order status", Kind: Choice, Options: statuses, sql: "o.status"},
	{ID: "payment_status", Name: "Payment status", Kind: Choice, Options: payment, sql: "o.payment_status"},
	{ID: "country", Name: "Delivery country", Kind: Text, sql: "o.shipping_address->>'country'"},
	{ID: "region", Name: "Delivery state or region", Kind: Text, sql: "o.shipping_address->>'region'"},
	{ID: "customer", Name: "Customer", Kind: Text, sql: models.CustomerLabel, join: "customer", needs: access.ViewCustomers},
	{ID: "email", Name: "Customer's email", Kind: Text, sql: "o.email", needs: access.ViewCustomers},
	{ID: "company", Name: "Business account", Kind: Text, sql: "b.name", join: "company", needs: access.ViewCustomers},
	{ID: "staff", Name: "Entered by", Kind: Text, sql: "u.name", join: "staff"},
}

func orderFields(fields ...Field) []Field { return append(fields, aboutOrder...) }

// aboutProduct are the fields that sources share when their records have a
// product p and a variant v.
var aboutProduct = []Field{
	{ID: "type", Name: "Product type", Kind: Text, sql: "p.product_type", join: "product"},
	{ID: "vendor", Name: "Vendor", Kind: Text, sql: "p.vendor", join: "product"},
	{ID: "tags", Name: "Tags", Kind: List, sql: "select jsonb_array_elements_text(p.tags)", join: "product"},
	{ID: "collections", Name: "Collections", Kind: List, sql: "select g.title from collections g join collection_product gp on gp.collection_id = g.id where gp.product_id = p.id", join: "product"},
}

func productFields(fields ...Field) []Field { return append(fields, aboutProduct...) }

// Sources is everything that a report can be about.
var Sources = slices.Concat(shopSources, sendingSources, customerSources, counterSources, reachSources)

// shopSources are what every store has.
var shopSources = []Source{
	{
		ID: "orders", Name: "Orders", Help: "One row for each order that someone placed, whether it came from your website, a colleague, or another system.", Group: orderGroup,
		needs: access.ViewOrders, from: "orders o", joins: ofOrder, where: "o.status <> 'pending'", store: "o.store_id", currency: "o.currency", Date: "placed_at",
		tables: []string{"orders"},
		Figures: []Figure{
			{ID: "sales", Name: "Sales", Kind: Money, Adds: true, sql: "coalesce(sum(o.total - o.refunded_total) filter (where " + settled + "), 0)", needs: access.ViewSales},
			{ID: "orders", Name: "Paid orders", Kind: Number, Adds: true, sql: "count(*) filter (where o.payment_status in ('paid', 'partially_refunded', 'refunded') and o.status <> 'canceled')"},
			{ID: "placed", Name: "Orders placed", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "average", Name: "Average order", Kind: Money, sql: "avg(o.total - o.refunded_total) filter (where " + settled + " and o.status <> 'canceled')", needs: access.ViewSales},
			{ID: "customers", Name: "Customers who ordered", Kind: Number, sql: "count(distinct coalesce(nullif(lower(o.email), ''), o.customer_id::text))"},
			{ID: "refunded", Name: "Refunded", Kind: Money, Adds: true, sql: "coalesce(sum(o.refunded_total) filter (where " + settled + "), 0)", needs: access.ViewSales},
			{ID: "to_send", Name: "Orders to send", Kind: Number, Adds: true, sql: "count(*) filter (where o.status = 'open' and o.source = 'online' and o.fulfillment_status <> 'fulfilled' and (o.payment_status in ('paid', 'partially_refunded') or o.payment_status = 'pending' and o.due_at > o.placed_at))"},
		},
		Fields: orderFields(
			Field{ID: "placed_at", Name: "Placed", Kind: Time, sql: "o.placed_at"},
			Field{ID: "paid_at", Name: "Paid on", Kind: Time, sql: "o.paid_at"},
			Field{ID: "canceled_at", Name: "Canceled on", Kind: Time, sql: "o.canceled_at"},
			Field{ID: "due_at", Name: "Payment due", Kind: Time, sql: "o.due_at"},
			Field{ID: "total", Name: "Total", Kind: Money, sql: "o.total", totals: access.ViewSales},
			Field{ID: "subtotal", Name: "Items before discounts", Kind: Money, sql: "o.subtotal", totals: access.ViewSales},
			Field{ID: "discount_total", Name: "Discounts", Kind: Money, sql: "o.discount_total", totals: access.ViewSales},
			Field{ID: "shipping_total", Name: "Delivery", Kind: Money, sql: "o.shipping_total", totals: access.ViewSales},
			Field{ID: "tax_total", Name: "Tax", Kind: Money, sql: "o.tax_total", totals: access.ViewSales},
			Field{ID: "tip_total", Name: "Tips", Kind: Money, sql: "o.tip_total", totals: access.ViewSales},
			Field{ID: "refunded_total", Name: "Refunded", Kind: Money, sql: "o.refunded_total", totals: access.ViewSales},
			Field{ID: "fulfillment_status", Name: "Sent or not", Kind: Choice, Options: fulfillment, sql: "o.fulfillment_status"},
			Field{ID: "shipping_method", Name: "Delivery method", Kind: Text, sql: "o.shipping_method"},
			Field{ID: "city", Name: "Delivery city", Kind: Text, sql: "o.shipping_address->>'city'"},
			Field{ID: "returning", Name: "Ordered before", Kind: YesNo, sql: "exists (select 1 from orders x where x.customer_id = o.customer_id and x.placed_at < o.placed_at and x.paid_at is not null)"},
			Field{ID: "subscription", Name: "From a subscription", Kind: YesNo, sql: "o.subscription_id is not null"},
			Field{ID: "attention", Name: "Needs a look", Kind: Text, sql: "o.attention"},
			Field{ID: "po_number", Name: "PO number", Kind: Text, sql: "o.po_number"},
		),
	},
	{
		ID: "items", Name: "Items sold", Help: "One row for each line of an order. This is where you see what sells.", Group: orderGroup,
		needs: access.ViewOrders, from: "order_items i join orders o on o.id = i.order_id", store: "o.store_id", currency: "o.currency", Date: "placed_at",
		joins:  with(ofOrder, map[string]string{"product": "left join products p on p.id = i.product_id"}),
		where:  "o.payment_status in ('paid', 'partially_refunded', 'refunded') and o.status <> 'canceled'",
		tables: []string{"order_items", "orders"},
		Figures: []Figure{
			{ID: "units", Name: "Units sold", Kind: Number, Adds: true, sql: "coalesce(sum(" + moved + "), 0)"},
			{ID: "sales", Name: "Item sales", Kind: Money, Adds: true, sql: "coalesce(sum((i.price * i.quantity - i.discount) * (i.quantity - i.removed_quantity - i.returned_quantity)::numeric / nullif(i.quantity, 0)) filter (where o.currency = {currency}), 0)", needs: access.ViewSales},
			{ID: "returned", Name: "Units returned", Kind: Number, Adds: true, sql: "coalesce(sum(i.returned_quantity), 0)"},
			{ID: "orders", Name: "Orders with it", Kind: Number, sql: "count(distinct i.order_id)"},
			{ID: "price", Name: "Average price", Kind: Money, sql: "sum((i.price * i.quantity - i.discount)) filter (where o.currency = {currency}) / nullif(sum(i.quantity) filter (where o.currency = {currency}), 0)", needs: access.ViewSales},
			{ID: "cost", Name: "What they cost you", Kind: Money, Adds: true, sql: "coalesce(sum(i.cost * " + moved + ") filter (where " + costKnown + "), 0)", needs: access.ViewCosts},
			{ID: "profit", Name: "Profit", Kind: Money, Adds: true, sql: "coalesce(sum(" + keptSales + " - i.cost * " + moved + ") filter (where " + costKnown + "), 0)", needs: access.ViewCosts, also: access.ViewSales},
			{ID: "margin", Name: "Margin", Kind: Percent, sql: "100 * sum(" + keptSales + " - i.cost * " + moved + ") filter (where " + costKnown + ") / nullif(sum(" + keptSales + ") filter (where " + costKnown + "), 0)", needs: access.ViewCosts, also: access.ViewSales},
			{ID: "costed", Name: "Cost known", Kind: Percent, sql: "100 * coalesce(sum(" + keptSales + ") filter (where " + costKnown + "), 0) / nullif(sum(" + keptSales + ") filter (where o.currency = {currency}), 0)", needs: access.ViewCosts, also: access.ViewSales},
		},
		Fields: orderFields(append([]Field{
			{ID: "placed_at", Name: "Ordered", Kind: Time, sql: "o.placed_at"},
			{ID: "product", Name: "Product", Kind: Text, sql: "i.title"},
			{ID: "variant", Name: "Variant", Kind: Text, sql: "i.variant_title"},
			{ID: "sku", Name: "SKU", Kind: Text, sql: "i.sku"},
			{ID: "quantity", Name: "Quantity", Kind: Number, sql: "i.quantity"},
			{ID: "unit_price", Name: "Price each", Kind: Money, sql: "i.price"},
			{ID: "unit_cost", Name: "Cost each", Kind: Money, sql: "i.cost", needs: access.ViewCosts},
			{ID: "discount", Name: "Discount", Kind: Money, sql: "i.discount", totals: access.ViewSales},
			{ID: "tax", Name: "Tax", Kind: Money, sql: "i.tax", totals: access.ViewSales},
			{ID: "total", Name: "Line total with tax", Kind: Money, sql: "i.total", totals: access.ViewSales},
		}, aboutProduct...)...),
	},
	{
		ID: "payments", Name: "Payments", Help: "One row for each payment, with how it was paid.", Group: orderGroup,
		needs: access.ViewOrders, from: "payments m join orders o on o.id = m.order_id", joins: ofOrder, store: "o.store_id", currency: "m.currency", Date: "paid_at",
		where:  "m.status = 'paid'",
		tables: []string{"payments", "orders"},
		Figures: []Figure{
			{ID: "amount", Name: "Paid", Kind: Money, Adds: true, sql: "coalesce(sum(m.amount) filter (where m.currency = {currency}), 0)", needs: access.ViewSales},
			{ID: "payments", Name: "Payments", Kind: Number, Adds: true, sql: "count(*)"},
		},
		Fields: orderFields(
			Field{ID: "paid_at", Name: "Paid on", Kind: Time, sql: "coalesce(m.paid_at, m.created_at)"},
			Field{ID: "provider", Name: "Paid with", Kind: Text, sql: "initcap(replace(m.provider, '_', ' '))"},
			Field{ID: "amount", Name: "Amount", Kind: Money, sql: "m.amount", totals: access.ViewSales},
			Field{ID: "note", Name: "Note", Kind: Text, sql: "m.note"},
		),
	},
	{
		ID: "refunds", Name: "Refunds", Help: "One row for each refund, with the reason that was given.", Group: orderGroup,
		needs: access.ViewOrders, from: "refunds r join orders o on o.id = r.order_id", store: "o.store_id", currency: "o.currency", Date: "refunded_at",
		joins:  with(ofOrder, map[string]string{"refunder": "left join users w on w.id = r.user_id"}),
		where:  "r.status <> 'failed'",
		tables: []string{"refunds", "orders"},
		Figures: []Figure{
			{ID: "amount", Name: "Refunded", Kind: Money, Adds: true, sql: "coalesce(sum(r.amount) filter (where o.currency = {currency}), 0)", needs: access.ViewSales},
			{ID: "refunds", Name: "Refunds", Kind: Number, Adds: true, sql: "count(*)"},
		},
		Fields: orderFields(
			Field{ID: "refunded_at", Name: "Refunded on", Kind: Time, sql: "r.created_at"},
			Field{ID: "reason", Name: "Reason", Kind: Text, sql: "r.reason"},
			Field{ID: "amount", Name: "Amount", Kind: Money, sql: "r.amount", totals: access.ViewSales},
			Field{ID: "as_credit", Name: "Given as store credit", Kind: YesNo, sql: "r.as_credit"},
			Field{ID: "refunder", Name: "Refunded by", Kind: Text, sql: "w.name", join: "refunder"},
		),
	},
	{
		ID: "products", Name: "Products", Help: "One row for each variant you have now, with its price and stock.", Group: productGroup,
		needs: access.ViewProducts, from: "variants v join products p on p.id = v.product_id", where: "v.deleted_at is null and p.deleted_at is null",
		joins: map[string]string{
			"product": "",
			"stock":   "left join (select variant_id, sum(on_hand) as on_hand, sum(committed) as committed, sum(on_hand) filter (where not bundled) as own from stock_levels group by variant_id) l on l.variant_id = v.id and v.track_inventory",
			"last":    "left join (select i.variant_id, max(o.placed_at) as at from order_items i join orders o on o.id = i.order_id where o.paid_at is not null and o.status <> 'canceled' group by i.variant_id) z on z.variant_id = v.id",
		},
		tables: []string{"variants", "products", "inventory_levels", "bundle_items", "order_items", "collection_product"},
		Figures: []Figure{
			{ID: "variants", Name: "Variants", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "products", Name: "Products", Kind: Number, sql: "count(distinct p.id)"},
			{ID: "available", Name: "Units available", Kind: Number, Adds: true, sql: "coalesce(sum(l.on_hand - l.committed), 0)", join: "stock", needs: access.ViewInventory},
			{ID: "value", Name: "Stock at its selling price", Kind: Money, Adds: true, sql: "coalesce(sum(greatest(l.own, 0) * v.price), 0)", join: "stock", needs: access.ViewInventory},
			{ID: "cost", Name: "Stock at what it cost you", Kind: Money, Adds: true, sql: "coalesce(sum(greatest(l.own, 0) * v.cost), 0)", join: "stock", needs: access.ViewInventory, also: access.ViewCosts},
			{ID: "uncosted", Name: "Variants without a cost", Kind: Number, Adds: true, sql: "count(*) filter (where v.cost is null)", needs: access.ViewCosts},
			{ID: "sold_out", Name: "Variants sold out", Kind: Number, Adds: true, sql: "count(*) filter (where v.track_inventory and not v.made_to_order and coalesce(l.on_hand - l.committed, 0) <= 0)", join: "stock", needs: access.ViewInventory},
		},
		Fields: productFields(
			Field{ID: "product", Name: "Product", Kind: Text, sql: "p.title"},
			Field{ID: "variant", Name: "Variant", Kind: Text, sql: "case when jsonb_array_length(v.option_values) > 0 then v.title end"},
			Field{ID: "sku", Name: "SKU", Kind: Text, sql: "v.sku"},
			Field{ID: "barcode", Name: "Barcode", Kind: Text, sql: "v.barcode"},
			Field{ID: "status", Name: "Status", Kind: Choice, Options: productStatuses, sql: "p.status"},
			Field{ID: "price", Name: "Price", Kind: Money, sql: "v.price"},
			Field{ID: "compare_at_price", Name: "Compare-at price", Kind: Money, sql: "v.compare_at_price"},
			Field{ID: "cost", Name: "Cost", Kind: Money, sql: "v.cost", needs: access.ViewCosts},
			Field{ID: "available", Name: "Available", Kind: Number, sql: "case when v.track_inventory then coalesce(l.on_hand - l.committed, 0) end", join: "stock", needs: access.ViewInventory},
			Field{ID: "on_hand", Name: "On hand", Kind: Number, sql: "case when v.track_inventory then coalesce(l.on_hand, 0) end", join: "stock", needs: access.ViewInventory},
			Field{ID: "tracked", Name: "Stock is counted", Kind: YesNo, sql: "v.track_inventory"},
			Field{ID: "made_to_order", Name: "Made to order once it runs out", Kind: YesNo, sql: "v.made_to_order"},
			Field{ID: "last_sold", Name: "Last sold", Kind: Time, sql: "z.at", join: "last"},
			Field{ID: "created_at", Name: "Added", Kind: Time, sql: "p.created_at"},
			Field{ID: "updated_at", Name: "Changed", Kind: Time, sql: "greatest(p.updated_at, v.updated_at)"},
		),
	},
	{
		ID: "stock", Name: "Stock by location", Help: "One row for each variant at each location, as it is now.", Group: productGroup,
		needs: access.ViewInventory, from: "stock_levels l join variants v on v.id = l.variant_id join products p on p.id = v.product_id join locations a on a.id = l.location_id",
		where:  "v.deleted_at is null and p.deleted_at is null and a.deleted_at is null and v.track_inventory",
		joins:  map[string]string{"product": ""},
		tables: []string{"inventory_levels", "variants", "products", "locations", "bundle_items"},
		Figures: []Figure{
			{ID: "available", Name: "Units available", Kind: Number, Adds: true, sql: "coalesce(sum(l.on_hand - l.committed), 0)"},
			{ID: "on_hand", Name: "Units on hand", Kind: Number, Adds: true, sql: "coalesce(sum(l.on_hand), 0)"},
			{ID: "committed", Name: "Units promised to orders", Kind: Number, Adds: true, sql: "coalesce(sum(l.committed), 0)"},
			{ID: "value", Name: "Stock at its selling price", Kind: Money, Adds: true, sql: "coalesce(sum(greatest(l.on_hand, 0) * v.price) filter (where not l.bundled), 0)"},
			{ID: "cost", Name: "Stock at what it cost you", Kind: Money, Adds: true, sql: "coalesce(sum(greatest(l.on_hand, 0) * v.cost) filter (where not l.bundled), 0)", needs: access.ViewCosts},
			{ID: "variants", Name: "Variants", Kind: Number, sql: "count(distinct v.id)"},
		},
		Fields: productFields(
			Field{ID: "location", Name: "Location", Kind: Text, sql: "a.name"},
			Field{ID: "product", Name: "Product", Kind: Text, sql: "p.title"},
			Field{ID: "variant", Name: "Variant", Kind: Text, sql: "case when jsonb_array_length(v.option_values) > 0 then v.title end"},
			Field{ID: "sku", Name: "SKU", Kind: Text, sql: "v.sku"},
			Field{ID: "status", Name: "Status", Kind: Choice, Options: productStatuses, sql: "p.status"},
			Field{ID: "price", Name: "Price", Kind: Money, sql: "v.price"},
			Field{ID: "cost", Name: "Cost", Kind: Money, sql: "v.cost", needs: access.ViewCosts},
			Field{ID: "available", Name: "Available", Kind: Number, sql: "l.on_hand - l.committed"},
			Field{ID: "on_hand", Name: "On hand", Kind: Number, sql: "l.on_hand"},
			Field{ID: "committed", Name: "Promised to orders", Kind: Number, sql: "l.committed"},
		),
	},
	{
		ID: "stock_changes", Name: "Stock changes", Help: "One row each time that stock went up or down, with the reason.", Group: productGroup,
		needs: access.ViewInventory, from: "inventory_movements g", Date: "changed_at",
		joins: map[string]string{
			"product":  "join variants v on v.id = g.variant_id join products p on p.id = v.product_id",
			"location": "join locations a on a.id = g.location_id",
			"staff":    "left join users u on u.id = g.user_id",
		},
		where:  "g.on_hand_delta <> 0",
		tables: []string{"inventory_movements"},
		Figures: []Figure{
			{ID: "change", Name: "Change in units", Kind: Number, Adds: true, sql: "coalesce(sum(g.on_hand_delta), 0)"},
			{ID: "added", Name: "Units added", Kind: Number, Adds: true, sql: "coalesce(sum(g.on_hand_delta) filter (where g.on_hand_delta > 0), 0)"},
			{ID: "removed", Name: "Units taken off", Kind: Number, Adds: true, sql: "coalesce(-sum(g.on_hand_delta) filter (where g.on_hand_delta < 0), 0)"},
			{ID: "changes", Name: "Changes", Kind: Number, Adds: true, sql: "count(*)"},
		},
		Fields: productFields(
			Field{ID: "changed_at", Name: "Changed on", Kind: Time, sql: "g.created_at"},
			Field{ID: "kind", Name: "Kind of change", Kind: Choice, sql: "g.kind", Options: []Option{
				{"sent", "Sent"}, {"returned", "Returned"}, {"sold", "Sold elsewhere"}, {"counted", "Counted"},
				{"adjusted", "Adjusted"}, {"received", "Received"}, {"transferred", "Moved"},
			}},
			Field{ID: "reason", Name: "Reason", Kind: Text, sql: "g.reason"},
			Field{ID: "change", Name: "Change", Kind: Number, sql: "g.on_hand_delta"},
			Field{ID: "product", Name: "Product", Kind: Text, sql: "p.title", join: "product"},
			Field{ID: "sku", Name: "SKU", Kind: Text, sql: "v.sku", join: "product"},
			Field{ID: "location", Name: "Location", Kind: Text, sql: "a.name", join: "location"},
			Field{ID: "staff", Name: "Changed by", Kind: Text, sql: "u.name", join: "staff"},
		),
	},
	{
		ID: "customers", Name: "Customers", Help: "One row for each customer, with what they spent.", Group: customerGroup,
		needs: access.ViewCustomers, from: "customers c", Date: "created_at",
		joins: map[string]string{
			"company": "left join companies b on b.id = c.company_id",
			"orders":  "left join (select o.customer_id, sum(o.total - o.refunded_total) filter (where o.currency = {currency}) as spent, count(*) as orders, max(o.placed_at) as last, min(o.placed_at) as first from orders o where o.paid_at is not null and o.status <> 'canceled' and {stores} group by o.customer_id) h on h.customer_id = c.id",
			"address": "left join lateral (select d.country, d.region, d.city from customer_addresses d where d.customer_id = c.id order by d.is_default desc, d.id limit 1) d on true",
		},
		tables: []string{"customers", "orders", "customer_addresses"},
		Figures: []Figure{
			{ID: "customers", Name: "Customers", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "spent", Name: "Spent", Kind: Money, Adds: true, sql: "coalesce(sum(h.spent), 0)", join: "orders", needs: access.ViewSales},
			{ID: "average_spent", Name: "Average spent", Kind: Money, sql: "avg(h.spent)", join: "orders", needs: access.ViewSales},
			{ID: "store_credit", Name: "Store credit they have", Kind: Money, Adds: true, sql: "coalesce(sum(c.store_credit), 0)"},
		},
		Fields: []Field{
			{ID: "created_at", Name: "Customer since", Kind: Time, sql: "c.created_at"},
			{ID: "name", Name: "Name", Kind: Text, sql: "trim(c.first_name || ' ' || c.last_name)"},
			{ID: "number", Name: "Customer number", Kind: Number, sql: "c.id"},
			{ID: "email", Name: "Email", Kind: Text, sql: "c.email"},
			{ID: "phone", Name: "Phone", Kind: Text, sql: "c.phone"},
			{ID: "company", Name: "Business account", Kind: Text, sql: "b.name", join: "company"},
			{ID: "country", Name: "Country", Kind: Text, sql: "d.country", join: "address"},
			{ID: "region", Name: "State or region", Kind: Text, sql: "d.region", join: "address"},
			{ID: "city", Name: "City", Kind: Text, sql: "d.city", join: "address"},
			{ID: "tags", Name: "Tags", Kind: List, sql: "select jsonb_array_elements_text(c.tags)"},
			{ID: "orders", Name: "Orders", Kind: Number, sql: "coalesce(h.orders, 0)", join: "orders"},
			{ID: "spent", Name: "Spent", Kind: Money, sql: "coalesce(h.spent, 0)", join: "orders", totals: access.ViewSales},
			{ID: "last_order", Name: "Last order", Kind: Time, sql: "h.last", join: "orders"},
			{ID: "first_order", Name: "First order", Kind: Time, sql: "h.first", join: "orders"},
			{ID: "store_credit", Name: "Store credit", Kind: Money, sql: "c.store_credit"},
		},
	},
	{
		ID: "discounts", Name: "Discounts used", Help: "One row each time that an order got a discount.", Group: orderGroup,
		needs: access.ViewDiscounts, from: "order_discounts e join orders o on o.id = e.order_id", store: "o.store_id", currency: "o.currency", Date: "placed_at",
		joins:  with(ofOrder, map[string]string{"discount": "left join discounts k on k.id = e.discount_id"}),
		where:  "o.payment_status in ('paid', 'partially_refunded', 'refunded') and o.status <> 'canceled'",
		tables: []string{"order_discounts", "orders"},
		Figures: []Figure{
			{ID: "uses", Name: "Times used", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "amount", Name: "Discount given", Kind: Money, Adds: true, sql: "coalesce(sum(e.amount) filter (where o.currency = {currency}), 0)", needs: access.ViewSales},
		},
		Fields: orderFields(
			Field{ID: "placed_at", Name: "Used on", Kind: Time, sql: "o.placed_at"},
			Field{ID: "code", Name: "Code", Kind: Text, sql: "e.code"},
			Field{ID: "title", Name: "Discount", Kind: Text, sql: "e.title"},
			Field{ID: "kind", Name: "Kind", Kind: Choice, Options: discountKinds, sql: "k.kind", join: "discount"},
			Field{ID: "amount", Name: "Amount", Kind: Money, sql: "e.amount", totals: access.ViewSales},
		),
	},
}
