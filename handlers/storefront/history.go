package storefront

import (
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/consignment"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	repairing "github.com/hudsonville-digital-foundry/slate-commerce/modules/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// mostPayouts is how many of the latest payouts a consignor sees.
const mostPayouts = 50

type repairSummary struct {
	Number    string     `json:"number"`
	Status    string     `json:"status"`
	Device    string     `json:"device"`
	Problem   string     `json:"problem"`
	CreatedAt time.Time  `json:"created_at"`
	DueAt     *time.Time `json:"due_at"`
	Currency  string     `json:"currency"`
	// Total is nil while the customer hasn't been told what it costs.
	Total *int64 `json:"total"`
	Paid  int64  `json:"paid"`
	// AmountDue is what they can pay right now.
	AmountDue int64 `json:"amount_due"`
	// URL is the page where they follow it, approve the price, and pay.
	URL string `json:"url"`
}

// IndexRepairs lists a customer's repairs. Their pages are gone while the
// store has repairs switched off, so then there are none.
func IndexRepairs(r *web.Request) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		on, err := module.Enabled(r, repairing.ID)
		if err != nil {
			return web.Fail(err)
		}

		query := model.Query[models.Repair]().With("items", "payments").
			WhereEq("customer_id", customer.ID).WhereEq("store_id", store.From(r).ID)
		if !on {
			query = query.WhereRaw("false")
		}

		found, err := query.OrderByDesc("id").Paginate(r, r.Page(20))
		if err != nil {
			return web.Fail(err)
		}

		summaries := []repairSummary{}
		for _, repair := range found.Items() {
			summary := repairSummary{
				Number: repair.Number, Status: repair.Status, Device: repair.Device, Problem: repair.Problem, CreatedAt: repair.CreatedAt,
				DueAt: repair.DueAt, Currency: repair.Currency, Paid: repair.Paid(), URL: repairs.URL(r, repair),
			}
			summary.AmountDue, _ = repairs.Due(repair)
			// Prices that staff are still working on aren't an estimate yet...
			if repair.Status != models.RepairReceived && repair.Status != models.RepairCanceled {
				summary.Total = new(repair.Total())
			}

			summaries = append(summaries, summary)
		}

		return web.JSON(page[repairSummary]{summaries, metaOf(found)})
	})
}

