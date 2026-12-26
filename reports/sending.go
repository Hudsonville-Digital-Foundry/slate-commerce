package reports

import "github.com/hudsonville-digital-foundry/slate-commerce/access"

const orderGroup = "Orders"

var printStates = []Option{
	{"held", "Waiting for you"}, {"waiting", "About to be queued"}, {"queued", "In the queue"}, {"printed", "Printed"}, {"failed", "Failed"},
	{"canceling", "Being canceled"}, {"canceled", "Canceled"},
}

// sendingSources are about what happens to an order o after it was paid.
var sendingSources = []Source{
	{
		ID: "taxes", Name: "Tax", Help: "One row for each tax on a paid order. Refunds aren't taken off, so check your payment service before you file.", Group: orderGroup,
		needs: access.ViewOrders, also: access.ViewSales, from: "tax_lines t join orders o on o.id = t.order_id", joins: ofOrder, store: "o.store_id", currency: "o.currency", Date: "placed_at",
		where:  "o.payment_status in ('paid', 'partially_refunded', 'refunded') and o.status <> 'canceled'",
		tables: []string{"tax_lines", "orders"},
		Figures: []Figure{
			{ID: "amount", Name: "Tax charged", Kind: Money, Adds: true, sql: "coalesce(sum(t.amount) filter (where o.currency = {currency}), 0)"},
			{ID: "orders", Name: "Orders with it", Kind: Number, sql: "count(distinct t.order_id)"},
		},
		Fields: orderFields(
			Field{ID: "placed_at", Name: "Ordered", Kind: Time, sql: "o.placed_at"},
			Field{ID: "name", Name: "Tax", Kind: Text, sql: "t.name"},
			Field{ID: "jurisdiction", Name: "Who it's for", Kind: Text, sql: "t.jurisdiction"},
			Field{ID: "rate", Name: "Rate", Kind: Percent, sql: "t.rate_ppm / 10000.0"},
			Field{ID: "amount", Name: "Amount", Kind: Money, sql: "t.amount"},
		),
	},
	{
		ID: "parcels", Name: "Parcels sent", Help: "One row for each parcel that you marked as sent.", Group: orderGroup,
		needs: access.ViewOrders, from: "fulfillments t join orders o on o.id = t.order_id", store: "o.store_id", Date: "sent_at",
		joins: with(ofOrder, map[string]string{
			"location": "left join locations a on a.id = t.location_id",
			"packer":   "left join users x on x.id = t.user_id",
			"units":    "left join (select fulfillment_id, sum(quantity) as units from fulfillment_items group by fulfillment_id) w on w.fulfillment_id = t.id",
		}),
		where:  "t.status = 'sent'",
		tables: []string{"fulfillments", "fulfillment_items", "orders"},
		Figures: []Figure{
			{ID: "parcels", Name: "Parcels", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "units", Name: "Units sent", Kind: Number, Adds: true, sql: "coalesce(sum(w.units), 0)", join: "units"},
			{ID: "orders", Name: "Orders", Kind: Number, sql: "count(distinct t.order_id)"},
			{ID: "days", Name: "Average days from order to parcel", Kind: Number, sql: "avg(extract(epoch from t.created_at - o.placed_at) / 86400)"},
		},
		Fields: orderFields(
			Field{ID: "sent_at", Name: "Sent on", Kind: Time, sql: "t.created_at"},
			Field{ID: "placed_at", Name: "Ordered", Kind: Time, sql: "o.placed_at"},
			Field{ID: "carrier", Name: "Carrier", Kind: Text, sql: "t.tracking_company"},
			Field{ID: "service", Name: "Service", Kind: Text, sql: "t.service"},
			Field{ID: "tracking", Name: "Tracking number", Kind: Text, sql: "t.tracking_number"},
			Field{ID: "units", Name: "Units", Kind: Number, sql: "coalesce(w.units, 0)", join: "units"},
			Field{ID: "days", Name: "Days after the order", Kind: Number, sql: "round((extract(epoch from t.created_at - o.placed_at) / 86400)::numeric, 1)"},
			Field{ID: "location", Name: "Sent from", Kind: Text, sql: "a.name", join: "location"},
			Field{ID: "packer", Name: "Sent by", Kind: Text, sql: "x.name", join: "packer"},
		),
	},
	{
		ID: "labels", Name: "Shipping labels", Help: "One row for each label that you bought and didn't get a refund for.", Group: orderGroup,
		needs: access.ViewOrders, from: "shipping_labels t join orders o on o.id = t.order_id", store: "o.store_id", currency: "t.currency", Date: "bought_at",
		joins: with(ofOrder, map[string]string{
			"location": "left join locations a on a.id = t.location_id",
			"buyer":    "left join users x on x.id = t.user_id",
		}),
		where:  "t.status = 'bought' and t.refund not in ('requested', 'pending', 'refunded') and not t.test",
		tables: []string{"shipping_labels", "orders"},
		Figures: []Figure{
			{ID: "labels", Name: "Labels", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "spent", Name: "Spent on labels", Kind: Money, Adds: true, sql: "coalesce(sum(t.amount) filter (where t.currency = {currency}), 0)", needs: access.ViewCosts},
			{ID: "average", Name: "Average label", Kind: Money, sql: "avg(t.amount) filter (where t.currency = {currency})", needs: access.ViewCosts},
		},
		Fields: orderFields(
			Field{ID: "bought_at", Name: "Bought on", Kind: Time, sql: "t.created_at"},
			Field{ID: "carrier", Name: "Carrier", Kind: Text, sql: "t.carrier"},
			Field{ID: "service", Name: "Service", Kind: Text, sql: "t.service"},
			Field{ID: "tracking", Name: "Tracking number", Kind: Text, sql: "t.tracking_number"},
			Field{ID: "amount", Name: "What it cost", Kind: Money, sql: "t.amount", totals: access.ViewCosts},
			Field{ID: "location", Name: "Sent from", Kind: Text, sql: "a.name", join: "location"},
			Field{ID: "buyer", Name: "Bought by", Kind: Text, sql: "x.name", join: "buyer"},
		),
	},
	{
		ID: "prints", Name: "3D prints", Help: "One row for each file that had to be printed for an order.", Group: orderGroup, desk: "bambuddy",
		needs: access.ViewPrints, from: "print_jobs t join orders o on o.id = t.order_id", store: "o.store_id", Date: "created_at",
		joins:  map[string]string{"item": "join order_items i on i.id = t.order_item_id", "store": ofOrder["store"]},
		tables: []string{"print_jobs", "orders"},
		Figures: []Figure{
			{ID: "prints", Name: "Prints", Kind: Number, Adds: true, sql: "coalesce(sum(t.prints) filter (where t.status <> 'canceled'), 0)"},
			{ID: "printed", Name: "Prints done", Kind: Number, Adds: true, sql: "coalesce(sum(t.printed), 0)"},
			{ID: "to_print", Name: "Prints to go", Kind: Number, Adds: true, sql: "coalesce(sum(greatest(t.prints - t.printed, 0)) filter (where t.status in ('held', 'waiting', 'queued', 'failed')), 0)"},
			{ID: "failed", Name: "Files that need you", Kind: Number, Adds: true, sql: "count(*) filter (where t.status in ('held', 'failed'))"},
		},
		Fields: []Field{
			{ID: "created_at", Name: "Added on", Kind: Time, sql: "t.created_at"},
			{ID: "file", Name: "File", Kind: Text, sql: "t.file_name"},
			{ID: "plate", Name: "Plate", Kind: Text, sql: "t.plate_name"},
			{ID: "printer", Name: "Printer", Kind: Text, sql: "t.printer"},
			{ID: "status", Name: "Status", Kind: Choice, Options: printStates, sql: "t.status"},
			{ID: "problem", Name: "Problem", Kind: Text, sql: "t.problem"},
			{ID: "prints", Name: "Prints", Kind: Number, sql: "t.prints"},
			{ID: "printed", Name: "Prints done", Kind: Number, sql: "t.printed"},
			{ID: "product", Name: "Product", Kind: Text, sql: "i.title", join: "item"},
			{ID: "number", Name: "Order number", Kind: Text, sql: "o.number"},
			aboutStore,
		},
	},
}
