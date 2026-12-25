// Package events keeps what a store hosts: when and where it is, who booked,
// and who came in. What an event says is an article.
package events

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

const (
	mostSeats = 100_000
	mostMoney = 100_000_00
	longest   = 31 * 24 * time.Hour
)

// Problem is something about an event or a booking that has to be corrected.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Details are what staff fill in about an event, besides its text.
type Details struct {
	Place        string     `json:"place"`
	Address      string     `json:"address"`
	TimeZone     string     `json:"time_zone"`
	Admission    string     `json:"admission"`
	Price        int64      `json:"price"`
	Taxable      bool       `json:"taxable"`
	Seats        *int64     `json:"seats"`
	PerBooking   int64      `json:"per_booking"`
	StartsAt     *time.Time `json:"starts_at"`
	EndsAt       *time.Time `json:"ends_at"`
	Repeats      string     `json:"repeats"`
	RepeatsUntil *time.Time `json:"repeats_until"`
}

// DetailsOf is what the form has for an event.
func DetailsOf(e models.Event) Details {
	return Details{
		Place: e.Place, Address: e.Address, TimeZone: e.TimeZone, Admission: e.Admission, Price: e.Price, Taxable: e.Taxable, Seats: e.Seats,
		PerBooking: e.PerBooking, StartsAt: &e.StartsAt, EndsAt: e.EndsAt, Repeats: e.Repeats, RepeatsUntil: e.RepeatsUntil,
	}
}

func (d *Details) check() error {
	d.Place, d.Address = strings.TrimSpace(d.Place), strings.TrimSpace(d.Address)
	if d.Admission == "" {
		d.Admission = models.AdmissionOpen
	}
	if d.PerBooking == 0 {
		d.PerBooking = 10
	}
	if d.Repeats == "" {
		d.RepeatsUntil = nil
	}
	if _, err := time.LoadLocation(d.TimeZone); err != nil || d.TimeZone == "" || d.TimeZone == "Local" {
		d.TimeZone = "UTC"
	}

	switch {
	case d.StartsAt == nil:
		return &Problem{"starts_at", "Say when it starts."}
	case d.EndsAt != nil && !d.EndsAt.After(*d.StartsAt):
		return &Problem{"ends_at", "It has to end after it starts."}
	case d.EndsAt != nil && d.EndsAt.Sub(*d.StartsAt) > longest:
		return &Problem{"ends_at", "One event can take up to 31 days."}
	case !slices.Contains([]string{"", models.Weekly, models.Fortnightly, models.Monthly}, d.Repeats):
		return &Problem{"repeats", "Choose how often it repeats."}
	case d.RepeatsUntil != nil && d.RepeatsUntil.Before(*d.StartsAt):
		return &Problem{"repeats_until", "The last day has to be after the first."}
	case !slices.Contains([]string{models.AdmissionOpen, models.AdmissionTickets}, d.Admission):
		return &Problem{"admission", "Choose who can come in."}
	case d.Price < 0 || d.Price > mostMoney:
		return &Problem{"price", "Enter another price."}
	case d.PerBooking < 1 || d.PerBooking > 100:
		return &Problem{"per_booking", "Enter a number from 1 to 100."}
	case utf8.RuneCountInString(d.Place) > 255:
		return &Problem{"place", "This can have up to 255 characters."}
	}

	return checkSeats(d.Seats)
}

func checkSeats(seats *int64) error {
	if seats != nil && (*seats < 0 || *seats > mostSeats) {
		return &Problem{"seats", "Enter how many people fit, or leave it empty for no limit."}
	}

	return nil
}

// Of finds the event that an article is about, and is empty when it has none.
func Of(ctx context.Context, articleID int64) (models.Event, error) {
	event, err := model.Query[models.Event]().WhereEq("article_id", articleID).First(ctx)
	if db.IsNotFound(err) {
		return models.Event{}, nil
	}

	return event, err
}

// Save keeps the details of an event and works out its dates.
func Save(ctx context.Context, article *models.Article, d Details) error {
	if err := d.check(); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		// Locking the article keeps two people from changing the dates at once...
		locked, err := model.Query[models.Article]().LockForUpdate().Find(ctx, article.ID)
		if err != nil {
			return err
		}

		before, err := Of(ctx, article.ID)
		if err != nil {
			return err
		}

		event := before
		event.ArticleID, event.Place, event.Address, event.TimeZone = article.ID, d.Place, d.Address, d.TimeZone
		event.Admission, event.Price, event.Taxable, event.Seats, event.PerBooking = d.Admission, d.Price, d.Taxable, d.Seats, d.PerBooking
		event.StartsAt, event.EndsAt, event.Repeats, event.RepeatsUntil = *d.StartsAt, d.EndsAt, d.Repeats, d.RepeatsUntil

		if before.Admission == models.AdmissionTickets && d.Admission == models.AdmissionOpen {
			if booked, err := bookedAhead(ctx, event.ID); err != nil {
				return err
			} else if booked {
				return &Problem{"admission", "People have tickets for this already. Cancel those first."}
			}
		}

		if err := models.Save(ctx, event.ID, &event); err != nil {
			return err
		}

		if before.ID == 0 || !sameSchedule(before, event) {
			if err := reschedule(ctx, before, event); err != nil {
				return err
			}
		}

		if before.ID == 0 || !locked.Live(date.Now(ctx)) {
			return nil
		}

		return articles.Announce(ctx, article)
	})
}

