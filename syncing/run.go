package syncing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// The kinds of job.
const (
	readsAll     = "full"
	readsChanges = "changes"
	onlySends    = "send"
)

// run is one job of one connection.
type run struct {
	connection models.SyncConnection
	traits     connector.Traits
	client     connector.Client
	job        models.SyncJob
}

func syncNow(ctx context.Context, connectionID int64) error {
	// Whoever ran the last job may have finished while this waited...
	c, err := model.Find[models.SyncConnection](ctx, connectionID)
	if err != nil || !c.Enabled {
		return ignoreMissing(err)
	}

	needed, err := hasWork(ctx, c)
	if err != nil || !needed {
		return err
	}

	now := date.Now(ctx)

	if _, err := model.Query[models.SyncJob]().WhereEq("sync_connection_id", c.ID).WhereEq("status", models.SyncRunning).
		Update(ctx, db.Values{"status": models.SyncFailed, "error": "Slate stopped before this was finished.", "finished_at": now}); err != nil {
		return err
	}

	r := &run{connection: c, job: models.SyncJob{SyncConnectionID: c.ID, Kind: onlySends, Status: models.SyncRunning, StartedAt: now}}

	if !c.DueAt.After(now) {
		r.job.Kind = readsChanges

		if c.ReadSince == nil || c.FullReadAt == nil || now.Sub(*c.FullReadAt) >= fullEvery {
			r.job.Kind = readsAll
		}
	}

	if err := model.Create(ctx, &r.job); err != nil {
		return err
	}

	return r.finish(ctx, r.work(ctx))
}

func ignoreMissing(err error) error {
	if db.IsNotFound(err) {
		return nil
	}

	return err
}

func (r *run) work(ctx context.Context) error {
	client, err := Open(ctx, r.connection)
	if err != nil {
		return err
	}
	r.client = client

	_, found, _ := module.From(ctx).Connector(r.connection.Connector)
	r.traits = found.Traits()

	if r.job.Kind != onlySends {
		if err := r.read(ctx); err != nil {
			return err
		}
	}

	return r.send(ctx)
}

func (r *run) finish(ctx context.Context, failure error) error {
	stopped := ctx.Err() != nil
	ctx = context.WithoutCancel(ctx)
	now := date.Now(ctx)

	r.job.Status, r.job.FinishedAt = models.SyncSucceeded, &now
	values := db.Values{"failures": 0, "last_error": ""}

	switch {
	case stopped:
		r.job.Status, r.job.Error = models.SyncFailed, "Slate stopped before this was finished."
		values = nil
	case failure != nil:
		r.job.Status, r.job.Error = models.SyncFailed, explain(failure)
		values = db.Values{"failures": r.connection.Failures + 1, "last_error": r.job.Error, "due_at": retryAt(ctx, r.connection.Failures)}
	}

	if values != nil {
		if _, err := model.Query[models.SyncConnection]().WhereEq("id", r.connection.ID).Update(ctx, values); err != nil {
			return err
		}
	}

	quiet := r.job.Received+r.job.Sent+r.job.Failed == 0 && r.job.Kind != readsAll
	if r.job.Status == models.SyncSucceeded && quiet {
		return model.Delete(ctx, &r.job)
	}

	return model.Save(ctx, &r.job)
}

func explain(err error) string {
	switch {
	case errors.Is(err, connector.ErrSignIn):
		return "The sign-in has expired. Connect the account again."
	case errors.Is(err, context.DeadlineExceeded):
		return "The other system took too long to answer."
	}

	return err.Error()
}

func (r *run) progress(ctx context.Context) error { return model.Save(ctx, &r.job) }

func (r *run) read(ctx context.Context) error {
	c, start := r.connection, date.Now(ctx)
	full := r.job.Kind == readsAll

	// This comes first, so that a notification that arrives during the read
	// leads to another one...
	next := start.Add(max(r.traits.Every, 10*time.Second))
	if err := r.update(ctx, db.Values{"due_at": next}); err != nil {
		return err
	}

	var since time.Time
	if full {
		if err := UpdateLocations(ctx, c.ID, r.client); err != nil {
			return err
		}

		r.subscribe(ctx)
	} else {
		since = c.ReadSince.Add(-overlap)
	}

	products, variants := []string{}, []string{}

	err := r.client.Read(ctx, since, func(batch connector.Batch) error {
		for _, p := range batch.Products {
			err := changing(ctx, &r.job.ID, func(ctx context.Context, e *engine) error {
				received, err := e.absorb(ctx, c.ID, p, delivery{})
				r.job.Received += received

				return err
			})
			if err != nil {
				return err
			}

			if full {
				products = append(products, p.ID)
				for _, v := range p.Variants {
					variants = append(variants, v.ID)
				}
			}
		}

		for counts := range slices.Chunk(batch.Levels, 200) {
			err := changing(ctx, &r.job.ID, func(ctx context.Context, e *engine) error {
				received, err := e.count(ctx, c.ID, counts)
				r.job.Received += received

				return err
			})
			if err != nil {
				return err
			}
		}

		r.job.Checked += len(batch.Products)

		return r.progress(ctx)
	})
	if err != nil {
		return err
	}

	now := date.Now(ctx)
	values := db.Values{"read_since": start, "last_read_at": now}

	if full {
		if err := r.markMissing(ctx, products, variants); err != nil {
			return err
		}

		if values["full_read_at"] = start; c.FirstReadAt == nil {
			values["first_read_at"] = now
		}
	}

	// A count that was sent without an answer would have been read by now...
	if _, err := db.Exec(ctx, `
		update sync_levels l set sending = null from sync_records r
		where r.id = l.sync_record_id and r.sync_connection_id = ? and l.sending is not null`, c.ID); err != nil {
		return err
	}

	return r.update(ctx, values)
}

