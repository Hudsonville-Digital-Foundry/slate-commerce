package repairs

import (
	"cmp"
	"context"
	"crypto/rand"
	"maps"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type shelf struct {
	VariantID  int64
	LocationID int64
}

// moveStock makes the stock match what the repair needs now. Parts are held from
// when the customer agrees, even ones that have yet to be ordered, and leave the
// stock once the repair is done.
func moveStock(ctx context.Context, repairID int64, userID *int64) error {
	repair, err := model.Find[models.Repair](ctx, repairID)
	if err != nil {
		return err
	}

	type need struct {
		VariantID int64
		Quantity  int64
	}
	needs, err := db.Select[need](ctx, `
		select i.variant_id, sum(i.quantity)::bigint as quantity
		from repair_items i join variants v on v.id = i.variant_id
		where i.repair_id = ? and v.track_inventory
		group by i.variant_id`, repairID)
	if err != nil {
		return err
	}

	before, err := model.Query[models.RepairStock]().WhereEq("repair_id", repairID).Get(ctx)
	if err != nil {
		return err
	}

	stocks := map[shelf]models.RepairStock{}
	for _, stock := range before {
		stocks[shelf{stock.VariantID, stock.LocationID}] = stock
	}

	held, used := map[shelf]int64{}, map[shelf]int64{}
	for _, n := range needs {
		at := shelf{n.VariantID, repair.LocationID}
		if _, known := stocks[at]; !known {
			stocks[at] = models.RepairStock{RepairID: repairID, VariantID: at.VariantID, LocationID: at.LocationID}
		}

		switch repair.Status {
		case models.RepairWorking, models.RepairWaiting:
			held[at] = n.Quantity
		case models.RepairReady, models.RepairPickedUp:
			used[at] = n.Quantity
		}
	}

	var movements []inventory.Movement
	for _, at := range slices.SortedFunc(maps.Keys(stocks), func(a, b shelf) int {
		return cmp.Or(cmp.Compare(a.VariantID, b.VariantID), cmp.Compare(a.LocationID, b.LocationID))
	}) {
		stock := stocks[at]
		m := inventory.Movement{
			VariantID: at.VariantID, LocationID: at.LocationID, OnHand: stock.Used - used[at], Committed: held[at] - stock.Held,
			Reason: "Repair " + repair.Number, Key: "repair:" + rand.Text(), Cause: inventory.Cause{UserID: userID},
		}

		switch {
		case m.OnHand != 0:
			m.Kind = models.MovementAdjusted
		case m.Committed > 0:
			m.Kind = models.MovementReserved
		case m.Committed < 0:
			m.Kind = models.MovementReleased
		default:
			continue
		}
		movements = append(movements, m)

		_, err := db.Exec(ctx, `
			insert into repair_stocks (repair_id, variant_id, location_id, held, used, created_at, updated_at) values (?, ?, ?, ?, ?, now(), now())
			on conflict (repair_id, variant_id, location_id) do update set held = excluded.held, used = excluded.used, updated_at = now()`,
			repairID, at.VariantID, at.LocationID, held[at], used[at])
		if err != nil {
			return err
		}
	}

	return inventory.Apply(ctx, movements...)
}

// Supply is how a repair's part stands at the repair's location.
type Supply struct {
	VariantID int64  `json:"variant_id"`
	SKU       string `json:"sku"`
	Tracked   bool   `json:"tracked"`
	OnHand    int64  `json:"on_hand"`
	Held      int64  `json:"held"`
	// Missing is how many of the held ones aren't on the shelf. Older repairs
	// get the units that are there first.
	Missing int64 `json:"missing"`
	OnOrder int64 `json:"on_order"`
}

// missing is how many units a row s of repair_stocks lacks, with l as its
// inventory level. Later repairs don't count against it.
const missing = `least(s.held, greatest(0, l.committed - l.on_hand - (
	select coalesce(sum(later.held), 0)::bigint from repair_stocks later
	where later.variant_id = s.variant_id and later.location_id = s.location_id and later.repair_id > s.repair_id)))`

// Supplies says how the parts of a repair stand.
func Supplies(ctx context.Context, repairID int64) ([]Supply, error) {
	return db.Select[Supply](ctx, `
		select v.id as variant_id, v.sku, v.track_inventory as tracked, coalesce(l.on_hand, 0)::bigint as on_hand,
			coalesce(s.held, 0)::bigint as held, coalesce(`+missing+`, 0)::bigint as missing,
			(select coalesce(sum(greatest(0, i.quantity - i.received_quantity)), 0)::bigint
				from part_order_items i join part_orders o on o.id = i.part_order_id
				where i.variant_id = v.id and o.location_id = r.location_id and o.status = 'ordered') as on_order
		from repairs r
		join variants v on v.id in (select variant_id from repair_items where repair_id = r.id)
		left join inventory_levels l on l.variant_id = v.id and l.location_id = r.location_id
		left join repair_stocks s on s.repair_id = r.id and s.variant_id = v.id and s.location_id = r.location_id
		where r.id = ?
		order by v.id`, repairID)
}

// Supplied are the ids of repairs that wait for parts which are all there now.
func Supplied(ctx context.Context) ([]int64, error) {
	return db.Select[int64](ctx, `
		select r.id from repairs r
		where r.status = 'waiting_for_parts'
			and exists (select 1 from repair_stocks s where s.repair_id = r.id and s.held > 0)
			and not exists (
				select 1 from repair_stocks s
				join inventory_levels l on l.variant_id = s.variant_id and l.location_id = s.location_id
				where s.repair_id = r.id and s.held > 0 and `+missing+` > 0)
		order by r.id`)
}
