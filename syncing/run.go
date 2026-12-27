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
	// advanced says that a read of everything got further.
	advanced bool
	// interludeAt is when a read of everything is next interrupted for what
	// can't wait.
	interludeAt time.Time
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

	if err := r.send(ctx); err != nil {
		return err
	}

	// Orders come last, because a wrong count does more harm than a late
	// order...
	if r.job.Kind != onlySends || r.connection.OrdersBehind {
		return r.copyOrders(ctx)
	}

	return nil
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

		// A long read may be interrupted often, and still get there...
		before := r.connection.Failures
		if r.advanced {
			before = 0
		}
		values = db.Values{"failures": before + 1, "last_error": r.job.Error, "due_at": retryAt(ctx, before)}
	}

	if values != nil {
		if _, err := model.Query[models.SyncConnection]().WhereEq("id", r.connection.ID).Update(ctx, values); err != nil {
			return err
		}
	}

	quiet := r.job.Received+r.job.Sent+r.job.Failed+r.job.Orders == 0 && r.job.Kind != readsAll
	if r.job.Status == models.SyncSucceeded && quiet {
		return model.Delete(ctx, &r.job)
	}

	return model.Save(ctx, &r.job)
}

const signInExpired = "The sign-in has expired. Connect the account again."

func explain(err error) string {
	switch {
	case errors.Is(err, connector.ErrSignIn):
		return signInExpired
	case errors.Is(err, context.DeadlineExceeded):
		return "The other system took too long to answer."
	}

	return err.Error()
}

func (r *run) progress(ctx context.Context) error { return model.Save(ctx, &r.job) }

func (r *run) read(ctx context.Context) error {
	c, start := r.connection, date.Now(ctx)

	// This comes first, so that a notification that arrives during the read
	// leads to another one...
	next := start.Add(max(r.traits.Every, 10*time.Second))
	if err := r.update(ctx, db.Values{"due_at": next}); err != nil {
		return err
	}

	located, err := model.Query[models.SyncLocation]().WhereEq("sync_connection_id", c.ID).Exists(ctx)
	if err != nil {
		return err
	}

	if r.job.Kind == readsAll || !located {
		if err := UpdateLocations(ctx, c.ID, r.client); err != nil {
			return err
		}
	}

	var full *fullRead
	read := func(yield func(connector.Batch) error) error {
		return r.client.Read(ctx, c.ReadSince.Add(-overlap), yield)
	}

	if r.job.Kind == readsAll {
		r.subscribe(ctx)

		if full, err = r.fullRead(ctx); err != nil {
			return err
		}

		// What changed after the first part was read is found by the next read...
		start = full.started
		read = func(yield func(connector.Batch) error) error {
			if resumer, ok := r.client.(connector.Resumer); ok {
				return resumer.ReadFrom(ctx, full.bookmark, yield)
			}

			return r.client.Read(ctx, time.Time{}, yield)
		}
	}

	err = read(func(batch connector.Batch) error {
		if err := r.take(ctx, batch); err != nil {
			return err
		}

		r.job.Checked += len(batch.Products)

		if full != nil {
			if err := r.passed(ctx, full, batch); err != nil {
				return err
			}

			if err := r.interlude(ctx, full); err != nil {
				return err
			}
		}

		return r.progress(ctx)
	})
	if err != nil {
		if full != nil {
			err = errors.Join(err, r.stuck(ctx, full, err))
		}

		return err
	}

	earlier := []string{}
	if full != nil {
		if err := r.added(ctx, full); err != nil {
			return err
		}

		if err := r.markMissing(ctx, full.products, full.variants); err != nil {
			return err
		}
		earlier = full.earlier
	}

	if err := r.confirm(ctx, earlier); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := r.update(ctx, db.Values{"read_since": start, "last_read_at": date.Now(ctx)}); err != nil || full == nil {
			return err
		}

		return r.finished(ctx, full)
	})
}

// confirm ends the wait for an answer after a count was sent. It would have
// been read by now, unless it was sent after an earlier part of this read.
func (r *run) confirm(ctx context.Context, earlier []string) error {
	_, err := db.Exec(ctx, `
		update sync_levels l set sending = null from sync_records r
		where r.id = l.sync_record_id and r.sync_connection_id = ? and l.sending is not null
			and not r.external_id = any(?::text[])`, r.connection.ID, append([]string{}, earlier...))

	return err
}

// take brings in what a system has.
func (r *run) take(ctx context.Context, batch connector.Batch) error {
	for _, p := range batch.Products {
		err := changing(ctx, &r.job.ID, func(ctx context.Context, e *engine) error {
			if known, err := e.knows(ctx, r.connection.ID, p); err != nil || !known {
				return err
			}

			received, err := e.absorb(ctx, r.connection.ID, p, delivery{})
			r.job.Received += received

			return err
		})
		if err != nil {
			return err
		}
	}

	for counts := range slices.Chunk(batch.Levels, 200) {
		err := changing(ctx, &r.job.ID, func(ctx context.Context, e *engine) error {
			received, err := e.count(ctx, r.connection.ID, counts)
			r.job.Received += received

			return err
		})
		if err != nil {
			return err
		}
	}

	for _, p := range batch.Products {
		if p.Ended {
			if err := r.listingEnded(ctx, p.ID); err != nil {
				return err
			}
		}
	}

	return nil
}

func (r *run) update(ctx context.Context, values db.Values) error {
	_, err := model.Query[models.SyncConnection]().WhereEq("id", r.connection.ID).Update(ctx, values)

	return err
}

func (r *run) subscribe(ctx context.Context) {
	notifier, ok := r.client.(connector.Notifier)
	if !ok || !store.First(ctx).Production || !strings.HasPrefix(store.First(ctx).URL, "https://") {
		return
	}

	address := fmt.Sprintf("%s/api/sync/%d/notifications", strings.TrimRight(store.First(ctx).URL, "/"), r.connection.ID)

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

	if len(gone) > 0 && len(products) == 0 && !r.traits.Lists {
		return errors.New("the account has no products anymore, so nothing was changed. Check that it is the right account")
	}

	if _, err := db.Exec(ctx, `
		update sync_listings set status = ?, external_id = '', updated_at = now()
		where sync_connection_id = ? and status = ? and not 'slate-' || id = any(?)`,
		models.ListingEnded, r.connection.ID, models.ListingLive, products); err != nil {
		return err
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
