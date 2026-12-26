package syncing

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	stockBatch = 50
	// settling is how long a system may go on showing a count that was
	// replaced.
	settling = time.Minute
)

type spot struct{ variantID, placeID int64 }

// count takes in how many units a connection has. In two-way sync the
// difference to the last count is what was sold or added there, so changes in
// two systems at once add up instead of replacing each other.
func (e *engine) count(ctx context.Context, connectionID int64, now []connector.Level) (received int, err error) {
	if len(now) == 0 {
		return 0, nil
	}

	ids := make([]string, len(now))
	for i, l := range now {
		ids[i] = l.VariantID
	}

	records, err := model.Query[models.SyncRecord]().WhereEq("sync_connection_id", connectionID).WhereNotNull("sync_variant_id").
		WhereIn("external_id", ids).WhereEq("tracked", true).Get(ctx)
	if err != nil {
		return 0, err
	}

	locations, err := model.Query[models.SyncLocation]().WhereEq("sync_connection_id", connectionID).WhereNotNull("sync_place_id").Get(ctx)
	if err != nil {
		return 0, err
	}

	recordOf, recordIDs, variantIDs := map[string]models.SyncRecord{}, []int64{}, []int64{}
	for _, r := range records {
		recordOf[*r.ExternalID] = r
		recordIDs = append(recordIDs, r.ID)
		variantIDs = append(variantIDs, *r.SyncVariantID)
	}

	locationOf := map[string]models.SyncLocation{}
	for _, l := range locations {
		locationOf[l.ExternalID] = l
	}

	levels, err := model.Query[models.SyncLevel]().WhereIn("sync_record_id", recordIDs).Get(ctx)
	if err != nil {
		return 0, err
	}

	stocks, err := model.Query[models.SyncStock]().WhereIn("sync_variant_id", variantIDs).Get(ctx)
	if err != nil {
		return 0, err
	}

	bundles, err := e.bundles(ctx, variantIDs)
	if err != nil {
		return 0, err
	}

	levelOf := map[[2]int64]*models.SyncLevel{}
	for i, l := range levels {
		levelOf[[2]int64{l.SyncRecordID, l.SyncLocationID}] = &levels[i]
	}

	stockOf := map[spot]*models.SyncStock{}
	for i, s := range stocks {
		stockOf[spot{s.SyncVariantID, s.SyncPlaceID}] = &stocks[i]
	}

	var changes []models.SyncChange
	counts := e.reads(connector.Stock, connectionID)

	for _, counted := range now {
		r, linked := recordOf[counted.VariantID]
		location, mapped := locationOf[counted.LocationID]
		if !linked || !mapped {
			continue
		}

		key := [2]int64{r.ID, location.ID}
		level := levelOf[key]
		if level == nil {
			level = &models.SyncLevel{SyncRecordID: r.ID, SyncLocationID: location.ID}
			levelOf[key] = level
		}

		if outdated(ctx, level, counted.Quantity) {
			continue
		}

		at := spot{*r.SyncVariantID, *location.SyncPlaceID}

		if after, ok := e.recount(stockOf[at], level, e.leads(connectionID, bundles[at.variantID]), counted.Quantity); ok && counts {
			before := ""
			if stock := stockOf[at]; stock != nil {
				before = strconv.FormatInt(stock.Quantity, 10)
				stock.Quantity = after
			} else {
				stockOf[at] = &models.SyncStock{SyncVariantID: at.variantID, SyncPlaceID: at.placeID, Quantity: after}
			}

			if err := models.Save(ctx, stockOf[at].ID, stockOf[at]); err != nil {
				return received, err
			}

			if before != "" {
				received++
				changes = append(changes, models.SyncChange{
					SyncJobID: e.jobID, SyncConnectionID: connectionID, SyncProductID: r.SyncProductID, SyncVariantID: r.SyncVariantID,
					SyncPlaceID: location.SyncPlaceID, Kind: models.SyncReceived, Field: connector.Stock,
					Before: before, After: strconv.FormatInt(after, 10),
				})
			}
		}

		if level.ID != 0 && level.Sending == nil && level.Quantity != nil && *level.Quantity == counted.Quantity {
			continue
		}

		level.Quantity, level.Sending = &counted.Quantity, nil
		if err := models.Save(ctx, level.ID, level); err != nil {
			return received, err
		}
	}

	if err := e.settleStock(ctx, variantIDs); err != nil {
		return received, err
	}

	return received, model.InsertMany(ctx, changes)
}

// outdated reports whether a count is the one that was replaced a moment ago.
// Taking it for a new one would add back what was just sold. If it is right
// after all, the next read has it again.
func outdated(ctx context.Context, level *models.SyncLevel, now int64) bool {
	return level.SentAt != nil && level.SentFrom != nil && *level.SentFrom == now && *level.Quantity != now &&
		date.Now(ctx).Sub(*level.SentAt) < settling
}