func (r *run) update(ctx context.Context, values db.Values) error {
	_, err := model.Query[models.SyncConnection]().WhereEq("id", r.connection.ID).Update(ctx, values)

	return err
}

func (r *run) subscribe(ctx context.Context) {
	notifier, ok := r.client.(connector.Notifier)
	if !ok || !store.From(ctx).Production || !strings.HasPrefix(store.From(ctx).URL, "https://") {
		return
	}

	address := fmt.Sprintf("%s/api/sync/%d/notifications", strings.TrimRight(store.From(ctx).URL, "/"), r.connection.ID)

	// Without notifications, changes are still found by looking for them...
	if err := notifier.Subscribe(ctx, address); err != nil {
		slog.WarnContext(ctx, "sync: could not ask for notifications", "connection", r.connection.ID, "error", err)
	}
}

// markMissing notes what a connection doesn't have anymore. Nothing is ever
// deleted anywhere else because of it.
func (r *run) markMissing(ctx context.Context, products, variants []string) error {
	gone, err := db.Select[int64](ctx, `
		select distinct sync_product_id from sync_records
		where sync_connection_id = ? and external_id is not null and not missing
			and not external_id = any(case when sync_variant_id is null then ?::text[] else ?::text[] end)`,
		r.connection.ID, products, variants)
	if err != nil {
		return err
	}

	if len(gone) > 0 && len(products) == 0 {
		return errors.New("the account has no products anymore, so nothing was changed. Check that it is the right account")
	}

	listed := map[bool]map[string]bool{true: {}, false: {}}
	for _, id := range products {
		listed[true][id] = true
	}
	for _, id := range variants {
		listed[false][id] = true
	}

	for _, id := range gone {
		err := changing(ctx, &r.job.ID, func(ctx context.Context, e *engine) error {
			f, err := e.family(ctx, id)
			if err != nil {
				return ignoreMissing(err)
			}

			for _, record := range f.records {
				if record.SyncConnectionID == r.connection.ID && record.ExternalID != nil && !listed[record.SyncVariantID == nil][*record.ExternalID] {
					record.Missing = true
				}
			}

			f.settle()

			return f.save(ctx)
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// UpdateLocations asks a connection for its locations. New ones are matched
// with places where there is no doubt.
func UpdateLocations(ctx context.Context, connectionID int64, client connector.Client) error {
	found, err := client.Locations(ctx)
	if err != nil {
		return err
	}

	return changing(ctx, nil, func(ctx context.Context, _ *engine) error {
		existing, err := model.Query[models.SyncLocation]().WhereEq("sync_connection_id", connectionID).Get(ctx)
		if err != nil {
			return err
		}

		places, err := model.Query[models.SyncPlace]().OrderBy("id").Get(ctx)
		if err != nil {
			return err
		}

		first := len(places) == 0
		taken := map[int64]bool{}
		for _, l := range existing {
			taken[value64(l.SyncPlaceID)] = true
		}

		for _, l := range found {
			at := slices.IndexFunc(existing, func(e models.SyncLocation) bool { return e.ExternalID == l.ID })
			if at >= 0 {
				if err := model.Update(ctx, &existing[at], db.Values{"name": l.Name}); err != nil {
					return err
				}

				continue
			}

			location := models.SyncLocation{SyncConnectionID: connectionID, ExternalID: l.ID, Name: l.Name}

			if first {
				place := models.SyncPlace{Name: l.Name}
				if err := model.Create(ctx, &place); err != nil {
					return err
				}

				location.SyncPlaceID = &place.ID
			} else {
				for _, place := range places {
					only := len(places) == 1 && len(found) == 1
					if !taken[place.ID] && (only || strings.EqualFold(strings.TrimSpace(place.Name), strings.TrimSpace(l.Name))) {
						location.SyncPlaceID = &place.ID
						taken[place.ID] = true

						break
					}
				}
			}

			if err := model.Create(ctx, &location); err != nil {
				return err
			}
		}

		return nil
	})
}
