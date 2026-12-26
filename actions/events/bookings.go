package events

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/accounts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/tax"
)

// Guest is someone who wants tickets.
type Guest struct {
	Name     string
	Email    string
	Quantity int64
	// Provider takes the payment, and Price is what one ticket cost on the page
	// that they saw. Free tickets need neither.
	Provider string
	Price    int64
}

func (g *Guest) check(most int64) error {
	g.Name, g.Email = strings.TrimSpace(g.Name), strings.ToLower(strings.TrimSpace(g.Email))

	switch {
	case g.Name == "" || utf8.RuneCountInString(g.Name) > 255:
		return &Problem{"name", "Enter a name."}
	case g.Quantity < 1:
		return &Problem{"quantity", "Choose how many tickets."}
	case g.Quantity > most:
		return &Problem{"quantity", fmt.Sprintf("You can get up to %d at once.", most)}
	}

	if g.Email != "" {
		if parsed, err := mail.ParseAddress(g.Email); err != nil || parsed.Address != g.Email || len(g.Email) > 255 {
			return &Problem{"email", "Enter an email address."}
		}
	}

	return nil
}

// URL is where someone has their tickets.
func URL(ctx context.Context, booking models.Booking) string {
	return store.From(ctx).URL + "/tickets/" + booking.Token
}

// TicketsURL is where someone has the tickets that an order paid for, or empty
// when it was for something else.
func TicketsURL(ctx context.Context, order models.Order) (string, error) {
	if !order.Collected() {
		return "", nil
	}

	booking, err := model.Query[models.Booking]().WhereEq("order_id", order.ID).First(ctx)
	if db.IsNotFound(err) {
		return "", nil
	}

	return URL(ctx, booking), err
}

// BookURL is where people get tickets for a date.
func BookURL(ctx context.Context, dateID int64) string {
	return fmt.Sprintf("%s/book/%d", store.From(ctx).URL, dateID)
}

// Bookable finds a date that visitors of a store can get tickets for, with its
// event and the article. It may be full or canceled.
func Bookable(ctx context.Context, storeID, dateID int64) (models.EventDate, error) {
	d, err := model.Query[models.EventDate]().With("event.article.published_revision").Find(ctx, dateID)
	if err != nil {
		return d, err
	}

	article := d.Event.Article
	if d.Event.Admission != models.AdmissionTickets || article.StoreID != storeID || !article.Live(date.Now(ctx)) {
		return d, &db.NotFoundError{}
	}

	return d, nil
}

// Taken counts the tickets for each date, with those that someone is paying for.
func Taken(ctx context.Context, dateIDs []int64) (map[int64]int64, error) {
	return count(ctx, dateIDs, "")
}

// CheckedIn counts who came to each date.
func CheckedIn(ctx context.Context, dateIDs []int64) (map[int64]int64, error) {
	return count(ctx, dateIDs, " and t.checked_in_at is not null")
}

func count(ctx context.Context, dateIDs []int64, condition string) (map[int64]int64, error) {
	rows, err := db.Select[struct {
		ID    int64
		Count int64
	}](ctx, `
		select b.event_date_id as id, count(*) as count
		from tickets t join bookings b on b.id = t.booking_id
		where t.canceled_at is null and b.status <> 'canceled' and b.event_date_id = any(?)`+condition+`
		group by b.event_date_id`, dateIDs)

	counts := map[int64]int64{}
	for _, row := range rows {
		counts[row.ID] = row.Count
	}

	return counts, err
}

// SeatsLeft is nil when there is no limit. The date needs its event.
func SeatsLeft(d models.EventDate, taken int64) *int64 {
	seats := d.Seats
	if seats == nil {
		seats = d.Event.Seats
	}
	if seats == nil {
		return nil
	}

	return new(max(*seats-taken, 0))
}

