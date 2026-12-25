// Package inventory is the only code that changes stock. Every change is a
// movement in a ledger, and each movement has a key so that repeating it does
// nothing.
package inventory

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

const SourceSlate = "slate"

// Movement is a change to one variant's stock at one location.
type Movement struct {
	VariantID  int64
	LocationID int64
	OnHand     int64
	Committed  int64
	// Kind is one of the kinds in models, such as models.MovementCounted.
	Kind string
	// Reason is what a person or another system says about it.
	Reason string
	// Source says which system the change came from, so that a module doesn't
	// send a change back to where it came from.
	Source string
	Key    string
	Cause
}

// Cause is what a movement belongs to. Everything is optional.
type Cause struct {
	OrderID       *int64
	FulfillmentID *int64
	RefundID      *int64
	// UserID is the member of staff who did it.
	UserID *int64
}

// Changed is the data of an inventory.changed event.
type Changed struct {
	MovementID     int64  `json:"movement_id"`
	VariantID      int64  `json:"variant_id"`
	LocationID     int64  `json:"location_id"`
	OnHandDelta    int64  `json:"on_hand_delta"`
	CommittedDelta int64  `json:"committed_delta"`
	OnHand         int64  `json:"on_hand"`
	Available      int64  `json:"available"`
	Kind           string `json:"kind"`
	Reason         string `json:"reason"`
	Source         string `json:"source"`
	OrderID        *int64 `json:"order_id"`
}

// Apply makes movements that haven't been made yet, all or none. A movement
// of nothing is still recorded, so that a count that found no difference
// isn't taken for a new one later.
func Apply(ctx context.Context, movements ...Movement) error {
	// Two transactions that touch the same rows must lock them in the same order...
	movements = slices.Clone(movements)
	slices.SortStableFunc(movements, func(a, b Movement) int {
		return cmp.Or(cmp.Compare(a.VariantID, b.VariantID), cmp.Compare(a.LocationID, b.LocationID))
	})

	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, m := range movements {
			if err := apply(ctx, m); err != nil {
				return err
			}
		}

		return nil
	})
}

func apply(ctx context.Context, m Movement) error {
	if m.Source == "" {
		m.Source = SourceSlate
	}

	ids, err := db.Select[int64](ctx, `
		insert into inventory_movements (variant_id, location_id, on_hand_delta, committed_delta, kind, reason, source, key,
			order_id, fulfillment_id, refund_id, user_id, created_at)
		values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		on conflict (key) do nothing
		returning id`,
		m.VariantID, m.LocationID, m.OnHand, m.Committed, m.Kind, m.Reason, m.Source, m.Key,
		m.OrderID, m.FulfillmentID, m.RefundID, m.UserID, date.Now(ctx))
	if err != nil || len(ids) == 0 {
		return err
	}

	if err := addLevel(ctx, m.VariantID, m.LocationID); err != nil {
		return err
	}

	level, err := db.SelectOne[models.InventoryLevel](ctx, `
		update inventory_levels set on_hand = on_hand + ?, committed = committed + ?, updated_at = now()
		where variant_id = ? and location_id = ?
		returning *`, m.OnHand, m.Committed, m.VariantID, m.LocationID)
	if err != nil || m.OnHand == 0 && m.Committed == 0 {
		return err
	}

	return outbox.Publish(ctx, outbox.InventoryChanged, Changed{
		MovementID:     ids[0],
		VariantID:      m.VariantID,
		LocationID:     m.LocationID,
		OnHandDelta:    m.OnHand,
		CommittedDelta: m.Committed,
		OnHand:         level.OnHand,
		Available:      level.Available(),
		Kind:           m.Kind,
		Reason:         m.Reason,
		Source:         m.Source,
		OrderID:        m.OrderID,
	})
}

// SetOnHand records a count of the units on the shelf, with the rest of the
// movement as given.
func SetOnHand(ctx context.Context, count int64, m Movement) error {
	return set(ctx, m, func(level models.InventoryLevel) int64 { return count - level.OnHand })
}

