package syncing

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	productBatch = 5
	// A connection stops when more products than this, and more than a tenth
	// of them, would change at once.
	holdAbove = 25
)

func maySend(c models.SyncConnection) bool { return c.Enabled && c.Writes() && c.FirstReadAt != nil }

// send writes what the connection is missing. Stock always goes first, because
// a wrong count can sell something that isn't there.
func (r *run) send(ctx context.Context) error {
	started := date.Now(ctx)

	for date.Now(ctx).Sub(started) < sendFor {
		c, err := model.Find[models.SyncConnection](ctx, r.connection.ID)
		if err != nil {
			return err
		}
		changed := !maps.Equal(c.Settings.Value, r.connection.Settings.Value)
		r.connection = c

		if !maySend(c) {
			return nil
		}

		// Staff may have changed what it asks for things...
		if changed {
			if r.client, err = Open(ctx, c); err != nil {
				return err
			}
		}

		sent, err := r.sendStock(ctx)
		if err != nil {
			return err
		}

		if !sent {
			if sent, err = r.sendListings(ctx); err != nil {
				return err
			}
		}

		if !sent {
			held, err := r.hold(ctx)
			if err != nil || held {
				return err
			}

			if sent, err = r.sendProducts(ctx); err != nil {
				return err
			}
		}

		if !sent {
			if c.Approved {
				return r.update(ctx, db.Values{"approved": false})
			}

			return nil
		}

		if err := r.progress(ctx); err != nil {
			return err
		}
	}

	return nil
}

// hold stops product changes when there are suspiciously many, such as after
// an import that emptied every price.
func (r *run) hold(ctx context.Context) (bool, error) {
	if r.connection.Approved {
		return false, nil
	}

	waiting, err := WaitingFor(ctx, r.connection)
	if err != nil {
		return false, err
	}

	// Slate's own catalog is where everything comes together, so filling it
	// needs no approval, and neither does what staff chose themselves...
	changes := waiting.Products - waiting.ChosenProducts
	if r.connection.Connector != SlateConnector {
		changes += waiting.Additions - waiting.ChosenAdditions
	}

	linked, err := model.Query[models.SyncRecord]().WhereEq("sync_connection_id", r.connection.ID).WhereNull("sync_variant_id").Count(ctx)
	if err != nil {
		return false, err
	}

	held := changes > max(holdAbove, linked/10)
	if held != r.connection.Held {
		err = r.update(ctx, db.Values{"held": held})
	}

	return held, err
}

// Waiting counts what a connection would be sent.
type Waiting struct {
	Products  int `json:"products"`
	Additions int `json:"additions"`
	Levels    int `json:"levels"`
	// ChosenProducts and ChosenAdditions are those that staff asked for one by
	// one, or from a list. Chosen is how many products they want there in all.
	ChosenProducts  int `json:"-"`
	ChosenAdditions int `json:"chosen_additions"`
	Chosen          int `json:"chosen"`
	// Pending counts the products that changed rules still have to be applied
	// to. Until there are none, the other numbers are too low.
	Pending int `json:"pending"`
}

func WaitingFor(ctx context.Context, c models.SyncConnection) (Waiting, error) {
	counted, err := db.SelectOne[Waiting](ctx, `select
		(select count(distinct case when sync_variant_id is null then external_id else parent_id end)
			from sync_records r where sync_connection_id = ? and waiting <> '[]' and `+onlyChosen+`) as products,
		(select count(*) from sync_records r join sync_choices h on h.sync_product_id = r.sync_product_id and h.sync_connection_id = r.sync_connection_id
			where r.sync_connection_id = ? and r.waiting = '["status"]' and h.pending) as chosen_products,
		(select count(*) from sync_choices where sync_connection_id = ? and offered) as chosen,
		0 as additions, 0 as chosen_additions,
		(select count(*) from sync_levels l join sync_records r on r.id = l.sync_record_id
			where r.sync_connection_id = ? and l.waiting and `+onlyChosen+`) as levels,
		(select count(*) from sync_products where reseed <> '[]') as pending`, c.ID, c.SendsChosen, c.ID, c.ID, c.ID, c.SendsChosen)
	if err != nil {
		return counted, err
	}

	if counted.Additions, err = Additions(ctx, c, false); err != nil || counted.Additions == 0 {
		return counted, err
	}

	counted.ChosenAdditions, err = Additions(ctx, c, true)

	return counted, err
}

// Additions counts the products that a connection will be given. With only
// set, it leaves out what its settings ask for, and counts what staff chose.
func Additions(ctx context.Context, c models.SyncConnection, only bool) (int, error) {
	e, err := load(ctx)
	if err != nil || !e.traits[c.ID].Creates {
		return 0, err
	}

	wanted, args, err := addsTo(c, only)
	if err != nil {
		return 0, err
	}

	query, args := additionsTo(c, wanted, args, false, date.Now(ctx))

	return db.SelectOne[int](ctx, "select count(*) from ("+query+") a", args...)
}

