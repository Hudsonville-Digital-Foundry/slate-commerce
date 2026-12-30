package alerts

import (
	"context"
	"encoding/json"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

// gather is how long variants that become low wait for others, to be in one
// email together.
const gather = 15 * time.Minute

// StockEvent says which variants became low.
type StockEvent struct {
	VariantIDs []int64 `json:"variant_ids"`
}

// StockWatched reports whether anyone wants to know about low stock.
func StockWatched(ctx context.Context) (bool, error) {
	names, err := Listening(ctx, outbox.StockLow)

	return len(names) > 0, err
}

// WatchStock notes a variant when a change makes it low. Something that there
// was only ever one of, such as a single card, never becomes low.
func WatchStock(ctx context.Context, event outbox.Event) error {
	var changed inventory.Changed
	if err := json.Unmarshal(event.Data, &changed); err != nil {
		return err
	}

	change := changed.OnHandDelta - changed.CommittedDelta
	if change >= 0 {
		return nil
	}

	// Stock may have changed again since, but the ledger knows what there was...
	left, err := db.SelectOne[int64](ctx, `
		select coalesce(sum(on_hand_delta - committed_delta), 0)::bigint from inventory_movements where variant_id = ? and id <= ?`,
		changed.VariantID, changed.MovementID)
	if err != nil || left > models.LowStock || left-change <= models.LowStock {
		return err
	}

	_, err = db.Exec(ctx, `
		insert into low_stock_notices (variant_id, created_at, updated_at) values (?, ?, ?) on conflict do nothing`,
		changed.VariantID, date.Now(ctx), date.Now(ctx))

	return err
}

// Work tells staff about the variants that became low, once the first has waited
// long enough.
func Work(ctx context.Context) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		notices, err := model.Query[models.LowStockNotice]().OrderBy("id").LockForUpdate().SkipLocked().Get(ctx)
		if err != nil || len(notices) == 0 || notices[0].CreatedAt.After(date.Now(ctx).Add(-gather)) {
			return err
		}

		ids := make([]int64, len(notices))
		for i, notice := range notices {
			ids[i] = notice.VariantID
		}

		if _, err := model.Query[models.LowStockNotice]().WhereIn("id", model.Keys(notices)).Delete(ctx); err != nil {
			return err
		}

		low, err := Low(ctx, ids)
		if err != nil || len(low) == 0 {
			return err
		}

		return outbox.Publish(ctx, outbox.StockLow, StockEvent{ids})
	})
}

// LowVariant is something that is almost gone.
type LowVariant struct {
	Product string
	Title   string
	SKU     string `db:"sku"`
	Left    int64
}

// Low returns those of the variants that are for sale and still low.
func Low(ctx context.Context, variantIDs []int64) ([]LowVariant, error) {
	return db.Select[LowVariant](ctx, `
		select p.title as product, case when jsonb_array_length(v.option_values) > 0 then v.title else '' end as title, v.sku,
			coalesce(sum(l.on_hand - l.committed), 0)::bigint as "left"
		from variants v join products p on p.id = v.product_id
		left join inventory_levels l on l.variant_id = v.id
		where v.id in (?) and v.track_inventory and not v.made_to_order and not v.one_of_a_kind and v.deleted_at is null and p.status = 'active'
			and v.id not in (select bundle_id from bundle_items)
		group by p.id, v.id having coalesce(sum(l.on_hand - l.committed), 0) <= ?
		order by "left", p.title, v.position, v.id`, db.In(variantIDs), models.LowStock)
}
