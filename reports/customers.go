package reports

import "github.com/hudsonville-digital-foundry/slate-commerce/access"

const customerGroup = "Customers"

var (
	creditKinds = []Option{
		{"trade_in", "Trade-in"}, {"consignment", "Consignment"}, {"refund", "Refund"}, {"reward", "Reward"}, {"order", "Spent on an order"},
		{"released", "Back from an unpaid order"}, {"used", "Used at the counter"}, {"adjusted", "Correction"},
	}
	pointKinds = []Option{
		{"order", "Order"}, {"redeemed", "Redeemed"}, {"returned", "Returned a coupon"}, {"adjusted", "Correction"}, {"joined", "Joined"}, {"birthday", "Birthday"},
		{"referral", "Brought a friend"}, {"imported", "Brought from another system"},
	}
	subscriptionStates   = []Option{{"active", "Active"}, {"paused", "Paused"}, {"canceled", "Canceled"}}
	subscriptionTroubles = []Option{{"card", "The card was declined"}, {"goods", "Something is sold out"}, {"other", "Something else"}}
	admissions           = []Option{{"open", "Anyone can come"}, {"tickets", "With a ticket"}}
)

// monthly turns what a subscription y orders each time into what that is in an
// average month.
const monthly = "coalesce(w.amount, 0) * case y.unit when 'day' then 365.25 / 12 when 'week' then 365.25 / 84 when 'year' then 1.0 / 12 else 1 end / y.count"

// These are about a date d of an event e, whose article is f.
const (
	eventTitle    = "left join article_revisions q on q.id = f.current_revision_id"
	eventStore    = "left join stores s on s.id = f.store_id"
	seatsOfDate   = "coalesce(d.seats, e.seats)"
	ticketsOfDate = "left join (select b.event_date_id, count(*) as tickets, count(t.checked_in_at) as came from tickets t join bookings b on b.id = t.booking_id where t.canceled_at is null and b.status = 'confirmed' group by b.event_date_id) t on t.event_date_id = d.id"
)