// target is one of a connection's products.
type target struct {
	ProductID int64
	// ExternalID is empty when the connection doesn't have the product.
	ExternalID string
	// Adds is set when the product, or a variant of it, isn't there yet.
	Adds bool
}

func waitingProducts(ctx context.Context, c models.SyncConnection, limit int) ([]target, error) {
	return db.Select[target](ctx, `
		select r.sync_product_id as product_id, case when r.sync_variant_id is null then r.external_id else r.parent_id end as external_id
		from sync_records r join sync_products p on p.id = r.sync_product_id
		where r.sync_connection_id = ? and r.waiting <> '[]' and p.reseed = '[]' and (r.retry_at is null or r.retry_at <= ?) and `+onlyChosen+`
		group by 1, 2 order by min(r.updated_at), 1 limit ?`, c.ID, date.Now(ctx), c.SendsChosen, limit)
}

func waitingAdditions(ctx context.Context, c models.SyncConnection, limit int) ([]target, error) {
	wanted, args, err := addsTo(c, false)
	if err != nil || wanted == "false" {
		return nil, err
	}

	query, args := additionsTo(c, wanted, args, true, date.Now(ctx))

	return db.Select[target](ctx, query+" order by p.id limit ?", append(args, limit)...)
}

func (r *run) sendProducts(ctx context.Context) (bool, error) {
	targets, err := waitingProducts(ctx, r.connection, productBatch)
	if err != nil {
		return false, err
	}

	if len(targets) == 0 {
		if targets, err = waitingAdditions(ctx, r.connection, productBatch); err != nil {
			return false, err
		}
	}

	for _, t := range targets {
		if err := r.sendProduct(ctx, t); err != nil {
			return false, err
		}
	}

	return len(targets) > 0, nil
}

func (r *run) sendProduct(ctx context.Context, t target) error {
	e, err := load(ctx)
	if err != nil {
		return err
	}

	f, err := e.family(ctx, t.ProductID)
	if err != nil {
		return ignoreMissing(err)
	}

	// The rules may have changed since this was decided...
	f.settle()

	change, written := f.changeFor(r.connection.ID, t.ExternalID)
	adds := false

	if len(change.Fields) == 0 && len(change.Variants) == 0 {
		if !t.Adds || f.declined(r.connection.ID) {
			return r.resettle(ctx, t)
		}

		change, written = f.additionFor(r.connection.ID, t.ExternalID)
		if adds = true; len(change.Variants) == 0 {
			return r.resettle(ctx, t)
		}
	}

	saved, err := r.client.Save(ctx, change)
	if err != nil {
		if stored := r.refuse(ctx, t, adds, err); stored != nil {
			return errors.Join(err, stored)
		}

		if _, ok := errors.AsType[*connector.Problem](err); ok {
			r.job.Failed++

			return nil
		}

		return err
	}

	if adds {
		written.recognize(f, change, saved)
	}

	r.job.Sent++

	return changing(ctx, &r.job.ID, func(ctx context.Context, e *engine) error {
		if err := r.forgetOldPrices(ctx, written); err != nil {
			return err
		}

		written.shortcoming = saved.Shortcoming
		_, err := e.absorb(ctx, r.connection.ID, saved, written)

		return err
	})
}

// forgetOldPrices leaves prices out of what was delivered when staff changed how
// a marketplace asks for them in the meantime, so that they are sent again.
func (r *run) forgetOldPrices(ctx context.Context, written delivery) error {
	if !r.traits.Lists {
		return nil
	}

	c, err := model.Find[models.SyncConnection](ctx, r.connection.ID)
	if err != nil || connector.SamePrices(c.Settings.Value, r.connection.Settings.Value) {
		return err
	}

	for _, fields := range written.fields {
		delete(fields, connector.Price)
	}

	return nil
}

func (r *run) resettle(ctx context.Context, t target) error {
	return changing(ctx, &r.job.ID, func(ctx context.Context, e *engine) error {
		f, err := e.family(ctx, t.ProductID)
		if err != nil {
			return ignoreMissing(err)
		}

		f.settle()

		return f.save(ctx)
	})
}

// changeFor collects what one of a connection's products is waiting for.
func (f *family) changeFor(connectionID int64, externalID string) (connector.ProductChange, delivery) {
	change := connector.ProductChange{ID: externalID, Options: f.product.Options.V}
	written := delivery{fields: map[string]connector.Fields{}}

	for _, r := range f.records {
		if r.SyncConnectionID != connectionID || len(r.Waiting.V) == 0 || r.ExternalID == nil {
			continue
		}

		switch {
		case r.SyncVariantID == nil && *r.ExternalID == externalID:
			change.Fields = pick(f.product.Fields.V, r.Waiting.V)
			if choice := f.choices[connectionID]; choice != nil && choice.Pending && slices.Contains(r.Waiting.V, connector.Status) {
				change.Fields[connector.Status], change.Channels = f.chosenStatus(connectionID)
			}
			written.fields[""] = change.Fields
		case r.SyncVariantID != nil && r.ParentID == externalID:
			fields := pick(f.variant(*r.SyncVariantID).Fields.V, r.Waiting.V)
			change.Variants = append(change.Variants, connector.VariantChange{ID: *r.ExternalID, Fields: fields})
			written.fields[*r.ExternalID] = fields
		}
	}

	return change, written
}