// isBundle is true for the record r of a bundle in Slate. How many there are
// comes from the stock of what is in it, which nobody else knows.
const isBundle = `(r.external_id in (select bundle_id::text from bundle_items)
	and r.sync_connection_id in (select id from sync_connections where connector = '` + SlateConnector + `'))`

// bundles returns which of the synced variants are bundles in Slate.
func (e *engine) bundles(ctx context.Context, variantIDs []int64) (map[int64]bool, error) {
	ids, err := db.Select[int64](ctx, "select r.sync_variant_id from sync_records r where r.sync_variant_id = any(?) and "+isBundle, variantIDs)

	bundles := map[int64]bool{}
	for _, id := range ids {
		bundles[id] = true
	}

	return bundles, err
}

// leads reports whether a connection is right about the stock of a variant.
func (e *engine) leads(connectionID int64, bundle bool) bool {
	if bundle && e.mode(connector.Stock) == models.SyncTwoWays {
		return e.connections[connectionID].Connector == SlateConnector
	}

	return e.isSource(connector.Stock, connectionID)
}

// recount works out what a connection's new count means for everyone's, and
// reports whether that changes. The source is the connection that is right when
// two of them start out with different counts.
func (e *engine) recount(stock *models.SyncStock, level *models.SyncLevel, source bool, now int64) (int64, bool) {
	mode := e.mode(connector.Stock)

	switch {
	case mode == models.SyncOff || mode == models.SyncOneWay && !source:
		return 0, false
	case stock == nil:
		return now, true
	case mode == models.SyncOneWay || level.Quantity == nil && source:
		return now, stock.Quantity != now
	case level.Quantity == nil:
		return 0, false
	}

	change := now - *level.Quantity

	if level.Sending != nil {
		if now == *level.Sending || change == 0 {
			return 0, false
		}

		// Nobody knows whether the last count arrived. The lower answer can
		// make a unit unavailable, the higher one could sell it twice...
		change = min(change, now-*level.Sending)
	}

	return stock.Quantity + change, change != 0
}

// settleStock works out which counts still have to be sent, for some variants
// or for all when ids is nil.
func (e *engine) settleStock(ctx context.Context, variantIDs []int64) error {
	receivers := []int64{}
	mode := e.mode(connector.Stock)

	for id := range e.connections {
		if e.writes(connector.Stock, id) {
			receivers = append(receivers, id)
		}
	}

	all := variantIDs == nil

	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`delete from sync_levels l using sync_records r
			where r.id = l.sync_record_id and (not r.tracked or r.missing) and (? or r.sync_variant_id = any(?))`, []any{all, variantIDs}},
		{`insert into sync_levels (sync_record_id, sync_location_id, created_at, updated_at)
			select r.id, o.id, now(), now()
			from sync_records r
			join sync_stocks s on s.sync_variant_id = r.sync_variant_id
			join sync_locations o on o.sync_connection_id = r.sync_connection_id and o.sync_place_id = s.sync_place_id
			where r.external_id is not null and r.tracked and not r.missing and r.sync_connection_id = any(?) and (? or r.sync_variant_id = any(?))
			on conflict do nothing`, []any{receivers, all, variantIDs}},
		{`update sync_levels l set waiting = w.waiting, error = '', attempts = 0, retry_at = null, updated_at = now()
			from (
				select l.id, coalesce(r.sync_connection_id = any(?) and not p.paused and (? or not ` + isBundle + `) and case
					when l.quantity is null then s.quantity > 0
					else l.quantity <> s.quantity and l.quantity <> greatest(s.quantity, 0)
				end, false) as waiting
				from sync_levels l
				join sync_records r on r.id = l.sync_record_id
				join sync_products p on p.id = r.sync_product_id
				join sync_locations o on o.id = l.sync_location_id
				left join sync_stocks s on s.sync_variant_id = r.sync_variant_id and s.sync_place_id = o.sync_place_id
				where ? or r.sync_variant_id = any(?)
			) w where w.id = l.id and w.waiting <> l.waiting`, []any{receivers, mode == models.SyncTwoWays, all, variantIDs}},
	} {
		if _, err := db.Exec(ctx, statement.sql, statement.args...); err != nil {
			return err
		}
	}

	return nil
}

// restock starts over with the counts of the source of truth. In two-way sync,
// what the source doesn't have is taken from another connection.
func (e *engine) restock(ctx context.Context) error {
	if _, err := db.Exec(ctx, "delete from sync_stocks"); err != nil {
		return err
	}

	counted := []int64{}
	for id := range e.connections {
		if e.reads(connector.Stock, id) {
			counted = append(counted, id)
		}
	}

	rule := e.rules[connector.Stock]
	if rule.SyncConnectionID != nil && rule.Mode != models.SyncOff {
		if _, err := db.Exec(ctx, `
			insert into sync_stocks (sync_variant_id, sync_place_id, quantity, created_at, updated_at)
			select distinct on (r.sync_variant_id, o.sync_place_id) r.sync_variant_id, o.sync_place_id, l.quantity, now(), now()
			from sync_levels l
			join sync_records r on r.id = l.sync_record_id
			join sync_locations o on o.id = l.sync_location_id
			where l.quantity is not null and o.sync_place_id is not null and r.sync_connection_id = any(?)
			order by r.sync_variant_id, o.sync_place_id, `+isBundle+` desc, r.sync_connection_id = ? desc, r.sync_connection_id`,
			counted, *rule.SyncConnectionID); err != nil {
			return err
		}
	}

	return e.settleStock(ctx, nil)
}