func bookedAhead(ctx context.Context, eventID int64) (bool, error) {
	return model.Query[models.Booking]().WhereNe("status", models.BookingCanceled).
		WhereRaw("event_date_id in (select id from event_dates where event_id = ? and "+models.UpcomingDateSQL+")", eventID, date.Now(ctx)).Exists(ctx)
}

// CheckDelete refuses to delete an event that someone booked, because their
// tickets and payments refer to it.
func CheckDelete(ctx context.Context, articleID int64) error {
	booked, err := model.Query[models.Booking]().
		WhereRaw("event_date_id in (select d.id from event_dates d join events e on e.id = d.event_id where e.article_id = ?)", articleID).Exists(ctx)
	if err == nil && booked {
		return &Problem{"event", "People booked tickets for this, so it can't be deleted. Take it offline instead."}
	}

	return err
}

// MoveDate changes one date and leaves the others alone. Whoever has a ticket
// hears about it.
func MoveDate(ctx context.Context, dateID int64, starts time.Time, ends *time.Time, seats *int64) error {
	if ends != nil && !ends.After(starts) {
		return &Problem{"ends_at", "It has to end after it starts."}
	}
	if err := checkSeats(seats); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		d, err := lockToEdit(ctx, dateID)
		if err != nil {
			return err
		}

		moved := !d.StartsAt.Equal(starts) || !sameMoment(d.EndsAt, ends)
		if err := model.Update(ctx, &d, db.Values{"starts_at": starts, "ends_at": ends, "seats": seats}); err != nil {
			return err
		}

		if moved && !d.Over(date.Now(ctx)) {
			if err := tell(ctx, d.ID, outbox.BookingMoved); err != nil {
				return err
			}
		}

		return announce(ctx, d.EventID)
	})
}

// AddDate adds one that doesn't follow from how the event repeats.
func AddDate(ctx context.Context, eventID int64, starts time.Time, ends *time.Time) error {
	if ends != nil && !ends.After(starts) {
		return &Problem{"ends_at", "It has to end after it starts."}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &models.EventDate{EventID: eventID, StartsAt: starts, EndsAt: ends}); err != nil {
			return err
		}

		return announce(ctx, eventID)
	})
}

// CancelDate calls one date off, and tells whoever has a ticket. Paid orders
// stay as they are, because giving money back is up to staff.
func CancelDate(ctx context.Context, dateID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		d, err := lockToEdit(ctx, dateID)
		if err != nil || d.CanceledAt != nil {
			return err
		}

		if err := model.Update(ctx, &d, db.Values{"canceled_at": date.Now(ctx)}); err != nil {
			return err
		}

		if err := tell(ctx, d.ID, outbox.BookingCanceled); err != nil {
			return err
		}

		return announce(ctx, d.EventID)
	})
}

// RestoreDate undoes CancelDate. Tickets are good again, and their holders hear
// that too.
func RestoreDate(ctx context.Context, dateID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		d, err := lockToEdit(ctx, dateID)
		if err != nil || d.CanceledAt == nil {
			return err
		}

		if err := model.Update(ctx, &d, db.Values{"canceled_at": nil}); err != nil {
			return err
		}

		if err := tell(ctx, d.ID, outbox.BookingMoved); err != nil {
			return err
		}

		return announce(ctx, d.EventID)
	})
}

// tell publishes an event for each booking of a date, so that one address that
// doesn't work can't keep the others from hearing.
func tell(ctx context.Context, dateID int64, topic string) error {
	ids, err := model.Query[models.Booking]().WhereEq("event_date_id", dateID).WhereEq("status", models.BookingConfirmed).
		OrderBy("id").Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}

	for _, id := range ids {
		if err := publish(ctx, topic, id); err != nil {
			return err
		}
	}

	return nil
}

func publish(ctx context.Context, topic string, bookingID int64) error {
	return outbox.Publish(ctx, topic, map[string]any{"booking_id": bookingID})
}

func announce(ctx context.Context, eventID int64) error {
	event, err := model.Query[models.Event]().With("article").Find(ctx, eventID)
	if err != nil || !event.Article.Live(date.Now(ctx)) {
		return err
	}

	return articles.Announce(ctx, event.Article)
}

// lockDate keeps others from booking a date while it changes.
func lockDate(ctx context.Context, id int64) (models.EventDate, error) {
	return model.Query[models.EventDate]().LockForUpdate().Find(ctx, id)
}

// lockToEdit locks the article first, as Save does, so that the two never wait
// for each other.
func lockToEdit(ctx context.Context, id int64) (models.EventDate, error) {
	_, err := model.Query[models.Article]().LockForUpdate().
		WhereRaw("id = (select e.article_id from events e join event_dates d on d.event_id = e.id where d.id = ?)", id).First(ctx)
	if err != nil {
		return models.EventDate{}, err
	}

	return lockDate(ctx, id)
}

func sameMoment(a, b *time.Time) bool {
	return a == nil && b == nil || a != nil && b != nil && a.Equal(*b)
}