func pick(fields connector.Fields, names []connector.Field) connector.Fields {
	picked := connector.Fields{}
	for _, name := range names {
		if value, ok := fields[name]; ok {
			picked[name] = value
		}
	}

	return picked
}

// additionFor describes a product, or the variants of it, that a connection
// doesn't have. Products start as drafts, so that someone can look at them,
// unless the connection puts them up for sale right away.
func (f *family) additionFor(connectionID int64, externalID string) (connector.ProductChange, delivery) {
	change := connector.ProductChange{ID: externalID, Options: f.product.Options.V}
	written := delivery{productID: f.product.ID, variants: map[string]int64{}, fields: map[string]connector.Fields{}}
	traits := f.traits[connectionID]

	if externalID == "" {
		change.Fields = pick(f.product.Fields.V, writable(traits, connector.ProductFields))
		if traits.CanWrite(connector.Status) {
			change.Fields[connector.Status] = connector.Draft
			if c := f.connections[connectionID]; c.AddsLive && c.Connector != SlateConnector {
				change.Fields[connector.Status], change.Channels = f.chosenStatus(connectionID)
			}
		}

		written.fields[""] = change.Fields
		change.StoreIDs = f.stores()
	}

	for _, v := range f.variants {
		if r := f.variantRecord(connectionID, v.ID); r == nil || r.ExternalID == nil {
			change.Variants = append(change.Variants, connector.VariantChange{
				Fields: pick(v.Fields.V, writable(traits, connector.VariantFields)), OptionValues: v.OptionValues.V,
			})
		}
	}

	return change, written
}

// stores are those of the connections that have the product.
func (f *family) stores() []int64 {
	ids := []int64{}
	for _, r := range f.records {
		if r.SyncVariantID == nil && r.ExternalID != nil {
			ids = append(ids, f.connections[r.SyncConnectionID].StoreID)
		}
	}
	slices.Sort(ids)

	return slices.Compact(ids)
}

func writable(traits connector.Traits, fields []connector.Field) []connector.Field {
	return slices.DeleteFunc(slices.Clone(fields), func(f connector.Field) bool { return !traits.CanWrite(f) })
}

// recognize finds out which of the saved variants are the added ones.
func (d *delivery) recognize(f *family, change connector.ProductChange, saved connector.Product) {
	for _, v := range f.variants {
		sku := v.Fields.V[connector.SKU]

		added := slices.IndexFunc(change.Variants, func(c connector.VariantChange) bool { return c.Fields[connector.SKU] == sku })
		if added < 0 {
			continue
		}

		for _, s := range saved.Variants {
			if strings.EqualFold(s.Fields[connector.SKU], sku) || len(saved.Variants) == 1 && len(change.Variants) == 1 {
				d.variants[s.ID] = v.ID
				d.fields[s.ID] = maps.Clone(change.Variants[added].Fields)

				break
			}
		}
	}
}

// refuse notes on a product why it couldn't be sent, and when to try again.
func (r *run) refuse(ctx context.Context, t target, adds bool, failure error) error {
	_, problem := errors.AsType[*connector.Problem](failure)

	return changing(ctx, &r.job.ID, func(ctx context.Context, e *engine) error {
		f, err := e.family(ctx, t.ProductID)
		if err != nil {
			return ignoreMissing(err)
		}

		var refused []*models.SyncRecord

		for _, record := range f.records {
			mine := record.SyncConnectionID == r.connection.ID

			if mine && !adds && len(record.Waiting.V) > 0 && (value(record.ExternalID) == t.ExternalID || record.ParentID == t.ExternalID) ||
				mine && adds && record.SyncVariantID == nil {
				refused = append(refused, record)
			}
		}

		if adds && len(refused) == 0 {
			record := models.SyncRecord{
				SyncConnectionID: r.connection.ID, SyncProductID: f.product.ID, Tracked: true,
				Seen: db.NewJSON(connector.Fields{}), Agreed: db.NewJSON(connector.Fields{}), Waiting: db.NewJSON([]connector.Field{}),
			}
			if err := model.Create(ctx, &record); err != nil {
				return err
			}

			refused = append(refused, f.addRecord(record))
		}

		for _, record := range refused {
			if problem && record.Attempts == 0 && record == refused[0] {
				f.log(record, models.SyncRefused, "", "", "", failure.Error())
			}

			at := retryAt(ctx, record.Attempts)
			record.Error, record.RetryAt = explain(failure), &at
			record.Attempts++
		}

		return f.save(ctx)
	})
}