// Book gets tickets for a guest, and returns where they go next: to their
// tickets, or to where they pay.
func Book(ctx context.Context, d models.EventDate, guest Guest) (string, error) {
	event := *d.Event
	if err := guest.check(event.PerBooking); err != nil {
		return "", err
	}
	if guest.Email == "" {
		return "", &Problem{"email", "Enter your email address, so that we can send you the tickets."}
	}
	if guest.Price != event.Price {
		return "", &Problem{"price", "The price has changed. Reload the page and check it again."}
	}

	booking := models.Booking{
		StoreID: event.Article.StoreID, EventDateID: d.ID, Token: rand.Text(), Name: guest.Name, Email: guest.Email, Status: models.BookingConfirmed,
	}

	if event.Price == 0 {
		return URL(ctx, booking), reserve(ctx, &booking, guest.Quantity)
	}

	return pay(ctx, event, d, &booking, guest)
}

func pay(ctx context.Context, event models.Event, d models.EventDate, booking *models.Booking, guest Guest) (string, error) {
	first, last, _ := strings.Cut(guest.Name, " ")
	customer, _, err := accounts.Match(ctx, accounts.Person{FirstName: first, LastName: last, Email: guest.Email})
	if err != nil {
		return "", err
	}

	taxes, err := taxesOn(ctx, event, customer.ID, guest.Quantity)
	if err != nil {
		return "", err
	}
	if taxes.Pending {
		return "", &Problem{"price", "We can't work out the tax for this right now. Please get in touch with us."}
	}

	booking.Status, booking.CustomerID = models.BookingPending, &customer.ID

	return checkout.PayBill(ctx, checkout.Bill{
		Customer: customer, Provider: guest.Provider, Taxes: taxes,
		Lines: []checkout.BillLine{{
			Title:    Title(event) + ", " + d.StartsAt.In(event.Zone()).Format("January 2, 2006"),
			Quantity: guest.Quantity, Price: event.Price, Taxes: taxes.Lines[0],
		}},
		Placed: func(ctx context.Context, order models.Order) error {
			booking.OrderID = &order.ID

			return reserve(ctx, booking, guest.Quantity)
		},
	})
}

// Title is what an event is called. It needs the article with a revision.
func Title(event models.Event) string {
	article := event.Article

	switch {
	case article != nil && article.PublishedRevision != nil:
		return article.PublishedRevision.Title
	case article != nil && article.CurrentRevision != nil:
		return article.CurrentRevision.Title
	}

	return "Event"
}

// taxesOn works out the tax where the store is. It asks a tax service, so it
// runs outside transactions.
func taxesOn(ctx context.Context, event models.Event, customerID, quantity int64) (checkout.Taxes, error) {
	included, err := store.PricesIncludeTax(ctx)
	none := checkout.Taxes{Lines: make([][]tax.Tax, 1), Included: included}
	if err != nil {
		return none, err
	}

	if !event.Taxable {
		return none, nil
	}

	terms, err := pricing.For(ctx, &customerID, nil)
	if err != nil || terms.TaxExempt() {
		return none, err
	}

	location, err := models.Kept[models.Location]().OrderBy("id").First(ctx)
	if err != nil {
		return none, err
	}
	if location.Address == nil || location.Address.V.Country == "" {
		return checkout.Taxes{Pending: true, Included: included}, nil
	}

	return checkout.TaxOn(ctx, tax.Sale{
		Address: location.Address.V, Currency: store.From(ctx).Currency, Included: included,
		Lines: []tax.Line{{ID: 1, Amount: event.Price * quantity, Quantity: quantity, Taxable: true}},
	})
}

// AddGuest gives someone tickets in the admin, such as when they paid at the
// register. The email address may be empty.
func AddGuest(ctx context.Context, dateID int64, guest Guest, userID *int64) (models.Booking, error) {
	if err := guest.check(mostSeats); err != nil {
		return models.Booking{}, err
	}

	d, err := model.Query[models.EventDate]().With("event.article").Find(ctx, dateID)
	if err != nil {
		return models.Booking{}, err
	}
	if d.Event.Admission != models.AdmissionTickets {
		return models.Booking{}, &Problem{"name", "Nobody needs a ticket for this."}
	}

	booking := models.Booking{
		StoreID: d.Event.Article.StoreID, EventDateID: d.ID, Token: rand.Text(), Name: guest.Name, Email: guest.Email,
		Status: models.BookingConfirmed, UserID: userID,
	}

	err = reserve(ctx, &booking, guest.Quantity)

	return booking, err
}