type waitingLevel struct {
	ID            int64
	SyncProductID int64
	SyncVariantID int64
	SyncPlaceID   int64
	ParentID      string
	ExternalID    string
	StockID       string
	LocationID    string
	Quantity      *int64
	Target        int64
	Attempts      int
}

func waitingLevels(ctx context.Context, c models.SyncConnection, limit int) ([]waitingLevel, error) {
	return db.Select[waitingLevel](ctx, `
		select l.id, r.sync_product_id, r.sync_variant_id, o.sync_place_id, r.parent_id, r.external_id, r.stock_id,
			o.external_id as location_id, l.quantity, greatest(s.quantity, 0) as target, l.attempts
		from sync_levels l
		join sync_records r on r.id = l.sync_record_id
		join sync_locations o on o.id = l.sync_location_id
		join sync_stocks s on s.sync_variant_id = r.sync_variant_id and s.sync_place_id = o.sync_place_id
		where l.waiting and l.sending is null and r.sync_connection_id = ? and (l.retry_at is null or l.retry_at <= ?) and `+onlyChosen+`
		order by l.updated_at, l.id limit ?`, c.ID, date.Now(ctx), c.SendsChosen, limit)
}

// sendStock sends one batch of counts, and reports whether there was one.
func (r *run) sendStock(ctx context.Context) (bool, error) {
	levels, err := waitingLevels(ctx, r.connection, cmp.Or(r.traits.Batch, stockBatch))
	if err != nil || len(levels) == 0 {
		return false, err
	}

	changes := make([]connector.StockChange, len(levels))
	for i, l := range levels {
		changes[i] = connector.StockChange{
			ProductID: l.ParentID, VariantID: l.ExternalID, StockID: l.StockID, LocationID: l.LocationID, From: l.Quantity, To: l.Target,
		}
	}

	// If no answer comes back, the next read has to know what may have been
	// written...
	err = db.Transaction(ctx, func(ctx context.Context) error {
		for _, l := range levels {
			if _, err := db.Exec(ctx, "update sync_levels set sending = ? where id = ?", l.Target, l.ID); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return false, err
	}

	results, err := r.client.SetStock(ctx, changes)
	if err == nil && len(results) != len(changes) {
		err = errors.New("the connector didn't answer for every count")
	}
	if err != nil {
		return false, err
	}

	return true, changing(ctx, &r.job.ID, func(ctx context.Context, e *engine) error {
		var variantIDs []int64
		var counted []connector.Level
		var lines []models.SyncChange

		for i, result := range results {
			l := levels[i]
			variantIDs = append(variantIDs, l.SyncVariantID)

			line := models.SyncChange{
				SyncJobID: &r.job.ID, SyncConnectionID: r.connection.ID, SyncProductID: l.SyncProductID, SyncVariantID: &l.SyncVariantID,
				SyncPlaceID: &l.SyncPlaceID, Kind: models.SyncSent, Field: connector.Stock, After: strconv.FormatInt(l.Target, 10),
			}
			if l.Quantity != nil {
				line.Before = strconv.FormatInt(*l.Quantity, 10)
			}

			values := db.Values{"sending": nil, "quantity": l.Quantity, "error": "", "attempts": 0, "retry_at": (*time.Time)(nil)}

			switch {
			case result.Err != nil:
				r.job.Failed++
				values["error"], values["attempts"], values["retry_at"] = result.Err.Error(), l.Attempts+1, retryAt(ctx, l.Attempts)

				if line.Kind, line.Message = models.SyncRefused, result.Err.Error(); l.Attempts == 0 {
					lines = append(lines, line)
				}
			case result.Quantity != l.Target:
				counted = append(counted, connector.Level{VariantID: l.ExternalID, LocationID: l.LocationID, Quantity: result.Quantity})
			default:
				r.job.Sent++
				values["quantity"], values["sent_from"], values["sent_at"] = l.Target, l.Quantity, date.Now(ctx)
				lines = append(lines, line)
			}

			if _, err := model.Query[models.SyncLevel]().WhereEq("id", l.ID).Update(ctx, values); err != nil {
				return err
			}
		}

		if err := e.settleStock(ctx, variantIDs); err != nil {
			return err
		}

		if err := model.InsertMany(ctx, lines); err != nil {
			return err
		}

		received, err := e.count(ctx, r.connection.ID, counted)
		r.job.Received += received

		return err
	})
}
