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

// SoldSQL is true for a one-of-a-kind row of variants that sold. One that never
// had stock is still waiting for it.
const SoldSQL = `(one_of_a_kind and track_inventory
	and exists (select 1 from inventory_movements m where m.variant_id = variants.id and m.on_hand_delta < 0)
	and not exists (select 1 from inventory_levels l where l.variant_id = variants.id and l.on_hand > 0))`

// BuyableSQL is true for a variant v that a shopper can buy now.
const BuyableSQL = `(v.deleted_at is null and (not v.track_inventory or v.made_to_order or exists (
	select 1 from sellable_levels l join locations o on o.id = l.location_id
	where l.variant_id = v.id and o.sells_online and o.deleted_at is null and l.available > 0)))`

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

// partsOf returns what each order item takes from the shelves, by the item's ID.
func partsOf(ctx context.Context, items []models.OrderItem) (map[int64][]Part, error) {
	ids := make([]int64, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}

	components, err := model.Query[models.OrderItemComponent]().WhereIn("order_item_id", ids).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	parts := map[int64][]Part{}
	for _, c := range components {
		parts[c.OrderItemID] = append(parts[c.OrderItemID], Part{c.VariantID, c.Quantity})
	}

	for _, item := range items {
		if parts[item.ID] == nil && item.VariantID != nil {
			parts[item.ID] = []Part{{*item.VariantID, 1}}
		}
	}

	return parts, nil
}

// partsHeld is what one unit of an order item took from the shelves.
func partsHeld(ctx context.Context, item models.OrderItem, allocations []models.Allocation) ([]Part, error) {
	if len(allocations) > 0 {
		item.VariantID = &allocations[0].VariantID
	}

	parts, err := partsOf(ctx, []models.OrderItem{item})

	return parts[item.ID], err
}

// Reserve commits stock to an order's items, at locations that sell online,
// or reports what there isn't enough of and commits nothing. What is made to
// order never runs out, so the item says how many still have to be made.
func Reserve(ctx context.Context, items []models.OrderItem) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		parts, err := partsOf(ctx, items)
		if err != nil {
			return err
		}

		var ids []int64
		for _, p := range parts {
			for _, part := range p {
				ids = append(ids, part.VariantID)
			}
		}

		shelves, err := look(ctx, ids, " for update")
		if err != nil {
			return err
		}

		items = slices.Clone(items)
		slices.SortStableFunc(items, func(a, b models.OrderItem) int { return First(parts[a.ID], parts[b.ID]) })

		var movements []Movement
		var short []string

		for _, item := range items {
			taken, made, missing := shelves.Take(parts[item.ID], item.Quantity)
			if missing > 0 {
				short = append(short, item.Title)
			}

			if made > 0 {
				if err := model.Update(ctx, &item, db.Values{"made_quantity": made}); err != nil {
					return err
				}
			}

			for _, t := range taken {
				allocation := models.Allocation{OrderItemID: item.ID, VariantID: t.VariantID, LocationID: t.LocationID, Quantity: t.Quantity}
				if err := model.Create(ctx, &allocation); err != nil {
					return err
				}

				movements = append(movements, Movement{
					VariantID: t.VariantID, LocationID: t.LocationID, Committed: t.Quantity,
					Kind: models.MovementReserved, Key: fmt.Sprintf("reserve:%d", allocation.ID), Cause: Cause{OrderID: &item.OrderID},
				})
			}
		}

		if len(short) > 0 {
			return &OutOfStock{short}
		}

		return Apply(ctx, movements...)
	})
}

// LockFor locks the stock of what is in the bundles among order items. Changing
// them one by one would lock the same stock in another order than others do.
func LockFor(ctx context.Context, items []models.OrderItem) error {
	ids := make([]int64, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}

	_, err := db.Select[int64](ctx, `
		select id from inventory_levels where variant_id in (
			select a.variant_id from allocations a where a.order_item_id = any(?)
		) and exists (select 1 from order_item_components where order_item_id = any(?))
		order by variant_id, location_id for update`, ids, ids)

	return err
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
			OrderBy("variant_id").OrderBy("location_id").LockForUpdate().Get(ctx)
		if err != nil {
			return err
		}

		parts, err := partsHeld(ctx, item, allocations)
		if err != nil {
			return err
		}

		left := map[int64]int64{}
		for _, p := range parts {
			left[p.VariantID] = quantity * p.Quantity
		}

		var movements []Movement

		for _, a := range allocations {
			take := min(left[a.VariantID], a.Quantity)
			if take <= 0 {
				continue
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
			left[a.VariantID] -= take
		}

		return Apply(ctx, movements...)
	})
}