// reserve saves a booking with its tickets while there is room. Only one runs
// at a time for a date, so the last seat can't go twice.
func reserve(ctx context.Context, booking *models.Booking, quantity int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		d, err := lockDate(ctx, booking.EventDateID)
		if err != nil {
			return err
		}
		if err := model.Load(ctx, &d, "event"); err != nil {
			return err
		}

		switch {
		case d.CanceledAt != nil:
			return &Problem{"quantity", "This date is canceled."}
		case d.Over(date.Now(ctx)):
			return &Problem{"quantity", "This is over already."}
		}

		taken, err := Taken(ctx, []int64{d.ID})
		if err != nil {
			return err
		}

		if left := SeatsLeft(d, taken[d.ID]); left != nil && quantity > *left {
			if *left == 0 {
				return &Problem{"quantity", "There are no seats left."}
			}

			return &Problem{"quantity", fmt.Sprintf("Only %d left.", *left)}
		}

		if err := model.Create(ctx, booking); err != nil {
			return err
		}

		for range quantity {
			if err := model.Create(ctx, &models.Ticket{BookingID: booking.ID, Code: rand.Text()[:16]}); err != nil {
				return err
			}
		}

		if booking.Status == models.BookingConfirmed {
			return publish(ctx, outbox.BookingConfirmed, booking.ID)
		}

		return nil
	})
}

// Cancel takes back all tickets of a booking and makes room for others. It
// doesn't refund anything.
func Cancel(ctx context.Context, bookingID int64, notify bool) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		booking, err := lockBooking(ctx, bookingID)
		if err != nil || booking.Status == models.BookingCanceled {
			return err
		}
		if booking.Status == models.BookingPending {
			return &Problem{"booking", "They're paying for this right now. Try again in a little while."}
		}

		if err := model.Update(ctx, &booking, db.Values{"status": models.BookingCanceled}); err != nil || !notify {
			return err
		}

		return publish(ctx, outbox.BookingCanceled, booking.ID)
	})
}

// CancelTicket takes back one ticket, and the booking with it when no other is
// left.
func CancelTicket(ctx context.Context, bookingID, ticketID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		booking, err := lockBooking(ctx, bookingID)
		if err != nil {
			return err
		}
		if err := model.Load(ctx, &booking, "tickets"); err != nil {
			return err
		}

		at := slices.IndexFunc(booking.Tickets, func(t models.Ticket) bool { return t.ID == ticketID })
		if at < 0 {
			return &db.NotFoundError{}
		}

		others := slices.ContainsFunc(booking.Tickets, func(t models.Ticket) bool { return t.ID != ticketID && t.CanceledAt == nil })
		if !others {
			return Cancel(ctx, bookingID, true)
		}
		if booking.Status != models.BookingConfirmed || booking.Tickets[at].CanceledAt != nil {
			return nil
		}

		return model.Update(ctx, &booking.Tickets[at], db.Values{"canceled_at": date.Now(ctx)})
	})
}

func lockBooking(ctx context.Context, id int64) (models.Booking, error) {
	return model.Query[models.Booking]().LockForUpdate().Find(ctx, id)
}

// Reconcile makes a booking follow the order that pays for it. Repeating it
// does nothing, and neither does an order for something else.
func Reconcile(ctx context.Context, orderID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		booking, err := model.Query[models.Booking]().WhereEq("order_id", orderID).LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}

		order, err := model.Find[models.Order](ctx, orderID)
		if err != nil {
			return err
		}

		refunded := order.Total > 0 && order.RefundedTotal >= order.Total

		switch {
		case booking.Status == models.BookingCanceled:
			return nil
		case order.Status == models.OrderCanceled || refunded:
			return model.Update(ctx, &booking, db.Values{"status": models.BookingCanceled})
		case booking.Status == models.BookingPending && order.Collected():
			if err := model.Update(ctx, &booking, db.Values{"status": models.BookingConfirmed}); err != nil {
				return err
			}

			d, err := model.Find[models.EventDate](ctx, booking.EventDateID)
			if err != nil {
				return err
			}

			// It may have been called off while they were paying...
			if d.CanceledAt != nil {
				return publish(ctx, outbox.BookingCanceled, booking.ID)
			}

			return publish(ctx, outbox.BookingConfirmed, booking.ID)
		}

		return nil
	})
}
