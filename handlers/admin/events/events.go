// Package events holds the calendar in the admin, who booked, and the page that
// checks people in.
package events

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const listPath = "/admin/events"

func datePath(id int64) string { return listPath + "/dates/" + strconv.FormatInt(id, 10) }

// row is a date in the calendar.
type row struct {
	ID        int64      `json:"id"`
	ArticleID int64      `json:"article_id"`
	Title     string     `json:"title"`
	Place     string     `json:"place"`
	TimeZone  string     `json:"time_zone"`
	StartsAt  time.Time  `json:"starts_at"`
	EndsAt    *time.Time `json:"ends_at"`
	Admission string     `json:"admission"`
	Canceled  bool       `json:"canceled"`
	Over      bool       `json:"over"`
	// Public says that visitors can see the event.
	Public    bool   `json:"public"`
	Taken     int64  `json:"taken"`
	CheckedIn int64  `json:"checked_in"`
	Left      *int64 `json:"left"`
}

func describe(ctx context.Context, dates []models.EventDate) ([]row, error) {
	ids := make([]int64, len(dates))
	for i, d := range dates {
		ids[i] = d.ID
	}

	taken, err := events.Taken(ctx, ids)
	if err != nil {
		return nil, err
	}
	came, err := events.CheckedIn(ctx, ids)
	if err != nil {
		return nil, err
	}

	now := date.Now(ctx)
	rows := make([]row, len(dates))
	for i, d := range dates {
		rows[i] = row{
			ID: d.ID, ArticleID: d.Event.ArticleID, Title: events.Title(*d.Event), Place: d.Event.Place, TimeZone: d.Event.TimeZone,
			StartsAt: d.StartsAt, EndsAt: d.EndsAt, Admission: d.Event.Admission, Canceled: d.CanceledAt != nil, Over: d.Over(now),
			Public: d.Event.Article.Live(now), Taken: taken[d.ID], CheckedIn: came[d.ID], Left: events.SeatsLeft(d, taken[d.ID]),
		}
	}

	return rows, nil
}

// ofStore finds the dates of the store that staff are working on.
func ofStore(r *web.Request) *model.Builder[models.EventDate] {
	return model.Query[models.EventDate]().With("event.article.current_revision").
		WhereRaw("event_id in (select e.id from events e join articles a on a.id = e.article_id where a.store_id = ?)", store.Managed(r).ID)
}

type filters struct {
	Past bool `json:"past"`
}

// Index lists what comes next, or what is over, with the latest on top.
func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	query := ofStore(r)
	if f.Past {
		query = query.WhereRaw("not ("+models.UpcomingDateSQL+")", date.Now(r)).OrderByDesc("starts_at").OrderByDesc("id")
	} else {
		query = query.WhereRaw(models.UpcomingDateSQL, date.Now(r)).OrderBy("starts_at").OrderBy("id")
	}

	found, err := query.Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	rows, err := describe(r, found.Items())
	if err != nil {
		return web.Fail(err)
	}

	at := 0

	return inertia.Render("Admin/Events/Index", inertia.Props{
		"dates": found.Map(func(models.EventDate) row { at++; return rows[at-1] }), "past": f.Past,
	})
}

func find(r *web.Request) (models.EventDate, error) {
	return ofStore(r).FromRouteBy(r, "date", "id")
}

func Show(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	rows, err := describe(r, []models.EventDate{found})
	if err != nil {
		return web.Fail(err)
	}

	bookings, err := model.Query[models.Booking]().WhereEq("event_date_id", found.ID).With("tickets", "order").
		OrderByRaw("status = 'canceled', lower(name), id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	listed := make([]booking, len(bookings))
	for i, b := range bookings {
		listed[i] = booking{
			ID: b.ID, Name: b.Name, Email: b.Email, Status: b.Status, URL: events.URL(store.Managing(r), b), Tickets: b.Tickets,
			OrderID: b.OrderID, CreatedAt: b.CreatedAt,
		}
		if b.Order != nil {
			listed[i].OrderNumber, listed[i].Paid = b.Order.Number, 0
			if b.Order.Collected() {
				listed[i].Paid = b.Order.Total - b.Order.RefundedTotal
			}
		}
	}

	return inertia.Render("Admin/Events/Date", inertia.Props{"date": rows[0], "seats": found.Seats, "event_seats": found.Event.Seats, "bookings": listed})
}

type booking struct {
	ID          int64           `json:"id"`
	Name        string          `json:"name"`
	Email       string          `json:"email"`
	Status      string          `json:"status"`
	URL         string          `json:"url"`
	Tickets     []models.Ticket `json:"tickets"`
	OrderID     *int64          `json:"order_id"`
	OrderNumber string          `json:"order_number"`
	Paid        int64           `json:"paid"`
	CreatedAt   time.Time       `json:"created_at"`
}

type dateForm struct {
	StartsAt time.Time  `json:"starts_at"`
	EndsAt   *time.Time `json:"ends_at"`
	Seats    *int64     `json:"seats"`
}

func (f *dateForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.StartsAt, rule.Required))
}

func Update(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[dateForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, events.MoveDate(store.Managing(r), found.ID, f.StartsAt, f.EndsAt, f.Seats), "Saved.")
}

// Store adds a date to an event, on top of those that it repeats on.
func Store(r *web.Request) *web.Response {
	article, err := model.Query[models.Article]().WhereEq("store_id", store.Managed(r).ID).WhereEq("kind", models.ArticleEvent).
		FromRouteBy(r, "article", "id")
	if err != nil {
		return web.Fail(err)
	}

	event, err := model.Query[models.Event]().WhereEq("article_id", article.ID).First(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[dateForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, events.AddDate(store.Managing(r), event.ID, f.StartsAt, f.EndsAt), "Added.")
}

func StoreCancellation(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, events.CancelDate(store.Managing(r), found.ID), "Canceled. Everyone with a ticket gets an email.")
}

func DestroyCancellation(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, events.RestoreDate(store.Managing(r), found.ID), "It's on again. Everyone with a ticket gets an email.")
}

type guestForm struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Quantity int64  `json:"quantity"`
}

func StoreBooking(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Bind[guestForm]()
	if err != nil {
		return web.Fail(err)
	}

	_, err = events.AddGuest(store.Managing(r), found.ID, events.Guest{Name: f.Name, Email: f.Email, Quantity: f.Quantity}, &models.CurrentUser(r).ID)

	return respond.Saved(r, err, f.Name+" is on the list.")
}

func findBooking(r *web.Request) (models.Booking, error) {
	return model.Query[models.Booking]().WhereEq("store_id", store.Managed(r).ID).FromRouteBy(r, "booking", "id")
}

func DestroyBooking(r *web.Request) *web.Response {
	found, err := findBooking(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, events.Cancel(store.Managing(r), found.ID, true), "Canceled.")
}

func DestroyTicket(r *web.Request) *web.Response {
	found, err := findBooking(r)
	if err != nil {
		return web.Fail(err)
	}

	id, err := r.PathInt("ticket")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, events.CancelTicket(store.Managing(r), found.ID, id), "Canceled.")
}
