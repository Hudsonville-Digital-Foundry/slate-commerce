package catalog

import (
	"bytes"
	"context"
	"encoding/json"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// Cost is what a store pays for one of a variant. The zero value says nothing
// about it, and saving that leaves the cost alone. Setting no amount means that
// it isn't known.
type Cost struct {
	Set    bool
	Amount *int64
}

func (c Cost) IsZero() bool { return !c.Set }

func (c Cost) MarshalJSON() ([]byte, error) { return json.Marshal(c.Amount) }

func (c *Cost) UnmarshalJSON(data []byte) error {
	c.Set, c.Amount = true, nil
	if bytes.Equal(data, []byte("null")) {
		return nil
	}

	return json.Unmarshal(data, &c.Amount)
}

// HideCosts leaves out what the variants cost. Saving the product then keeps
// the costs that it has.
func (p *Product) HideCosts() {
	for i := range p.Variants {
		p.Variants[i].Cost = Cost{}
	}
}

// currentCost is what one of variant v costs. A bundle costs as much as what is
// in it, unless it has a cost of its own.
const currentCost = `coalesce(v.cost, (
	select case when count(*) = count(w.cost) then sum(w.cost * b.quantity)::bigint end
	from bundle_items b join variants w on w.id = b.variant_id where b.bundle_id = v.id))`

// KeepCosts notes on the items of an order what they cost at the moment, so
// that a later price from the supplier doesn't change what was made on it.
func KeepCosts(ctx context.Context, orderID int64) error {
	_, err := db.Exec(ctx, `
		update order_items i set cost = `+currentCost+`
		from variants v where v.id = i.variant_id and i.order_id = ? and i.cost is null`, orderID)

	return err
}

// KeepSyncedCosts does the same for the recent orders that were copied from a
// connection. Older ones may have been sold when their items cost something
// else, so those stay unknown.
func KeepSyncedCosts(ctx context.Context, connectionID int64) error {
	_, err := db.Exec(ctx, `
		update order_items i set cost = `+currentCost+`
		from orders o, variants v
		where o.id = i.order_id and o.sync_connection_id = ? and o.placed_at > ?
			and v.id = i.variant_id and i.cost is null and `+currentCost+` is not null`, connectionID, date.Now(ctx).AddDate(0, 0, -7))

	return err
}
