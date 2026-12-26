package storefront

import (
	"context"
	"net/http"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	calendar "github.com/hudsonville-digital-foundry/slate-commerce/modules/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type event struct {
	article
	Place     string      `json:"place"`
	Address   string      `json:"address"`
	TimeZone  string      `json:"time_zone"`
	Admission string      `json:"admission"`
	Price     int64       `json:"price"`
	Currency  string      `json:"currency"`
	Repeats   *string     `json:"repeats"`
	Dates     []eventDate `json:"dates"`
}

type eventDate struct {
	ID       int64      `json:"id"`
	StartsAt time.Time  `json:"starts_at"`
	EndsAt   *time.Time `json:"ends_at"`
	Canceled bool       `json:"canceled"`
	// SeatsLeft is null without a limit, and TicketsURL when nobody can get any.
	SeatsLeft  *int64  `json:"seats_left"`
	TicketsURL *string `json:"tickets_url"`
}

type eventQuery struct {
	PerPage int `json:"per_page"`
}

func (q *eventQuery) Rules() validation.Rules {
	return validation.For(q, rule.Field(&q.PerPage, rule.Between(1, 100)))
}

// IndexEvents lists events that still take place, by when they do next.
func IndexEvents(r *web.Request) *web.Response {
	q := eventQuery{PerPage: 24}
	if err := r.QueryInto(&q); err != nil {
		return web.Fail(err)
	}

	on, err := module.Enabled(r, calendar.ID)
	if err != nil {
		return web.Fail(err)
	}

	now := date.Now(r)
	query := articles.Public(r, store.From(r).ID, models.ArticleEvent)
	if !on {
		query = query.WhereRaw("false")
	}

	found, err := query.
		WhereRaw("id in (select e.article_id from events e join event_dates on event_dates.event_id = e.id where "+models.UpcomingDateSQL+")", now).
		OrderByRaw("(select min(event_dates.starts_at) from events e join event_dates on event_dates.event_id = e.id where e.article_id = articles.id and "+models.UpcomingDateSQL+")", now).
		OrderBy("id").Paginate(r, r.Page(q.PerPage))
	if err != nil {
		return web.Fail(err)
	}

	described, err := describeEvents(r, found.Items())
	if err != nil {
		return web.Fail(err)
	}

	return cached(web.JSON(page[event]{described, metaOf(found)}))
}

// ShowEvent also finds an event that is over, because links to it stay around.
func ShowEvent(r *web.Request) *web.Response {
	on, err := module.Enabled(r, calendar.ID)
	if err != nil {
		return web.Fail(err)
	}
	if !on {
		return web.Abort(http.StatusNotFound)
	}

	found, err := articles.Public(r, store.From(r).ID, models.ArticleEvent).FromRouteBy(r, "article", "handle")
	if err != nil {
		return web.Fail(err)
	}

	described, err := describeEvents(r, []models.Article{found})
	if err != nil {
		return web.Fail(err)
	}

	return cached(web.JSON(described[0]))
}

func describeEvents(ctx context.Context, found []models.Article) ([]event, error) {
	texts, err := describeArticles(ctx, found)
	if err != nil {
		return nil, err
	}

	ids := make([]int64, len(found))
	for i, a := range found {
		ids[i] = a.ID
	}

	details, err := model.Query[models.Event]().WhereIn("article_id", ids).Get(ctx)
	if err != nil {
		return nil, err
	}

	dates, taken, err := datesOf(ctx, details)
	if err != nil {
		return nil, err
	}

	described := make([]event, len(found))
	for i, a := range found {
		described[i] = event{article: texts[i], Dates: []eventDate{}, Currency: store.From(ctx).Currency}

		at := slices.IndexFunc(details, func(e models.Event) bool { return e.ArticleID == a.ID })
		if at < 0 {
			continue
		}

		e, shown := details[at], &described[i]
		shown.Place, shown.Address, shown.TimeZone, shown.Admission, shown.Price = e.Place, e.Address, e.TimeZone, e.Admission, e.Price
		if e.Repeats != "" {
			shown.Repeats = &e.Repeats
		}

		for _, d := range dates {
			if d.EventID == e.ID {
				d.Event = &e
				shown.Dates = append(shown.Dates, describeDate(ctx, d, taken[d.ID]))
			}
		}
	}

	return described, nil
}

// datesOf finds the dates that aren't over, and the last one of an event that
// has no others.
func datesOf(ctx context.Context, found []models.Event) ([]models.EventDate, map[int64]int64, error) {
	ids := make([]int64, len(found))
	for i, e := range found {
		ids[i] = e.ID
	}

	dates, err := model.Query[models.EventDate]().WhereIn("event_id", ids).
		WhereRaw("("+models.UpcomingDateSQL+` or id in (select distinct on (event_id) id from event_dates order by event_id, starts_at desc))`, date.Now(ctx)).
		OrderBy("starts_at").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, nil, err
	}

	dateIDs := make([]int64, len(dates))
	for i, d := range dates {
		dateIDs[i] = d.ID
	}

	taken, err := events.Taken(ctx, dateIDs)

	return dates, taken, err
}

func describeDate(ctx context.Context, d models.EventDate, taken int64) eventDate {
	shown := eventDate{ID: d.ID, StartsAt: d.StartsAt, EndsAt: d.EndsAt, Canceled: d.CanceledAt != nil}

	if d.Event.Admission == models.AdmissionTickets {
		shown.SeatsLeft = events.SeatsLeft(d, taken)
		if !shown.Canceled && !d.Over(date.Now(ctx)) {
			shown.TicketsURL = new(events.BookURL(ctx, d.ID))
		}
	}

	return shown
}