// SetAvailable records a count of the units for sale, for systems that don't
// know which units are promised to orders.
func SetAvailable(ctx context.Context, count int64, m Movement) error {
	return set(ctx, m, func(level models.InventoryLevel) int64 { return count - level.Available() })
}

func set(ctx context.Context, m Movement, difference func(models.InventoryLevel) int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		level, err := lock(ctx, m.VariantID, m.LocationID)
		if err != nil {
			return err
		}

		m.Kind, m.OnHand = models.MovementCounted, difference(level)

		return Apply(ctx, m)
	})
}

func addLevel(ctx context.Context, variantID, locationID int64) error {
	_, err := db.Exec(ctx, `
		insert into inventory_levels (variant_id, location_id, created_at, updated_at) values (?, ?, now(), now())
		on conflict do nothing`, variantID, locationID)

	return err
}

func lock(ctx context.Context, variantID, locationID int64) (models.InventoryLevel, error) {
	if err := addLevel(ctx, variantID, locationID); err != nil {
		return models.InventoryLevel{}, err
	}

	return model.Query[models.InventoryLevel]().
		WhereEq("variant_id", variantID).WhereEq("location_id", locationID).
		LockForUpdate().First(ctx)
}

// OutOfStock is returned when an order asks for more than there is.
type OutOfStock struct {
	Titles []string
}

func (e *OutOfStock) Error() string {
	return "not enough stock for " + strings.Join(e.Titles, ", ")
}

// Reserve commits stock to an order's items, at locations that sell online,
// or reports what there isn't enough of and commits nothing.
func Reserve(ctx context.Context, items []models.OrderItem) error {
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		if item.VariantID != nil {
			ids = append(ids, *item.VariantID)
		}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		tracked, err := models.Kept[models.Variant]().WhereIn("id", ids).WhereEq("track_inventory", true).Pluck[int64](ctx, "id")
		if err != nil {
			return err
		}

		type stock struct {
			VariantID  int64
			LocationID int64
			Available  int64
			Position   int
		}

		levels, err := db.Select[stock](ctx, `
			select l.variant_id, l.location_id, l.on_hand - l.committed as available, o.position
			from inventory_levels l join locations o on o.id = l.location_id
			where l.variant_id = any(?) and o.sells_online and o.deleted_at is null
			order by l.variant_id, l.location_id
			for update of l`, tracked)
		if err != nil {
			return err
		}

		slices.SortStableFunc(levels, func(a, b stock) int { return cmp.Compare(a.Position, b.Position) })

		var movements []Movement
		var short []string

		for _, item := range items {
			if item.VariantID == nil || !slices.Contains(tracked, *item.VariantID) {
				continue
			}

			needed := item.Quantity
			for i := range levels {
				take := min(needed, levels[i].Available)
				if levels[i].VariantID != *item.VariantID || take <= 0 {
					continue
				}

				allocation := models.Allocation{
					OrderItemID: item.ID, VariantID: *item.VariantID, LocationID: levels[i].LocationID, Quantity: take,
				}
				if err := model.Create(ctx, &allocation); err != nil {
					return err
				}

				movements = append(movements, Movement{
					VariantID: allocation.VariantID, LocationID: allocation.LocationID, Committed: take,
					Kind: models.MovementReserved, Key: fmt.Sprintf("reserve:%d", allocation.ID), Cause: Cause{OrderID: &item.OrderID},
				})
				levels[i].Available -= take
				needed -= take
			}

			if needed > 0 {
				short = append(short, item.Title)
			}
		}

		if len(short) > 0 {
			return &OutOfStock{short}
		}

		return Apply(ctx, movements...)
	})
}

// Ship takes units of an order item off the shelf.
func Ship(ctx context.Context, item models.OrderItem, quantity int64, key string, cause Cause) error {
	return draw(ctx, item, quantity, models.MovementSent, key, cause)
}

