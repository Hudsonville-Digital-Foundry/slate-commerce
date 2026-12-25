package events

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

// ahead is how far in the future the dates of a repeating event are known.
const ahead = 90 * 24 * time.Hour

// occurrences lists when an event takes place, up to a moment. A repeating one
// leaves out what was over long before from.
func occurrences(event models.Event, from, to time.Time) []time.Time {
	first := event.StartsAt.In(event.Zone())
	if event.Repeats == "" {
		return []time.Time{first}
	}

	if first.After(to) {
		to = first
	}
	if event.RepeatsUntil != nil && event.RepeatsUntil.Before(to) {
		to = *event.RepeatsUntil
	}

	found := []time.Time{}
	for i := 0; ; i++ {
		var at time.Time

		switch event.Repeats {
		case models.Weekly:
			at = first.AddDate(0, 0, 7*i)
		case models.Fortnightly:
			at = first.AddDate(0, 0, 14*i)
		default:
			at = sameWeekday(first, i)
		}

		if at.After(to) {
			return found
		}
		if !at.Before(from) {
			found = append(found, at)
		}
	}
}

// sameWeekday is the same weekday of a later month, such as its third Friday.
// The fifth one is the last, because most months have only four.
func sameWeekday(first time.Time, months int) time.Time {
	week := (first.Day() - 1) / 7
	start := time.Date(first.Year(), first.Month()+time.Month(months), 1, first.Hour(), first.Minute(), first.Second(), 0, first.Location())
	at := start.AddDate(0, 0, (int(first.Weekday()-start.Weekday())+7)%7+7*week)

	if at.Month() != start.Month() {
		at = at.AddDate(0, 0, -7)
	}

	return at
}

func sameSchedule(a, b models.Event) bool {
	return a.StartsAt.Equal(b.StartsAt) && sameMoment(a.EndsAt, b.EndsAt) && a.Repeats == b.Repeats &&
		sameMoment(a.RepeatsUntil, b.RepeatsUntil) && a.TimeZone == b.TimeZone
}

func endOf(event models.Event, starts time.Time) *time.Time {
	if event.EndsAt == nil {
		return nil
	}

	return new(starts.Add(event.EndsAt.Sub(event.StartsAt)))
}

// reschedule makes the dates follow the event after it changed. Dates that are
// over stay, and so do those that staff added themselves.
func reschedule(ctx context.Context, before, event models.Event) error {
	dates, err := model.Query[models.EventDate]().WhereEq("event_id", event.ID).WhereNotNull("planned_at").
		OrderBy("id").LockForUpdate().Get(ctx)
	if err != nil {
		return err
	}

	// An event that takes place once moves with whoever has a ticket...
	if before.ID != 0 && before.Repeats == "" && event.Repeats == "" && len(dates) == 1 {
		d := dates[0]
		values := db.Values{"planned_at": event.StartsAt, "starts_at": event.StartsAt, "ends_at": event.EndsAt}
		if err := model.Update(ctx, &d, values); err != nil {
			return err
		}

		if d.CanceledAt != nil || d.Over(date.Now(ctx)) {
			return nil
		}

		return tell(ctx, d.ID, outbox.BookingMoved)
	}

	now := date.Now(ctx)
	planned := occurrences(event, now.Add(-24*time.Hour), now.Add(ahead))

	for _, d := range dates {
		if !d.StartsAt.After(now) {
			continue
		}

		if slices.ContainsFunc(planned, d.PlannedAt.Equal) {
			// One that staff moved keeps its own time...
			if d.StartsAt.Equal(*d.PlannedAt) {
				if err := model.Update(ctx, &d, db.Values{"ends_at": endOf(event, d.StartsAt)}); err != nil {
					return err
				}
			}

			continue
		}

		if err := drop(ctx, event, d); err != nil {
			return err
		}
	}

	_, err = extend(ctx, event)

	return err
}

// drop removes a date that no longer follows from the event, unless someone
// has a ticket for it.
func drop(ctx context.Context, event models.Event, d models.EventDate) error {
	bookings, err := model.Query[models.Booking]().WhereEq("event_date_id", d.ID).Get(ctx)
	if err != nil {
		return err
	}

	active := slices.ContainsFunc(bookings, func(b models.Booking) bool { return b.Status != models.BookingCanceled })

	switch {
	case len(bookings) == 0:
		return model.Delete(ctx, &d)
	case d.CanceledAt != nil:
		return nil
	case !active:
		return model.Update(ctx, &d, db.Values{"canceled_at": date.Now(ctx)})
	}

	return &Problem{"starts_at", "People have tickets for " + d.StartsAt.In(event.Zone()).Format("January 2") +
		", which isn't one of the new dates. Move or cancel that date first."}
}

// extend adds the dates that a repeating event doesn't have yet.
func extend(ctx context.Context, event models.Event) (added int64, err error) {
	now := date.Now(ctx)

	for _, at := range occurrences(event, now.Add(-24*time.Hour), now.Add(ahead)) {
		inserted, err := db.Table("event_dates").InsertOrIgnore(ctx, db.Values{
			"event_id": event.ID, "planned_at": at, "starts_at": at, "ends_at": endOf(event, at), "created_at": now, "updated_at": now,
		})
		if err != nil {
			return added, err
		}
		added += inserted
	}

	return added, nil
}

// Work keeps the dates of repeating events known for a while ahead.
func Work(ctx context.Context) error {
	now := date.Now(ctx)
	repeating, err := model.Query[models.Event]().WhereNe("repeats", "").
		WhereRaw("(repeats_until is null or repeats_until > ?)", now).OrderBy("id").Get(ctx)
	failures := []error{err}

	for _, event := range repeating {
		err := db.Transaction(ctx, func(ctx context.Context) error {
			// Someone may be changing how it repeats...
			if _, err := model.Query[models.Article]().LockForUpdate().Find(ctx, event.ArticleID); err != nil {
				return err
			}
			current, err := model.Find[models.Event](ctx, event.ID)
			if err != nil {
				return err
			}

			added, err := extend(ctx, current)
			if err != nil || added == 0 {
				return err
			}

			return announce(ctx, current.ID)
		})
		if err != nil && !db.IsNotFound(err) {
			failures = append(failures, fmt.Errorf("the dates of event %d: %w", event.ID, err))
		}
	}

	return errors.Join(failures...)
}