// Return puts units that a customer sent back on the shelf they came from, or
// on another one when that location is gone. What was made for the order is on
// the first shelf from then on.
func Return(ctx context.Context, item models.OrderItem, quantity int64, key string, cause Cause) error {
	if quantity == 0 {
		return nil
	}

	allocations, err := model.Query[models.Allocation]().WhereEq("order_item_id", item.ID).OrderBy("variant_id").OrderBy("location_id").Get(ctx)
	if err != nil {
		return err
	}

	locations, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}

	parts, err := partsHeld(ctx, item, allocations)
	if err != nil {
		return err
	}

	// What the order took nothing of from the shelf was made for it, if it is
	// something that staff count...
	made := map[int64]bool{}
	if item.MadeQuantity > 0 {
		ids := make([]int64, len(parts))
		for i, p := range parts {
			ids[i] = p.VariantID
		}

		counted, err := models.Kept[models.Variant]().WhereIn("id", ids).WhereEq("track_inventory", true).Pluck[int64](ctx, "id")
		if err != nil {
			return err
		}
		for _, id := range counted {
			made[id] = len(locations) > 0
		}
	}

	cause.OrderID = &item.OrderID

	var movements []Movement
	for _, p := range parts {
		m := Movement{VariantID: p.VariantID, OnHand: quantity * p.Quantity, Kind: models.MovementReturned, Key: key, Cause: cause}

		at := slices.IndexFunc(allocations, func(a models.Allocation) bool { return a.VariantID == p.VariantID })
		if at >= 0 {
			m.LocationID = allocations[at].LocationID
		} else if !made[p.VariantID] {
			continue
		}
		if !slices.Contains(locations, m.LocationID) && len(locations) > 0 {
			m.LocationID = locations[0]
		}
		if item.VariantID == nil || p.VariantID != *item.VariantID {
			m.Key += fmt.Sprintf(":%d", p.VariantID)
		}

		movements = append(movements, m)
	}

	return Apply(ctx, movements...)
}

// Available returns the units that can be sold online, by variant. Variants
// that never run out are missing. A bundle has as many as its contents fill.
func Available(ctx context.Context, variantIDs []int64) (map[int64]int64, error) {
	type row struct {
		VariantID int64
		Available int64
	}

	rows, err := db.Select[row](ctx, `
		select v.id as variant_id, coalesce((
			select sum(l.available) from sellable_levels l join locations o on o.id = l.location_id
			where l.variant_id = v.id and o.sells_online and o.deleted_at is null
		), 0)::bigint as available
		from variants v
		where v.id = any(?) and v.track_inventory and not v.made_to_order and v.deleted_at is null`, variantIDs)

	available := make(map[int64]int64, len(rows))
	for _, r := range rows {
		available[r.VariantID] = r.Available
	}

	return available, err
}

// Ready returns how many are on the shelf of variants that are made to order
// after that, by variant. Bundles with something like that in them count too.
func Ready(ctx context.Context, variantIDs []int64) (map[int64]int64, error) {
	type row struct {
		VariantID int64
		Ready     int64
	}

	rows, err := db.Select[row](ctx, `
		select w.id as variant_id, sum(w.ready)::bigint as ready from (
			select p.id, min(greatest(coalesce(l.on_hand - l.committed, 0), 0) / p.quantity) as ready
			from (
				select id, id as variant_id, 1::bigint as quantity from variants where id = any(?) and id not in (select bundle_id from bundle_items)
				union all
				select bundle_id, variant_id, quantity from bundle_items where bundle_id = any(?)
			) p
			join variants v on v.id = p.variant_id and v.track_inventory
			left join locations o on o.sells_online and o.deleted_at is null
			left join inventory_levels l on l.variant_id = v.id and l.location_id = o.id
			group by p.id, o.id having bool_or(v.made_to_order)
		) w group by w.id`, variantIDs, variantIDs)

	ready := make(map[int64]int64, len(rows))
	for _, r := range rows {
		ready[r.VariantID] = r.Ready
	}

	return ready, err
}
