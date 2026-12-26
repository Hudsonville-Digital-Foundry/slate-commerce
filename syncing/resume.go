package syncing

import (
	"context"
	"errors"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// fullRead is how far reading everything has come. It can take hours, so a
// read that was interrupted goes on from its bookmark. What it came across is
// kept until the end, which is when Slate can tell what is missing.
type fullRead struct {
	started            time.Time
	resumed            bool
	bookmark           string
	products, variants []string
	// The first of each are stored already.
	storedProducts, storedVariants int
	// earlier are the variants that may have been read before a count was sent
	// to them that nobody confirmed.
	earlier []string
}

// afresh makes the next read start from the beginning, because what was read
// so far doesn't count anymore.
func afresh(values db.Values) db.Values {
	values["full_read_at"], values["full_read_started_at"] = nil, nil

	return values
}

func (r *run) fullRead(ctx context.Context) (*fullRead, error) {
	c := r.connection
	_, resumes := r.client.(connector.Resumer)

	// An earlier version of Slate finishes a read without clearing the
	// bookmark...
	finished := c.FullReadAt != nil && c.FullReadStartedAt != nil && !c.FullReadAt.Before(*c.FullReadStartedAt)

	if !resumes || c.FullReadStartedAt == nil || c.FullReadBookmark == "" || finished {
		f := &fullRead{started: date.Now(ctx), products: []string{}, variants: []string{}, earlier: []string{}}

		if _, err := db.Exec(ctx, "delete from sync_sightings where sync_connection_id = ?", c.ID); err != nil {
			return nil, err
		}

		return f, r.update(ctx, db.Values{"full_read_started_at": f.started, "full_read_bookmark": ""})
	}

	f := &fullRead{started: *c.FullReadStartedAt, resumed: true, bookmark: c.FullReadBookmark}

	var err error
	if f.products, err = r.sightings(ctx, false); err != nil {
		return nil, err
	}
	if f.variants, err = r.sightings(ctx, true); err != nil {
		return nil, err
	}

	f.storedProducts, f.storedVariants, f.earlier = len(f.products), len(f.variants), slices.Clone(f.variants)
	r.job.Checked = len(f.products)

	return f, r.progress(ctx)
}

func (r *run) sightings(ctx context.Context, variants bool) ([]string, error) {
	return db.Select[string](ctx, "select external_id from sync_sightings where sync_connection_id = ? and variant = ?", r.connection.ID, variants)
}

// added are the records that Slate itself added to the other system since a
// read started. They may belong to the part that was read before the
// interruption, so they aren't missing.
func (r *run) added(ctx context.Context, f *fullRead) error {
	if !f.resumed {
		return nil
	}

	records, err := model.Query[models.SyncRecord]().WhereEq("sync_connection_id", r.connection.ID).WhereNotNull("external_id").
		WhereGe("updated_at", f.started.Truncate(time.Second)).Get(ctx)
	if err != nil {
		return err
	}

	for _, record := range records {
		if record.SyncVariantID == nil {
			f.products = append(f.products, *record.ExternalID)
		} else {
			f.variants = append(f.variants, *record.ExternalID)
		}
	}

	return nil
}

// passed notes that everything up to a batch has been taken in.
func (r *run) passed(ctx context.Context, f *fullRead, batch connector.Batch) error {
	for _, p := range batch.Products {
		f.products = append(f.products, p.ID)
		for _, v := range p.Variants {
			f.variants = append(f.variants, v.ID)
		}
	}

	if batch.Bookmark == "" {
		return nil
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		for _, seen := range []struct {
			variant bool
			ids     []string
		}{{false, f.products[f.storedProducts:]}, {true, f.variants[f.storedVariants:]}} {
			if len(seen.ids) == 0 {
				continue
			}

			if _, err := db.Exec(ctx, `
				insert into sync_sightings (sync_connection_id, variant, external_id, created_at, updated_at)
				select ?, ?, id, now(), now() from unnest(?::text[]) id on conflict do nothing`, r.connection.ID, seen.variant, seen.ids); err != nil {
				return err
			}
		}

		// It works again, even if it takes hours until everything is read...
		return r.update(ctx, db.Values{"full_read_bookmark": batch.Bookmark, "failures": 0, "last_error": ""})
	})
	if err != nil {
		return err
	}

	f.storedProducts, f.storedVariants = len(f.products), len(f.variants)
	r.advanced = true

	return nil
}

// stuck gives up on a bookmark that the other system doesn't accept, or that
// never leads anywhere, so that the next read starts from the beginning.
func (r *run) stuck(ctx context.Context, f *fullRead, failure error) error {
	_, refused := errors.AsType[*connector.Problem](failure)

	if !f.resumed || r.advanced || ctx.Err() != nil || !refused && r.connection.Failures < len(backoff)-1 {
		return nil
	}

	return r.update(ctx, db.Values{"full_read_started_at": nil})
}

// finished ends a full read, unless something changed in the meantime that
// asks for another one. That one isn't kept from starting.
func (r *run) finished(ctx context.Context, f *fullRead) error {
	if _, err := db.Exec(ctx, "delete from sync_sightings where sync_connection_id = ?", r.connection.ID); err != nil {
		return err
	}

	values := db.Values{"full_read_at": f.started, "full_read_started_at": nil, "full_read_bookmark": ""}
	if r.connection.FirstReadAt == nil {
		values["first_read_at"] = date.Now(ctx)
	}

	_, err := model.Query[models.SyncConnection]().WhereEq("id", r.connection.ID).WhereNotNull("full_read_started_at").Update(ctx, values)

	return err
}
