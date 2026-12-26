package syncing

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// interlude pauses a read of everything, which can take hours, for what can't
// wait that long: what was sold in this system since, and the counts that it
// is missing.
//
// It runs between two pages, so no page that was asked for before a count was
// sent is taken in after it.
func (r *run) interlude(ctx context.Context, full *fullRead) error {
	// The others only have what Slate listed there, and note things of their
	// own after each part...
	if _, large := r.client.(connector.Resumer); !large {
		return nil
	}

	now := date.Now(ctx)
	if r.interludeAt.IsZero() {
		r.interludeAt = full.started.Add(interludeEvery)
	}
	if now.Before(r.interludeAt) {
		return nil
	}

	c, err := model.Find[models.SyncConnection](ctx, r.connection.ID)
	if err != nil {
		return err
	}
	r.connection = c

	// Before the first read is done, nothing depends on it. And when someone
	// asked to start over, that comes next...
	if !c.Enabled || c.FirstReadAt == nil || c.ReadSince == nil || c.FullReadStartedAt == nil {
		return nil
	}

	failure := r.catchUp(ctx, full)

	// Reading gets at least as much time as this took...
	done := date.Now(ctx)
	r.interludeAt = done.Add(max(interludeEvery, done.Sub(now)))

	if failure == nil || ctx.Err() != nil {
		return failure
	}

	// The read itself goes on, and tries this again later...
	r.interludeAt = date.Now(ctx).Add(backoff[1])
	slog.WarnContext(ctx, "sync: could not send during a full read", "connection", c.ID, "error", failure)

	unconfirmed, err := db.Select[string](ctx, `
		select distinct r.external_id from sync_levels l join sync_records r on r.id = l.sync_record_id
		where r.sync_connection_id = ? and l.sending is not null and r.external_id is not null`, c.ID)
	full.earlier = append(full.earlier, unconfirmed...)

	return err
}

func (r *run) catchUp(ctx context.Context, full *fullRead) error {
	started := date.Now(ctx)

	if !r.connection.DueAt.After(started) {
		if err := r.readChanges(ctx, full); err != nil {
			return err
		}
	}

	if !maySend(r.connection) {
		return nil
	}

	for sent := true; sent && date.Now(ctx).Sub(started) < interludeEvery; {
		var err error
		if sent, err = r.sendStock(ctx); err != nil {
			return err
		}
	}

	return nil
}

// readChanges finds what changed in the part that was read already.
func (r *run) readChanges(ctx context.Context, full *fullRead) error {
	start := date.Now(ctx)

	if err := r.update(ctx, db.Values{"due_at": start.Add(max(r.traits.Every, 10*time.Second))}); err != nil {
		return err
	}

	err := r.client.Read(ctx, r.connection.ReadSince.Add(-overlap), func(batch connector.Batch) error {
		if err := r.take(ctx, batch); err != nil {
			return err
		}

		// The bookmark belongs to another list...
		batch.Bookmark = ""

		return r.passed(ctx, full, batch)
	})
	if err != nil {
		return err
	}

	r.connection.ReadSince = &start

	return errors.Join(
		r.confirm(ctx, nil),
		r.update(ctx, db.Values{"read_since": start, "last_read_at": date.Now(ctx)}),
	)
}
