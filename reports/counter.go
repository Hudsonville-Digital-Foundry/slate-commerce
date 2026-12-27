package reports

import (
	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// counter is what goes on at the counter besides selling: things that a store
// buys, sells for someone else, or repairs.
const counterGroup = "At the counter"

var (
	payouts     = []Option{{"cash", "Cash"}, {"credit", "Store credit"}, {"check", "Check"}}
	tradeStates = []Option{{"offered", "Waiting for an answer"}, {"accepted", "Accepted"}, {"declined", "Declined"}}

	repairStates = []Option{
		{"received", "Received"}, {"estimated", "Waiting for approval"}, {"working", "Being repaired"}, {"waiting_for_parts", "Waiting for parts"},
		{"ready", "Ready"}, {"picked_up", "Picked up"}, {"canceled", "Canceled"},
	}
	repairLines   = []Option{{"labor", "Labor"}, {"part", "Part"}}
	repairMethods = []Option{{"cash", "Cash"}, {"check", "Check"}, {"register", "Register"}, {"credit", "Store credit"}, {"online", "Online"}}

	consignmentKinds = []Option{{"sale", "Sale"}, {"return", "Return"}, {"payout", "Payout"}, {"adjusted", "Correction"}}
	partOrderStates  = []Option{{"ordered", "Ordered"}, {"received", "Received"}, {"canceled", "Canceled"}}

	cardConditions = []Option{{"nm", "Near Mint"}, {"lp", "Lightly Played"}, {"mp", "Moderately Played"}, {"hp", "Heavily Played"}, {"dmg", "Damaged"}}
	lotStates      = []Option{{"open", "Open"}, {"sold", "Sold"}}
)

// ofRecord joins everything that says more about a record y from the counter.
var ofRecord = map[string]string{
	"customer": "left join customers c on c.id = y.customer_id",
	"store":    "left join stores s on s.id = y.store_id",
	"location": "left join locations a on a.id = y.location_id",
	"staff":    "left join users u on u.id = y.user_id",
}

// aboutStore, aboutCustomer and aboutPlace are the fields that a record y has
// when it belongs to a store, a customer c and a location a.
var (
	aboutStore    = Field{ID: "store", Name: "Store", Kind: Text, sql: "coalesce(nullif(s.name, ''), {first_store})", join: "store"}
	aboutPlace    = Field{ID: "location", Name: "Location", Kind: Text, sql: "a.name", join: "location"}
	aboutCustomer = []Field{
		{ID: "customer", Name: "Customer", Kind: Text, sql: models.CustomerLabel, join: "customer", needs: access.ViewCustomers},
		{ID: "email", Name: "Customer's email", Kind: Text, sql: "c.email", join: "customer", needs: access.ViewCustomers},
	}
)

func customerFields(fields ...Field) []Field {
	return append(append(fields, aboutCustomer...), aboutStore)
}

// What a repair y comes to, and what its customer paid of it.
const (
	repairTotal = "(coalesce(w.amount, 0) + case when y.taxes_included then 0 else y.tax_total end)"
	repairLeft  = "greatest(" + repairTotal + " - coalesce(d.amount, 0), 0)"
	repairOpen  = "y.status not in ('picked_up', 'canceled')"
	repairMoney = "left join (select repair_id, sum(price * quantity) as amount, sum(price * quantity) filter (where kind = 'labor') as labor, sum(price * quantity) filter (where kind = 'part') as parts from repair_items group by repair_id) w on w.repair_id = y.id " +
		"left join (select repair_id, sum(amount) as amount from repair_payments group by repair_id) d on d.repair_id = y.id"
)

// What the store gave for one of the items t of a trade-in y.
const tradePaid = "(case when y.payout = 'credit' then t.credit else t.cash end)"

const soldLot = "y.status = 'sold'"

var counterSources = []Source{
	{
		ID: "trade_ins", Name: "Trade-ins", Help: "One row for each offer to buy things from a customer.", Group: counterGroup, desk: "trade_ins",
		needs: access.ViewTradeIns, from: "trade_ins y", joins: ofRecord, store: "y.store_id", currency: "y.currency", Date: "created_at",
		tables: []string{"trade_ins"},
		Figures: []Figure{
			{ID: "trade_ins", Name: "Trade-ins", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "accepted", Name: "Trade-ins accepted", Kind: Number, Adds: true, sql: "count(*) filter (where y.status = 'accepted')"},
			{ID: "accepted_share", Name: "Accepted out of those answered", Kind: Percent, sql: "100.0 * count(*) filter (where y.status = 'accepted') / nullif(count(*) filter (where y.status in ('accepted', 'declined')), 0)"},
			{ID: "paid", Name: "Paid for trade-ins", Kind: Money, Adds: true, sql: "coalesce(sum(y.total) filter (where y.status = 'accepted' and y.currency = {currency}), 0)", needs: access.ViewCosts},
			{ID: "paid_credit", Name: "Paid in store credit", Kind: Money, Adds: true, sql: "coalesce(sum(y.total) filter (where y.status = 'accepted' and y.payout = 'credit' and y.currency = {currency}), 0)", needs: access.ViewCosts},
		},
		Fields: customerFields(
			Field{ID: "created_at", Name: "Offered on", Kind: Time, sql: "y.created_at"},
			Field{ID: "decided_at", Name: "Answered on", Kind: Time, sql: "y.decided_at"},
			Field{ID: "number", Name: "Trade-in number", Kind: Text, sql: "y.number"},
			Field{ID: "status", Name: "Status", Kind: Choice, Options: tradeStates, sql: "y.status"},
			Field{ID: "payout", Name: "Paid in", Kind: Choice, Options: payouts, sql: "nullif(y.payout, '')"},
			Field{ID: "total", Name: "Paid", Kind: Money, sql: "case when y.status = 'accepted' then y.total end", totals: access.ViewCosts},
			aboutPlace,
			Field{ID: "staff", Name: "Taken by", Kind: Text, sql: "u.name", join: "staff"},
		),
	},
	{
		ID: "trade_in_items", Name: "Items traded in", Help: "One row for each kind of thing that you bought from a customer.", Group: counterGroup, desk: "trade_ins",
		needs: access.ViewTradeIns, from: "trade_in_items t join trade_ins y on y.id = t.trade_in_id", joins: ofRecord, store: "y.store_id", currency: "y.currency", Date: "decided_at",
		where:  "y.status = 'accepted'",
		tables: []string{"trade_in_items", "trade_ins"},
		Figures: []Figure{
			{ID: "units", Name: "Units bought", Kind: Number, Adds: true, sql: "coalesce(sum(t.quantity), 0)"},
			{ID: "paid", Name: "Paid for them", Kind: Money, Adds: true, sql: "coalesce(sum(t.quantity * " + tradePaid + ") filter (where y.currency = {currency}), 0)", needs: access.ViewCosts},
			{ID: "worth", Name: "What they should sell for", Kind: Money, Adds: true, sql: "coalesce(sum(t.quantity * t.price) filter (where y.currency = {currency}), 0)"},
		},
		Fields: customerFields(
			Field{ID: "decided_at", Name: "Bought on", Kind: Time, sql: "coalesce(y.decided_at, y.created_at)"},
			Field{ID: "title", Name: "Item", Kind: Text, sql: "t.title"},
			Field{ID: "type", Name: "Product type", Kind: Text, sql: "t.product_type"},
			Field{ID: "condition", Name: "Condition", Kind: Text, sql: "t.condition"},
			Field{ID: "quantity", Name: "Quantity", Kind: Number, sql: "t.quantity"},
			Field{ID: "price", Name: "Selling price each", Kind: Money, sql: "t.price"},
			Field{ID: "paid", Name: "Paid each", Kind: Money, sql: tradePaid, totals: access.ViewCosts},
			Field{ID: "payout", Name: "Paid in", Kind: Choice, Options: payouts, sql: "nullif(y.payout, '')"},
			Field{ID: "number", Name: "Trade-in number", Kind: Text, sql: "y.number"},
			aboutPlace,
			Field{ID: "staff", Name: "Taken by", Kind: Text, sql: "u.name", join: "staff"},
		),
	},
	{
		ID: "consigned", Name: "Consigned items", Help: "One row for each kind of thing that you sell for someone else.", Group: counterGroup, desk: "consignment",
		needs: access.ViewConsignment, from: "consignment_items t join consignments y on y.id = t.consignment_id", joins: ofRecord, store: "y.store_id", currency: "y.currency", Date: "created_at",
		tables: []string{"consignment_items", "consignments"},
		Figures: []Figure{
			{ID: "units", Name: "Units taken in", Kind: Number, Adds: true, sql: "coalesce(sum(t.quantity), 0)"},
			{ID: "sold", Name: "Units sold", Kind: Number, Adds: true, sql: "coalesce(sum(t.sold_quantity), 0)"},
			{ID: "left", Name: "Units left to sell", Kind: Number, Adds: true, sql: "coalesce(sum(t.quantity - t.sold_quantity - t.returned_quantity), 0)"},
			{ID: "worth", Name: "What's left, at its first price", Kind: Money, Adds: true, sql: "coalesce(sum((t.quantity - t.sold_quantity - t.returned_quantity) * t.price) filter (where y.currency = {currency}), 0)"},
			{ID: "sold_share", Name: "Sold out of those taken in", Kind: Percent, sql: "100.0 * sum(t.sold_quantity) / nullif(sum(t.quantity), 0)"},
		},
		Fields: customerFields(
			Field{ID: "created_at", Name: "Taken in on", Kind: Time, sql: "y.created_at"},
			Field{ID: "ends_at", Name: "Agreement ends", Kind: Time, sql: "y.ends_at"},
			Field{ID: "number", Name: "Agreement number", Kind: Text, sql: "y.number"},
			Field{ID: "title", Name: "Item", Kind: Text, sql: "t.title"},
			Field{ID: "type", Name: "Product type", Kind: Text, sql: "t.product_type"},
			Field{ID: "condition", Name: "Condition", Kind: Text, sql: "t.condition"},
			Field{ID: "quantity", Name: "Taken in", Kind: Number, sql: "t.quantity"},
			Field{ID: "sold", Name: "Sold", Kind: Number, sql: "t.sold_quantity"},
			Field{ID: "returned", Name: "Given back", Kind: Number, sql: "t.returned_quantity"},
			Field{ID: "left", Name: "Left", Kind: Number, sql: "t.quantity - t.sold_quantity - t.returned_quantity"},
			Field{ID: "price", Name: "First price", Kind: Money, sql: "t.price"},
			Field{ID: "share", Name: "Owner's part", Kind: Percent, sql: "t.share_ppm / 10000.0"},
			aboutPlace,
			Field{ID: "staff", Name: "Taken in by", Kind: Text, sql: "u.name", join: "staff"},
		),
	},
	{
		ID: "consignment_money", Name: "Money for consignment owners", Help: "One row each time that what you owe an owner changed: a sale, a return, or a payout.", Group: counterGroup, desk: "consignment",
		needs: access.ViewConsignment, from: "consignment_entries y", store: "y.store_id", Date: "happened_at",
		joins: map[string]string{
			"customer": ofRecord["customer"], "store": ofRecord["store"], "staff": ofRecord["staff"],
			"item": "left join consignment_items t on t.id = y.consignment_item_id",
		},
		tables: []string{"consignment_entries"},
		Figures: []Figure{
			{ID: "earned", Name: "Earned by owners", Kind: Money, Adds: true, sql: "coalesce(sum(y.amount) filter (where y.kind <> 'payout'), 0)", needs: access.ViewSales},
			{ID: "paid", Name: "Paid to owners", Kind: Money, Adds: true, sql: "coalesce(-sum(y.amount) filter (where y.kind = 'payout'), 0)", needs: access.ViewSales},
			{ID: "owed", Name: "Change in what you owe", Kind: Money, Adds: true, sql: "coalesce(sum(y.amount), 0)", needs: access.ViewSales},
			{ID: "units", Name: "Units sold", Kind: Number, Adds: true, sql: "coalesce(sum(y.quantity) filter (where y.kind in ('sale', 'return')), 0)"},
		},
		Fields: customerFields(
			Field{ID: "happened_at", Name: "Date", Kind: Time, sql: "y.happened_at"},
			Field{ID: "payable_at", Name: "Counts from", Kind: Time, sql: "y.payable_at"},
			Field{ID: "kind", Name: "Kind", Kind: Choice, Options: consignmentKinds, sql: "y.kind"},
			Field{ID: "amount", Name: "Amount", Kind: Money, sql: "y.amount", totals: access.ViewSales},
			Field{ID: "quantity", Name: "Quantity", Kind: Number, sql: "y.quantity"},
			Field{ID: "title", Name: "Item", Kind: Text, sql: "t.title", join: "item"},
			Field{ID: "note", Name: "Note", Kind: Text, sql: "y.note"},
			Field{ID: "staff", Name: "Entered by", Kind: Text, sql: "u.name", join: "staff"},
		),
	},
	{
		ID: "repairs", Name: "Repairs", Help: "One row for each device that you took in.", Group: counterGroup, desk: "repairs",
		needs: access.ViewRepairs, from: "repairs y", store: "y.store_id", currency: "y.currency", Date: "created_at",
		joins:  with(ofRecord, map[string]string{"technician": "left join users x on x.id = y.technician_id", "money": repairMoney}),
		tables: []string{"repairs", "repair_items", "repair_payments"},
		Figures: []Figure{
			{ID: "repairs", Name: "Repairs", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "open", Name: "Repairs still here", Kind: Number, Adds: true, sql: "count(*) filter (where " + repairOpen + ")"},
			{ID: "picked_up", Name: "Repairs picked up", Kind: Number, Adds: true, sql: "count(*) filter (where y.status = 'picked_up')"},
			{ID: "overdue", Name: "Repairs that are late", Kind: Number, Adds: true, sql: "count(*) filter (where " + repairOpen + " and y.status <> 'ready' and y.due_at < now())"},
			{ID: "total", Name: "What they come to", Kind: Money, Adds: true, sql: "coalesce(sum(" + repairTotal + ") filter (where y.status <> 'canceled' and y.currency = {currency}), 0)", join: "money", needs: access.ViewSales},
			{ID: "average", Name: "Average repair", Kind: Money, sql: "avg(" + repairTotal + ") filter (where y.status <> 'canceled' and y.currency = {currency})", join: "money", needs: access.ViewSales},
			{ID: "to_pay", Name: "Left to pay", Kind: Money, Adds: true, sql: "coalesce(sum(" + repairLeft + ") filter (where y.status <> 'canceled' and y.currency = {currency}), 0)", join: "money", needs: access.ViewSales},
		},
		Fields: customerFields(
			Field{ID: "created_at", Name: "Taken in on", Kind: Time, sql: "y.created_at"},
			Field{ID: "due_at", Name: "Due", Kind: Time, sql: "y.due_at"},
			Field{ID: "approved_at", Name: "Approved on", Kind: Time, sql: "y.approved_at"},
			Field{ID: "number", Name: "Repair number", Kind: Text, sql: "y.number"},
			Field{ID: "status", Name: "Status", Kind: Choice, Options: repairStates, sql: "y.status"},
			Field{ID: "device", Name: "Device", Kind: Text, sql: "y.device"},
			Field{ID: "serial", Name: "Serial number", Kind: Text, sql: "y.serial"},
			Field{ID: "problem", Name: "Problem", Kind: Text, sql: "y.problem"},
			Field{ID: "total", Name: "Total", Kind: Money, sql: repairTotal, join: "money", totals: access.ViewSales},
			Field{ID: "labor", Name: "Labor", Kind: Money, sql: "coalesce(w.labor, 0)", join: "money", totals: access.ViewSales},
			Field{ID: "parts", Name: "Parts", Kind: Money, sql: "coalesce(w.parts, 0)", join: "money", totals: access.ViewSales},
			Field{ID: "paid", Name: "Paid", Kind: Money, sql: "coalesce(d.amount, 0)", join: "money", totals: access.ViewSales},
			Field{ID: "to_pay", Name: "Left to pay", Kind: Money, sql: repairLeft, join: "money", totals: access.ViewSales},
			aboutPlace,
			Field{ID: "technician", Name: "Technician", Kind: Text, sql: "x.name", join: "technician"},
			Field{ID: "staff", Name: "Taken in by", Kind: Text, sql: "u.name", join: "staff"},
		),
	},
	{
		ID: "repair_lines", Name: "Repair parts and labor", Help: "One row for each part or job on a repair.", Group: counterGroup, desk: "repairs",
		needs: access.ViewRepairs, from: "repair_items t join repairs y on y.id = t.repair_id", store: "y.store_id", currency: "y.currency", Date: "created_at",
		joins:  with(ofRecord, map[string]string{"technician": "left join users x on x.id = y.technician_id", "variant": "left join variants v on v.id = t.variant_id"}),
		where:  "y.status <> 'canceled'",
		tables: []string{"repair_items", "repairs"},
		Figures: []Figure{
			{ID: "units", Name: "Units", Kind: Number, Adds: true, sql: "coalesce(sum(t.quantity), 0)"},
			{ID: "amount", Name: "Charged", Kind: Money, Adds: true, sql: "coalesce(sum(t.price * t.quantity) filter (where y.currency = {currency}), 0)", needs: access.ViewSales},
			{ID: "repairs", Name: "Repairs with it", Kind: Number, sql: "count(distinct t.repair_id)"},
		},
		Fields: customerFields(
			Field{ID: "created_at", Name: "Repair taken in on", Kind: Time, sql: "y.created_at"},
			Field{ID: "kind", Name: "Part or labor", Kind: Choice, Options: repairLines, sql: "t.kind"},
			Field{ID: "title", Name: "What it is", Kind: Text, sql: "t.title"},
			Field{ID: "sku", Name: "SKU", Kind: Text, sql: "v.sku", join: "variant"},
			Field{ID: "quantity", Name: "Quantity", Kind: Number, sql: "t.quantity"},
			Field{ID: "price", Name: "Price each", Kind: Money, sql: "t.price"},
			Field{ID: "number", Name: "Repair number", Kind: Text, sql: "y.number"},
			Field{ID: "status", Name: "Repair status", Kind: Choice, Options: repairStates, sql: "y.status"},
			Field{ID: "device", Name: "Device", Kind: Text, sql: "y.device"},
			aboutPlace,
			Field{ID: "technician", Name: "Technician", Kind: Text, sql: "x.name", join: "technician"},
		),
	},
	{
		ID: "repair_payments", Name: "Repair payments", Help: "One row for each payment on a repair. Money that you gave back is below zero.", Group: counterGroup, desk: "repairs",
		needs: access.ViewRepairs, from: "repair_payments t join repairs y on y.id = t.repair_id", store: "y.store_id", currency: "y.currency", Date: "paid_at",
		joins:  with(ofRecord, map[string]string{"cashier": "left join users x on x.id = t.user_id"}),
		tables: []string{"repair_payments", "repairs"},
		Figures: []Figure{
			{ID: "amount", Name: "Paid for repairs", Kind: Money, Adds: true, sql: "coalesce(sum(t.amount) filter (where y.currency = {currency}), 0)", needs: access.ViewSales},
			{ID: "payments", Name: "Payments", Kind: Number, Adds: true, sql: "count(*)"},
		},
		Fields: customerFields(
			Field{ID: "paid_at", Name: "Paid on", Kind: Time, sql: "t.paid_at"},
			Field{ID: "method", Name: "Paid with", Kind: Choice, Options: repairMethods, sql: "t.method"},
			Field{ID: "amount", Name: "Amount", Kind: Money, sql: "t.amount", totals: access.ViewSales},
			Field{ID: "note", Name: "Note", Kind: Text, sql: "t.note"},
			Field{ID: "number", Name: "Repair number", Kind: Text, sql: "y.number"},
			aboutPlace,
			Field{ID: "staff", Name: "Entered by", Kind: Text, sql: "x.name", join: "cashier"},
		),
	},
	{
		ID: "part_orders", Name: "Repair parts ordered", Help: "One row for each part on an order to a supplier.", Group: counterGroup, desk: "repairs",
		needs: access.ViewRepairs, from: "part_order_items t join part_orders y on y.id = t.part_order_id", Date: "created_at",
		joins: map[string]string{
			"location": ofRecord["location"], "staff": ofRecord["staff"],
			"supplier": "left join suppliers b on b.id = y.supplier_id",
			"variant":  "left join variants v on v.id = t.variant_id left join products p on p.id = v.product_id",
		},
		where:  "y.status <> 'canceled'",
		tables: []string{"part_order_items", "part_orders"},
		Figures: []Figure{
			{ID: "units", Name: "Units ordered", Kind: Number, Adds: true, sql: "coalesce(sum(t.quantity), 0)"},
			{ID: "waiting", Name: "Units still to come", Kind: Number, Adds: true, sql: "coalesce(sum(greatest(t.quantity - t.received_quantity, 0)) filter (where y.status = 'ordered'), 0)"},
			{ID: "cost", Name: "What they cost you", Kind: Money, Adds: true, sql: "coalesce(sum(t.quantity * t.cost), 0)", needs: access.ViewCosts},
		},
		Fields: []Field{
			{ID: "created_at", Name: "Ordered on", Kind: Time, sql: "y.created_at"},
			{ID: "number", Name: "Order number", Kind: Text, sql: "y.number"},
			{ID: "status", Name: "Status", Kind: Choice, Options: partOrderStates, sql: "y.status"},
			{ID: "supplier", Name: "Supplier", Kind: Text, sql: "b.name", join: "supplier"},
			{ID: "part", Name: "Part", Kind: Text, sql: "p.title", join: "variant"},
			{ID: "sku", Name: "SKU", Kind: Text, sql: "v.sku", join: "variant"},
			{ID: "quantity", Name: "Ordered", Kind: Number, sql: "t.quantity"},
			{ID: "received", Name: "Received", Kind: Number, sql: "t.received_quantity"},
			{ID: "cost", Name: "Cost each", Kind: Money, sql: "t.cost", needs: access.ViewCosts},
			aboutPlace,
			{ID: "staff", Name: "Ordered by", Kind: Text, sql: "u.name", join: "staff"},
		},
	},
	{
		ID: "singles", Name: "Singles", Help: "One row for each condition and finish of a card that you have a listing for, as it is now.", Group: counterGroup, desk: "singles",
		needs: access.ViewSingles, from: "card_variants t join cards k on k.id = t.card_id join variants v on v.id = t.variant_id join products p on p.id = v.product_id",
		where: "v.deleted_at is null and p.deleted_at is null",
		joins: map[string]string{
			"stock": "left join (select variant_id, sum(on_hand) as on_hand, sum(committed) as committed from inventory_levels group by variant_id) l on l.variant_id = v.id",
		},
		tables: []string{"card_variants", "cards", "variants", "products", "inventory_levels"},
		Figures: []Figure{
			{ID: "listings", Name: "Listings", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "cards", Name: "Different cards", Kind: Number, sql: "count(distinct k.id)"},
			{ID: "copies", Name: "Copies available", Kind: Number, Adds: true, sql: "coalesce(sum(l.on_hand - l.committed), 0)", join: "stock", needs: access.ViewInventory},
			{ID: "value", Name: "Copies at your price", Kind: Money, Adds: true, sql: "coalesce(sum(greatest(l.on_hand, 0) * v.price), 0)", join: "stock", needs: access.ViewInventory},
			{ID: "market", Name: "Copies at the market price", Kind: Money, Adds: true, sql: "coalesce(sum(greatest(l.on_hand, 0) * t.market_price), 0)", join: "stock", needs: access.ViewInventory},
		},
		Fields: []Field{
			{ID: "name", Name: "Card", Kind: Text, sql: "k.name"},
			{ID: "game", Name: "Game", Kind: Text, sql: "k.game_name"},
			{ID: "set", Name: "Set", Kind: Text, sql: "k.set_name"},
			{ID: "number", Name: "Number", Kind: Text, sql: "k.number"},
			{ID: "rarity", Name: "Rarity", Kind: Text, sql: "k.rarity"},
			{ID: "language", Name: "Language", Kind: Text, sql: "k.language"},
			{ID: "condition", Name: "Condition", Kind: Choice, Options: cardConditions, sql: "nullif(t.condition, '')"},
			{ID: "finish", Name: "Finish", Kind: Text, sql: "t.finish"},
			{ID: "grader", Name: "Graded by", Kind: Text, sql: "t.grader"},
			{ID: "grade", Name: "Grade", Kind: Text, sql: "t.grade"},
			{ID: "sku", Name: "SKU", Kind: Text, sql: "v.sku"},
			{ID: "price", Name: "Your price", Kind: Money, sql: "v.price"},
			{ID: "market_price", Name: "Market price", Kind: Money, sql: "t.market_price"},
			{ID: "against_market", Name: "Your price against the market", Kind: Percent, sql: "100.0 * v.price / nullif(t.market_price, 0)"},
			{ID: "priced_at", Name: "Market price from", Kind: Time, sql: "t.market_priced_at"},
			{ID: "follows", Name: "Follows the market", Kind: YesNo, sql: "t.follows_market"},
			{ID: "available", Name: "Available", Kind: Number, sql: "coalesce(l.on_hand - l.committed, 0)", join: "stock", needs: access.ViewInventory},
		},
	},
	{
		ID: "lots", Name: "Lots of cards", Help: "One row for each lot that you bought or sold.", Group: counterGroup, desk: "singles",
		needs: access.ViewSingles, also: access.ViewCosts, from: "lots y", store: "y.store_id", Date: "created_at",
		joins: map[string]string{
			"store": ofRecord["store"],
			"cards": "left join (select lot_id, sum(quantity) as cards, sum(bought) as bought, sum(quantity * value) as value from lot_cards group by lot_id) t on t.lot_id = y.id",
		},
		tables: []string{"lots", "lot_cards"},
		Figures: []Figure{
			{ID: "lots", Name: "Lots", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "cost", Name: "Paid for lots", Kind: Money, Adds: true, sql: "coalesce(sum(y.cost), 0)"},
			{ID: "sold", Name: "Lots sold for", Kind: Money, Adds: true, sql: "coalesce(sum(" + lotPrice + ") filter (where " + soldLot + "), 0)", join: "cards", needs: access.ViewSales},
			{ID: "cards", Name: "Cards in lots", Kind: Number, Adds: true, sql: "coalesce(sum(t.cards), 0)", join: "cards"},
		},
		Fields: []Field{
			{ID: "created_at", Name: "Made on", Kind: Time, sql: "y.created_at"},
			{ID: "sold_at", Name: "Sold on", Kind: Time, sql: "y.sold_at"},
			{ID: "name", Name: "Name", Kind: Text, sql: "y.name"},
			{ID: "status", Name: "Status", Kind: Choice, Options: lotStates, sql: "y.status"},
			{ID: "buyer", Name: "Buyer", Kind: Text, sql: "y.buyer"},
			{ID: "cost", Name: "Paid for it", Kind: Money, sql: "y.cost"},
			{ID: "sold", Name: "Sold for", Kind: Money, sql: "case when " + soldLot + " then " + lotPrice + " end", join: "cards", totals: access.ViewSales},
			{ID: "cards", Name: "Cards in it", Kind: Number, sql: "coalesce(t.cards, 0)", join: "cards"},
			{ID: "bought", Name: "Cards it came with", Kind: Number, sql: "coalesce(t.bought, 0)", join: "cards"},
			aboutStore,
		},
	},
}

// lotPrice is what a sold lot y went for.
const lotPrice = "coalesce(y.price, round(t.value * y.percent / 100.0))"