type tradeInSummary struct {
	Number    string     `json:"number"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	DecidedAt *time.Time `json:"decided_at"`
	Currency  string     `json:"currency"`
	// Cash and Credit are what the store offers for everything.
	Cash   int64 `json:"cash"`
	Credit int64 `json:"credit"`
	// Payout and Total are how and what the customer was paid, once they accepted.
	Payout string         `json:"payout"`
	Total  int64          `json:"total"`
	Items  []itemTradedIn `json:"items"`
}

type itemTradedIn struct {
	Title     string `json:"title"`
	Condition string `json:"condition"`
	Quantity  int64  `json:"quantity"`
	Cash      int64  `json:"cash"`
	Credit    int64  `json:"credit"`
}

// IndexTradeIns lists what a customer brought in to sell to this store. It
// leaves out the note and the prices that the store asks, which are for staff.
func IndexTradeIns(r *web.Request) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		found, err := model.Query[models.TradeIn]().With("items").
			WhereEq("customer_id", customer.ID).WhereEq("store_id", store.From(r).ID).
			OrderByDesc("id").Paginate(r, r.Page(20))
		if err != nil {
			return web.Fail(err)
		}

		summaries := []tradeInSummary{}
		for _, t := range found.Items() {
			summary := tradeInSummary{
				Number: t.Number, Status: t.Status, CreatedAt: t.CreatedAt, DecidedAt: t.DecidedAt, Currency: t.Currency,
				Payout: t.Payout, Total: t.Total, Items: []itemTradedIn{},
			}

			slices.SortFunc(t.Items, func(a, b models.TradeInItem) int { return a.Position - b.Position })
			for _, i := range t.Items {
				summary.Cash += i.Cash * i.Quantity
				summary.Credit += i.Credit * i.Quantity
				summary.Items = append(summary.Items, itemTradedIn{i.Title, i.Condition, i.Quantity, i.Cash, i.Credit})
			}

			summaries = append(summaries, summary)
		}

		return web.JSON(page[tradeInSummary]{summaries, metaOf(found)})
	})
}

type consignmentsAnswer struct {
	page[consignmentSummary]
	Currency string `json:"currency"`
	// Owed is what the customer still gets for what was sold, and Payable the
	// part that they can have now.
	Owed    int64           `json:"owed"`
	Payable int64           `json:"payable"`
	Payouts []payoutSummary `json:"payouts"`
}

type consignmentSummary struct {
	Number    string          `json:"number"`
	CreatedAt time.Time       `json:"created_at"`
	EndsAt    time.Time       `json:"ends_at"`
	Items     []itemConsigned `json:"items"`
}

type itemConsigned struct {
	Title     string `json:"title"`
	Condition string `json:"condition"`
	Quantity  int64  `json:"quantity"`
	Sold      int64  `json:"sold"`
	Returned  int64  `json:"returned"`
	// Price is what the store asks for one now.
	Price int64 `json:"price"`
	// SharePercent is the customer's part of a sale before tax.
	SharePercent float64 `json:"share_percent"`
}

type payoutSummary struct {
	Number string    `json:"number"`
	Method string    `json:"method"`
	Amount int64     `json:"amount"`
	PaidAt time.Time `json:"paid_at"`
}

// IndexConsignments lists what this store sells for a customer. What they are
// owed is for all stores together, because they are paid for all at once.
func IndexConsignments(r *web.Request) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		found, err := model.Query[models.Consignment]().With("items.variant").
			WhereEq("customer_id", customer.ID).WhereEq("store_id", store.From(r).ID).
			OrderByDesc("id").Paginate(r, r.Page(20))
		if err != nil {
			return web.Fail(err)
		}

		balance, err := consignment.BalanceOf(r, customer.ID)
		if err != nil {
			return web.Fail(err)
		}

		payouts, err := model.Query[models.ConsignmentPayout]().WhereEq("customer_id", customer.ID).
			OrderByDesc("paid_at").OrderByDesc("id").Limit(mostPayouts).Get(r)
		if err != nil {
			return web.Fail(err)
		}

		answer := consignmentsAnswer{
			page: page[consignmentSummary]{[]consignmentSummary{}, metaOf(found)}, Currency: store.From(r).Currency,
			Owed: max(balance.Owed, 0), Payable: min(balance.Payable, max(balance.Owed, 0)), Payouts: []payoutSummary{},
		}
		for _, p := range payouts {
			answer.Payouts = append(answer.Payouts, payoutSummary{p.Number, p.Method, p.Amount, p.PaidAt})
		}

		for _, c := range found.Items() {
			summary := consignmentSummary{Number: c.Number, CreatedAt: c.CreatedAt, EndsAt: c.EndsAt, Items: []itemConsigned{}}

			slices.SortFunc(c.Items, func(a, b models.ConsignmentItem) int { return a.Position - b.Position })
			for _, i := range c.Items {
				item := itemConsigned{
					Title: i.Title, Condition: i.Condition, Quantity: i.Quantity, Sold: i.SoldQuantity, Returned: i.ReturnedQuantity,
					Price: i.Price, SharePercent: float64(i.SharePPM) / 10_000,
				}
				if i.Variant != nil {
					item.Price = i.Variant.Price
				}

				summary.Items = append(summary.Items, item)
			}

			answer.Data = append(answer.Data, summary)
		}

		return web.JSON(answer)
	})
}

type bookingSummary struct {
	Title    string     `json:"title"`
	Place    string     `json:"place"`
	Address  string     `json:"address"`
	TimeZone string     `json:"time_zone"`
	StartsAt time.Time  `json:"starts_at"`
	EndsAt   *time.Time `json:"ends_at"`
	// Tickets is how many of them still get someone in.
	Tickets  int64 `json:"tickets"`
	Canceled bool  `json:"canceled"`
	Over     bool  `json:"over"`
	// URL is the page with the QR codes.
	URL string `json:"url"`
}

// IndexBookings lists a customer's tickets, those for the latest event first.
// Free tickets are only known by the email address that they went to.
func IndexBookings(r *web.Request) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		email := ""
		if customer.Email != nil {
			email = *customer.Email
		}

		found, err := model.Query[models.Booking]().
			With("tickets", "event_date.event.article.published_revision", "event_date.event.article.current_revision").
			WhereEq("store_id", store.From(r).ID).WhereRaw("status <> ?", models.BookingPending).
			WhereRaw("(customer_id = ? or customer_id is null and lower(email) = lower(?))", customer.ID, email).
			OrderByRaw("(select starts_at from event_dates where event_dates.id = event_date_id) desc").OrderByDesc("id").
			Paginate(r, r.Page(20))
		if err != nil {
			return web.Fail(err)
		}

		summaries := []bookingSummary{}
		for _, b := range found.Items() {
			d := *b.EventDate
			summary := bookingSummary{
				Title: events.Title(*d.Event), Place: d.Event.Place, Address: d.Event.Address, TimeZone: d.Event.TimeZone,
				StartsAt: d.StartsAt, EndsAt: d.EndsAt, Over: d.Over(date.Now(r)), URL: events.URL(r, b),
				Canceled: d.CanceledAt != nil || b.Status == models.BookingCanceled,
			}
			for _, t := range b.Tickets {
				if t.CanceledAt == nil && !summary.Canceled {
					summary.Tickets++
				}
			}

			summaries = append(summaries, summary)
		}

		return web.JSON(page[bookingSummary]{summaries, metaOf(found)})
	})
}

type creditChange struct {
	Amount     int64     `json:"amount"`
	Kind       string    `json:"kind"`
	HappenedAt time.Time `json:"happened_at"`
}

// IndexStoreCredit lists the changes to a customer's store credit, which every
// store shares. Their notes can be written by staff for staff, so it leaves
// those out.
func IndexStoreCredit(r *web.Request) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		found, err := model.Query[models.CreditEntry]().WhereEq("customer_id", customer.ID).
			OrderByDesc("happened_at").OrderByDesc("id").Paginate(r, r.Page(20))
		if err != nil {
			return web.Fail(err)
		}

		changes := []creditChange{}
		for _, e := range found.Items() {
			changes = append(changes, creditChange{e.Amount, e.Kind, e.HappenedAt})
		}

		return web.JSON(page[creditChange]{changes, metaOf(found)})
	})
}