var customerSources = []Source{
	{
		ID: "companies", Name: "Business accounts", Help: "One row for each business that buys from you.", Group: customerGroup, desk: "wholesale",
		needs: access.ViewWholesale, from: "companies b", Date: "created_at",
		joins: map[string]string{
			"prices": "left join price_lists l on l.id = b.price_list_id",
			"orders": "left join (select o.company_id, count(*) as orders, max(o.placed_at) as last, sum(o.total - o.refunded_total) filter (where " + settled + ") as spent, sum(o.total) filter (where o.payment_status = 'pending' and o.due_at is not null and o.currency = {currency}) as owed, sum(o.total) filter (where o.payment_status = 'pending' and o.due_at < now() and o.currency = {currency}) as late from orders o where o.company_id is not null and o.status not in ('pending', 'canceled') and {stores} group by o.company_id) h on h.company_id = b.id",
			"people": "left join (select company_id, count(*) as people from customers where company_id is not null group by company_id) n on n.company_id = b.id",
		},
		tables: []string{"companies", "orders", "customers", "price_lists"},
		Figures: []Figure{
			{ID: "companies", Name: "Business accounts", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "spent", Name: "Spent", Kind: Money, Adds: true, sql: "coalesce(sum(h.spent), 0)", join: "orders", needs: access.ViewSales},
			{ID: "owed", Name: "Left to pay on invoices", Kind: Money, Adds: true, sql: "coalesce(sum(h.owed), 0)", join: "orders", needs: access.ViewSales},
			{ID: "late", Name: "Invoices past their due date", Kind: Money, Adds: true, sql: "coalesce(sum(h.late), 0)", join: "orders", needs: access.ViewSales},
		},
		Fields: []Field{
			{ID: "created_at", Name: "Added", Kind: Time, sql: "b.created_at"},
			{ID: "name", Name: "Name", Kind: Text, sql: "b.name"},
			{ID: "prices", Name: "Price list", Kind: Text, sql: "l.name", join: "prices"},
			{ID: "payment_days", Name: "Days to pay", Kind: Number, sql: "nullif(b.payment_days, 0)"},
			{ID: "tax_exempt", Name: "Pays no tax", Kind: YesNo, sql: "b.tax_exempt"},
			{ID: "people", Name: "People", Kind: Number, sql: "coalesce(n.people, 0)", join: "people"},
			{ID: "orders", Name: "Orders", Kind: Number, sql: "coalesce(h.orders, 0)", join: "orders"},
			{ID: "last_order", Name: "Last order", Kind: Time, sql: "h.last", join: "orders"},
			{ID: "spent", Name: "Spent", Kind: Money, sql: "coalesce(h.spent, 0)", join: "orders", totals: access.ViewSales},
			{ID: "owed", Name: "Left to pay", Kind: Money, sql: "coalesce(h.owed, 0)", join: "orders", totals: access.ViewSales},
			{ID: "late", Name: "Past the due date", Kind: Money, sql: "coalesce(h.late, 0)", join: "orders", totals: access.ViewSales},
		},
	},
	{
		ID: "credit", Name: "Store credit", Help: "One row each time that a customer's store credit went up or down.", Group: customerGroup,
		needs: access.ViewCustomers, from: "credit_entries y", store: "y.store_id", Date: "happened_at",
		joins:  map[string]string{"customer": ofRecord["customer"], "store": ofRecord["store"], "staff": ofRecord["staff"]},
		tables: []string{"credit_entries"},
		Figures: []Figure{
			{ID: "given", Name: "Credit given", Kind: Money, Adds: true, sql: "coalesce(sum(y.amount) filter (where y.amount > 0), 0)"},
			{ID: "used", Name: "Credit used", Kind: Money, Adds: true, sql: "coalesce(-sum(y.amount) filter (where y.amount < 0), 0)"},
			{ID: "change", Name: "Change in store credit", Kind: Money, Adds: true, sql: "coalesce(sum(y.amount), 0)"},
		},
		Fields: customerFields(
			Field{ID: "happened_at", Name: "Date", Kind: Time, sql: "y.happened_at"},
			Field{ID: "kind", Name: "Reason", Kind: Choice, Options: creditKinds, sql: "y.kind"},
			Field{ID: "amount", Name: "Amount", Kind: Money, sql: "y.amount"},
			Field{ID: "note", Name: "Note", Kind: Text, sql: "y.note"},
			Field{ID: "staff", Name: "Entered by", Kind: Text, sql: "u.name", join: "staff"},
		),
	},
	{
		ID: "points", Name: "Reward points", Help: "One row each time that a customer earned or spent points.", Group: customerGroup, desk: "rewards",
		needs: access.ViewRewards, from: "points_entries y", store: "y.store_id", Date: "happened_at",
		joins: map[string]string{
			"customer": ofRecord["customer"], "store": ofRecord["store"], "staff": ofRecord["staff"],
			"reward": "left join rewards w on w.id = y.reward_id",
		},
		tables: []string{"points_entries"},
		Figures: []Figure{
			{ID: "earned", Name: "Points earned", Kind: Number, Adds: true, sql: "coalesce(sum(y.points) filter (where y.kind not in ('redeemed', 'returned')), 0)"},
			{ID: "redeemed", Name: "Points redeemed", Kind: Number, Adds: true, sql: "coalesce(-sum(y.points) filter (where y.kind in ('redeemed', 'returned')), 0)"},
			{ID: "rewards", Name: "Rewards given", Kind: Number, Adds: true, sql: "count(*) filter (where y.kind = 'redeemed') - count(*) filter (where y.kind = 'returned')"},
			{ID: "customers", Name: "Customers", Kind: Number, sql: "count(distinct y.customer_id)"},
		},
		Fields: customerFields(
			Field{ID: "happened_at", Name: "Date", Kind: Time, sql: "y.happened_at"},
			Field{ID: "kind", Name: "Reason", Kind: Choice, Options: pointKinds, sql: "y.kind"},
			Field{ID: "points", Name: "Points", Kind: Number, sql: "y.points"},
			Field{ID: "reward", Name: "Reward", Kind: Text, sql: "w.name", join: "reward"},
			Field{ID: "note", Name: "Note", Kind: Text, sql: "y.note"},
			Field{ID: "staff", Name: "Entered by", Kind: Text, sql: "u.name", join: "staff"},
		),
	},
	{
		ID: "subscriptions", Name: "Subscriptions", Help: "One row for each subscription that a customer started.", Group: customerGroup, desk: "subscriptions",
		needs: access.ViewSubscriptions, from: "subscriptions y", store: "y.store_id", currency: "y.currency", Date: "created_at",
		joins: map[string]string{
			"customer": ofRecord["customer"], "store": ofRecord["store"],
			"plan":   "left join subscription_plans l on l.id = y.subscription_plan_id",
			"items":  "left join (select subscription_id, sum(quantity) as units, sum(price * quantity) as amount from subscription_items group by subscription_id) w on w.subscription_id = y.id",
			"orders": "left join (select subscription_id, count(*) as orders, max(placed_at) as last from orders where subscription_id is not null and paid_at is not null group by subscription_id) h on h.subscription_id = y.id",
		},
		tables: []string{"subscriptions", "subscription_items", "subscription_plans", "orders"},
		Figures: []Figure{
			{ID: "subscriptions", Name: "Subscriptions", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "active", Name: "Active subscriptions", Kind: Number, Adds: true, sql: "count(*) filter (where y.status = 'active')"},
			{ID: "canceled", Name: "Canceled subscriptions", Kind: Number, Adds: true, sql: "count(*) filter (where y.status = 'canceled')"},
			{ID: "troubled", Name: "Subscriptions with a problem", Kind: Number, Adds: true, sql: "count(*) filter (where y.status = 'active' and y.trouble <> '')"},
			{ID: "monthly", Name: "Worth in an average month", Kind: Money, Adds: true, sql: "coalesce(sum(" + monthly + ") filter (where y.status = 'active' and y.currency = {currency}), 0)", join: "items", needs: access.ViewSales},
		},
		Fields: customerFields(
			Field{ID: "created_at", Name: "Started on", Kind: Time, sql: "y.created_at"},
			Field{ID: "next_at", Name: "Next order", Kind: Time, sql: "case when y.status = 'active' then y.next_at end"},
			Field{ID: "canceled_at", Name: "Canceled on", Kind: Time, sql: "y.canceled_at"},
			Field{ID: "status", Name: "Status", Kind: Choice, Options: subscriptionStates, sql: "y.status"},
			Field{ID: "trouble", Name: "Problem", Kind: Choice, Options: subscriptionTroubles, sql: "nullif(y.trouble, '')"},
			Field{ID: "plan", Name: "Plan", Kind: Text, sql: "l.name", join: "plan"},
			Field{ID: "every", Name: "How often", Kind: Text, sql: "'Every ' || case when y.count = 1 then y.unit else y.count || ' ' || y.unit || 's' end"},
			Field{ID: "units", Name: "Units each time", Kind: Number, sql: "coalesce(w.units, 0)", join: "items"},
			Field{ID: "amount", Name: "Items each time", Kind: Money, sql: "coalesce(w.amount, 0)", join: "items", totals: access.ViewSales},
			Field{ID: "orders", Name: "Orders so far", Kind: Number, sql: "coalesce(h.orders, 0)", join: "orders"},
			Field{ID: "country", Name: "Delivery country", Kind: Text, sql: "y.address->>'country'"},
			Field{ID: "region", Name: "Delivery state or region", Kind: Text, sql: "y.address->>'region'"},
		),
	},
	{
		ID: "event_dates", Name: "Events", Help: "One row for each date of an event.", Group: customerGroup, desk: "events",
		needs: access.ViewEvents, from: "event_dates d join events e on e.id = d.event_id join articles f on f.id = e.article_id", store: "f.store_id", Date: "starts_at",
		joins:  map[string]string{"title": eventTitle, "store": eventStore, "tickets": ticketsOfDate},
		where:  "d.canceled_at is null",
		tables: []string{"event_dates", "events", "articles", "tickets", "bookings"},
		Figures: []Figure{
			{ID: "dates", Name: "Dates", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "tickets", Name: "Tickets booked", Kind: Number, Adds: true, sql: "coalesce(sum(t.tickets), 0)", join: "tickets"},
			{ID: "came", Name: "People who came", Kind: Number, Adds: true, sql: "coalesce(sum(t.came), 0)", join: "tickets"},
			{ID: "seats", Name: "Seats", Kind: Number, Adds: true, sql: "coalesce(sum(" + seatsOfDate + "), 0)"},
			{ID: "full", Name: "Seats booked", Kind: Percent, sql: "100.0 * sum(t.tickets) filter (where " + seatsOfDate + " is not null) / nullif(sum(" + seatsOfDate + "), 0)", join: "tickets"},
			{ID: "average", Name: "Average tickets for each date", Kind: Number, sql: "avg(coalesce(t.tickets, 0))", join: "tickets"},
		},
		Fields: []Field{
			{ID: "starts_at", Name: "Starts", Kind: Time, sql: "d.starts_at"},
			{ID: "ends_at", Name: "Ends", Kind: Time, sql: "d.ends_at"},
			{ID: "event", Name: "Event", Kind: Text, sql: "q.title", join: "title"},
			{ID: "place", Name: "Place", Kind: Text, sql: "e.place"},
			{ID: "admission", Name: "Who can come", Kind: Choice, Options: admissions, sql: "e.admission"},
			{ID: "price", Name: "Ticket price", Kind: Money, sql: "e.price"},
			{ID: "seats", Name: "Seats", Kind: Number, sql: seatsOfDate},
			{ID: "tickets", Name: "Tickets booked", Kind: Number, sql: "coalesce(t.tickets, 0)", join: "tickets"},
			{ID: "came", Name: "People who came", Kind: Number, sql: "coalesce(t.came, 0)", join: "tickets"},
			aboutStore,
		},
	},
	{
		ID: "tickets", Name: "Event tickets", Help: "One row for each ticket that someone booked and didn't cancel.", Group: customerGroup, desk: "events",
		needs: access.ViewEvents, from: "tickets t join bookings b on b.id = t.booking_id join event_dates d on d.id = b.event_date_id join events e on e.id = d.event_id join articles f on f.id = e.article_id", store: "b.store_id", Date: "starts_at",
		joins:  map[string]string{"title": eventTitle, "store": eventStore},
		where:  "t.canceled_at is null and b.status = 'confirmed' and d.canceled_at is null",
		tables: []string{"tickets", "bookings", "event_dates", "events", "articles"},
		Figures: []Figure{
			{ID: "tickets", Name: "Tickets", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "came", Name: "People who came", Kind: Number, Adds: true, sql: "count(t.checked_in_at)"},
			{ID: "missed", Name: "People who didn't come", Kind: Number, Adds: true, sql: "count(*) filter (where t.checked_in_at is null and coalesce(d.ends_at, d.starts_at) < now())"},
			{ID: "bookings", Name: "Bookings", Kind: Number, sql: "count(distinct b.id)"},
		},
		Fields: []Field{
			{ID: "starts_at", Name: "Event starts", Kind: Time, sql: "d.starts_at"},
			{ID: "booked_at", Name: "Booked on", Kind: Time, sql: "b.created_at"},
			{ID: "came_at", Name: "Came in", Kind: Time, sql: "t.checked_in_at"},
			{ID: "event", Name: "Event", Kind: Text, sql: "q.title", join: "title"},
			{ID: "place", Name: "Place", Kind: Text, sql: "e.place"},
			{ID: "came", Name: "Did they come", Kind: YesNo, sql: "t.checked_in_at is not null"},
			{ID: "paid", Name: "With an order", Kind: YesNo, sql: "b.order_id is not null"},
			{ID: "customer", Name: "Booked by", Kind: Text, sql: "b.name", needs: access.ViewCustomers},
			{ID: "email", Name: "Email", Kind: Text, sql: "b.email", needs: access.ViewCustomers},
			aboutStore,
		},
	},
	{
		ID: "reviews", Name: "Reviews", Help: "One row for each review of a product.", Group: customerGroup,
		needs: access.ViewReviews, from: "reviews y", Date: "reviewed_at",
		joins:  map[string]string{"product": "join products p on p.id = y.product_id"},
		tables: []string{"reviews"},
		Figures: []Figure{
			{ID: "reviews", Name: "Reviews", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "rating", Name: "Average rating", Kind: Number, sql: "avg(y.rating) filter (where y.status <> 'rejected')"},
			{ID: "waiting", Name: "Waiting for you", Kind: Number, Adds: true, sql: "count(*) filter (where y.status = 'pending')"},
		},
		Fields: productFields(
			Field{ID: "reviewed_at", Name: "Written on", Kind: Time, sql: "y.reviewed_at"},
			Field{ID: "product", Name: "Product", Kind: Text, sql: "p.title", join: "product"},
			Field{ID: "rating", Name: "Stars", Kind: Number, sql: "y.rating"},
			Field{ID: "status", Name: "Status", Kind: Choice, Options: []Option{{"pending", "Waiting for you"}, {"published", "Published"}, {"rejected", "Rejected"}}, sql: "y.status"},
			Field{ID: "title", Name: "Title", Kind: Text, sql: "y.title"},
			Field{ID: "body", Name: "Review", Kind: Text, sql: "y.body"},
			Field{ID: "name", Name: "Written by", Kind: Text, sql: "y.name"},
			Field{ID: "bought", Name: "They bought it", Kind: YesNo, sql: "y.verified"},
			Field{ID: "answered", Name: "You answered", Kind: YesNo, sql: "y.reply <> ''"},
		),
	},
}