// Unship undoes what Ship did with the same key: the units are on the shelf
// again, and still promised to the order.
func Unship(ctx context.Context, item models.OrderItem, key, undoKey string, cause Cause) error {
	cause.OrderID = &item.OrderID

	return db.Transaction(ctx, func(ctx context.Context) error {
		allocations, err := model.Query[models.Allocation]().WhereEq("order_item_id", item.ID).
			OrderBy("location_id").LockForUpdate().Get(ctx)
		if err != nil {
			return err
		}

		var movements []Movement

		for _, a := range allocations {
			sent, err := model.Query[models.InventoryMovement]().WhereEq("key", fmt.Sprintf("%s:%d", key, a.ID)).First(ctx)
			if db.IsNotFound(err) {
				continue
			}
			if err != nil {
				return err
			}

			quantity := -sent.CommittedDelta
			if err := model.Update(ctx, &a, db.Values{"quantity": a.Quantity + quantity}); err != nil {
				return err
			}

			movements = append(movements, Movement{
				VariantID: a.VariantID, LocationID: a.LocationID, OnHand: quantity, Committed: quantity,
				Kind: models.MovementReturned, Key: fmt.Sprintf("%s:%d", undoKey, a.ID), Cause: cause,
			})
		}

		return Apply(ctx, movements...)
	})
}

// Release gives up units of an order item that won't be sent.
func Release(ctx context.Context, item models.OrderItem, quantity int64, key string, cause Cause) error {
	return draw(ctx, item, quantity, models.MovementReleased, key, cause)
}

func draw(ctx context.Context, item models.OrderItem, quantity int64, kind, key string, cause Cause) error {
	cause.OrderID = &item.OrderID

	return db.Transaction(ctx, func(ctx context.Context) error {
		allocations, err := model.Query[models.Allocation]().
			WhereEq("order_item_id", item.ID).WhereGt("quantity", 0).
			OrderBy("location_id").LockForUpdate().Get(ctx)
		if err != nil {
			return err
		}

		var movements []Movement

		for _, a := range allocations {
			take := min(quantity, a.Quantity)
			if take == 0 {
				break
			}

			if err := model.Update(ctx, &a, db.Values{"quantity": a.Quantity - take}); err != nil {
				return err
			}

			m := Movement{
				VariantID: a.VariantID, LocationID: a.LocationID, Committed: -take,
				Kind: kind, Key: fmt.Sprintf("%s:%d", key, a.ID), Cause: cause,
			}
			if kind == models.MovementSent {
				m.OnHand = -take
			}

			movements = append(movements, m)
			quantity -= take
		}

		return Apply(ctx, movements...)
	})
}

// Return puts units that a customer sent back on the shelf they came from, or
// on another one when that location is gone.
func Return(ctx context.Context, item models.OrderItem, quantity int64, key string, cause Cause) error {
	if quantity == 0 {
		return nil
	}

	allocation, err := model.Query[models.Allocation]().WhereEq("order_item_id", item.ID).OrderBy("location_id").First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	locations, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}

	locationID := allocation.LocationID
	if !slices.Contains(locations, locationID) && len(locations) > 0 {
		locationID = locations[0]
	}

	cause.OrderID = &item.OrderID

	return Apply(ctx, Movement{
		VariantID: allocation.VariantID, LocationID: locationID, OnHand: quantity, Kind: models.MovementReturned, Key: key, Cause: cause,
	})
}

// Available returns the units that can be sold online, by variant. Variants
// that aren't tracked are missing.
func Available(ctx context.Context, variantIDs []int64) (map[int64]int64, error) {
	type row struct {
		VariantID int64
		Available int64
	}

	rows, err := db.Select[row](ctx, `
		select v.id as variant_id, coalesce(sum(greatest(l.on_hand - l.committed, 0)) filter (where o.sells_online and o.deleted_at is null), 0)::bigint as available
		from variants v
		left join inventory_levels l on l.variant_id = v.id
		left join locations o on o.id = l.location_id
		where v.id = any(?) and v.track_inventory and v.deleted_at is null
		group by v.id`, variantIDs)

	available := make(map[int64]int64, len(rows))
	for _, r := range rows {
		available[r.VariantID] = r.Available
	}

	return available, err
}
