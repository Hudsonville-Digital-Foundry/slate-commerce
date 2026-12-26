// Package events holds the pages where people get tickets and find them again.
package events

import (
	"net/http"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"rsc.io/qr"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// moment is a date of an event, for people.
type moment struct {
	Title    string     `json:"title"`
	Place    string     `json:"place"`
	Address  string     `json:"address"`
	TimeZone string     `json:"time_zone"`
	StartsAt time.Time  `json:"starts_at"`
	EndsAt   *time.Time `json:"ends_at"`
	Canceled bool       `json:"canceled"`
	Over     bool       `json:"over"`
}

func describe(r *web.Request, d models.EventDate) moment {
	return moment{
		Title: events.Title(*d.Event), Place: d.Event.Place, Address: d.Event.Address, TimeZone: d.Event.TimeZone,
		StartsAt: d.StartsAt, EndsAt: d.EndsAt, Canceled: d.CanceledAt != nil, Over: d.Over(date.Now(r)),
	}
}

func storeProps(r *web.Request) map[string]string {
	shop := store.From(r)

	return map[string]string{"name": shop.Name, "url": shop.SiteURL}
}

func findDate(r *web.Request) (models.EventDate, error) {
	id, err := r.PathInt("date")
	if err != nil {
		return models.EventDate{}, err
	}

	return events.Bookable(r, store.From(r).ID, id)
}

// Create is where people get tickets for one date.
func Create(r *web.Request) *web.Response {
	d, err := findDate(r)
	if err != nil {
		return web.Fail(err)
	}

	taken, err := events.Taken(r, []int64{d.ID})
	if err != nil {
		return web.Fail(err)
	}

	providers := []module.PaymentOption{}
	if d.Event.Price > 0 {
		if providers, err = module.From(r).Payments(r); err != nil {
			return web.Fail(err)
		}
	}

	included, err := store.PricesIncludeTax(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Tickets/Create", inertia.Props{
		"id": d.ID, "event": describe(r, d), "price": d.Event.Price, "taxed": d.Event.Taxable && !included, "currency": store.From(r).Currency,
		"per_booking": d.Event.PerBooking, "seats_left": events.SeatsLeft(d, taken[d.ID]), "payments": providers, "store": storeProps(r),
	})
}

type bookingForm struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Quantity int64  `json:"quantity"`
	Provider string `json:"provider"`
	Price    int64  `json:"price"`
}

func Store(r *web.Request) *web.Response {
	d, err := findDate(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Bind[bookingForm]()
	if err != nil {
		return web.Fail(err)
	}

	next, err := events.Book(r, d, events.Guest{Name: f.Name, Email: f.Email, Quantity: f.Quantity, Provider: f.Provider, Price: f.Price})
	if err != nil {
		return problems.Fail(err)
	}

	return inertia.Location(next)
}

func find(r *web.Request) (models.Booking, error) {
	return model.Query[models.Booking]().WhereEq("store_id", store.From(r).ID).
		With("tickets", "order", "event_date.event.article.published_revision", "event_date.event.article.current_revision").
		FromRouteBy(r, "booking", "token")
}

type ticket struct {
	ID          int64      `json:"id"`
	Code        string     `json:"code"`
	CheckedInAt *time.Time `json:"checked_in_at"`
}

// Show is where people have their tickets.
func Show(r *web.Request) *web.Response {
	booking, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	paymentURL := ""
	if booking.Status == models.BookingPending && booking.OrderID != nil {
		if booking, paymentURL, err = settle(r, booking); err != nil {
			return web.Fail(err)
		}
	}

	wallets, err := events.WalletsFor(r, booking.StoreID)
	if err != nil {
		return web.Fail(err)
	}

	tickets := []ticket{}
	for _, t := range booking.Tickets {
		if t.CanceledAt == nil && booking.Status == models.BookingConfirmed {
			tickets = append(tickets, ticket{t.ID, t.Code, t.CheckedInAt})
		}
	}

	return private(inertia.Render("Tickets/Show", inertia.Props{
		"token": booking.Token, "event": describe(r, *booking.EventDate), "status": booking.Status, "name": booking.Name, "tickets": tickets,
		"wallets": wallets, "payment_url": paymentURL, "free": booking.OrderID == nil, "store": storeProps(r),
	}))
}

// settle looks whether someone paid, because they may come back before the
// payment service tells us.
func settle(r *web.Request, booking models.Booking) (models.Booking, string, error) {
	order, err := checkout.Settle(r, *booking.Order)
	if err != nil {
		r.Report(err)
		order = *booking.Order
	}

	if err := events.Reconcile(r, order.ID); err != nil {
		return booking, "", err
	}

	paymentURL, err := checkout.PaymentURL(r, order)
	if err != nil {
		return booking, "", err
	}

	booking, err = find(r)

	return booking, paymentURL, err
}

func private(res *web.Response) *web.Response {
	return res.WithHeader("Cache-Control", "private, no-store").WithHeader("X-Robots-Tag", "noindex").WithHeader("Referrer-Policy", "no-referrer")
}

// ShowCode draws the QR code of a ticket. Emails show it too.
func ShowCode(r *web.Request) *web.Response {
	booking, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	id, err := r.PathInt("ticket")
	if err != nil {
		return web.Fail(err)
	}

	at := slices.IndexFunc(booking.Tickets, func(t models.Ticket) bool { return t.ID == id })
	if at < 0 || booking.Status != models.BookingConfirmed || booking.Tickets[at].CanceledAt != nil {
		return web.Abort(http.StatusNotFound)
	}

	code, err := qr.Encode(booking.Tickets[at].Code, qr.M)
	if err != nil {
		return web.Fail(err)
	}
	code.Scale = 12

	return private(web.Text(string(code.PNG())).WithHeader("Content-Type", "image/png"))
}

// ShowPass puts a ticket in a wallet.
func ShowPass(r *web.Request) *web.Response {
	booking, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	id, err := r.PathInt("ticket")
	if err != nil {
		return web.Fail(err)
	}

	wallets, err := events.WalletsFor(r, booking.StoreID)
	if err != nil {
		return web.Fail(err)
	}

	switch which := r.PathValue("wallet"); {
	case which == "apple" && wallets.Apple:
		file, err := events.ApplePass(r, booking, id)
		if err != nil {
			return unavailable(r, err)
		}

		return private(web.Text(string(file)).WithHeader("Content-Type", "application/vnd.apple.pkpass").
			WithHeader("Content-Disposition", `attachment; filename="ticket.pkpass"`))
	case which == "google" && wallets.Google:
		link, err := events.GooglePass(r, booking, id)
		if err != nil {
			return unavailable(r, err)
		}

		return private(web.Redirect(link))
	}

	return web.Abort(http.StatusNotFound)
}

// unavailable tells staff what is wrong, and visitors that their code works.
func unavailable(r *web.Request, err error) *web.Response {
	r.Report(err)

	return web.Abortf(http.StatusServiceUnavailable, "We can't make this pass right now. The code on your ticket still gets you in.")
}

// StoreCancellation gives free tickets back. Paid ones are up to the store.
func StoreCancellation(r *web.Request) *web.Response {
	booking, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	if booking.OrderID != nil || booking.EventDate.Over(date.Now(r)) {
		return web.Abort(http.StatusNotFound)
	}

	if err := events.Cancel(r, booking.ID, false); err != nil {
		return problems.Fail(err)
	}

	return web.Back()
}
