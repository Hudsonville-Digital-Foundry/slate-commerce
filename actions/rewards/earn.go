package rewards

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// due finds orders whose points may not be right: paid ones that Slate hasn't
// looked at, and those that changed since. Orders arrive and change in many
// places, so this looks for them instead of being told.
const due = `
	from orders o join reward_programs p on p.store_id = o.store_id left join reward_orders r on r.order_id = o.id
	where o.placed_at >= p.starts_at and case when r.id is null
		then o.customer_id is not null and o.source <> 'import' and o.payment_status in ('paid', 'partially_refunded')
		else r.seen_at <> o.updated_at end`

// Work gives customers the points for their orders and for everything else, and
// takes them back for what was refunded.
func Work(ctx context.Context) error {
	if on, err := module.Enabled(ctx, rewards.ID); err != nil || !on {
		return err
	}

	programs, err := model.Query[models.RewardProgram]().OrderBy("store_id").Get(ctx)
	if err != nil {
		return err
	}

	// An order that fails mustn't keep others from their birthday, or stop
	// another store...
	var failures []error
	for _, program := range programs {
		ctx, err := store.On(ctx, program.StoreID)
		if err != nil {
			return err
		}

		failures = append(failures, settleOrders(ctx, &program), giveExtras(ctx, &program))
	}

	return errors.Join(failures...)
}

func settleOrders(ctx context.Context, program *models.RewardProgram) error {
	started := date.Now(ctx)

	for {
		ids, err := db.Select[int64](ctx, "select o.id"+due+" and o.store_id = ? order by o.updated_at, o.id limit 500", program.StoreID)
		if err != nil || len(ids) == 0 {
			return err
		}

		var failures []error
		for _, id := range ids {
			if err := settle(ctx, program, id); err != nil {
				failures = append(failures, fmt.Errorf("points for order %d: %w", id, err))
			}
		}

		// The next tick goes on, or tries the ones that failed again...
		if len(failures) > 0 || date.Now(ctx).Sub(started) > 30*time.Second {
			return errors.Join(failures...)
		}
	}
}

// Backlog counts the orders that wait for their points, for the system monitor.
func Backlog(ctx context.Context) (monitor.Counts, error) {
	if on, err := module.Enabled(ctx, rewards.ID); err != nil || !on {
		return monitor.Counts{}, err
	}

	return db.SelectOne[monitor.Counts](ctx, "select count(*) as waiting, 0 as running, 0 as failed, min(o.updated_at) as oldest"+due)
}

// settle makes the points for an order what they should be now.
func settle(ctx context.Context, program *models.RewardProgram, orderID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		order, err := model.Query[models.Order]().LockForUpdate().Find(ctx, orderID)
		if err != nil {
			return err
		}

		seen, err := model.Query[models.RewardOrder]().WhereEq("order_id", order.ID).First(ctx)
		if db.IsNotFound(err) {
			seen = models.RewardOrder{OrderID: order.ID, SeenAt: order.UpdatedAt}
			if !skips(program, order) && order.Currency == store.From(ctx).Currency {
				if seen.RateMilli, err = rateFor(ctx, program, order); err != nil {
					return err
				}
			}
			err = model.Create(ctx, &seen)
		} else if err == nil {
			err = model.Update(ctx, &seen, db.Values{"seen_at": order.UpdatedAt})
		}
		if err != nil {
			return err
		}

		points, err := worth(ctx, order, seen.RateMilli)
		if err != nil {
			return err
		}

		return record(ctx, order, points)
	})
}

// record adds the difference with what the order gave before. The order may
// have moved to another customer since.
func record(ctx context.Context, order models.Order, points int64) error {
	type given struct {
		CustomerID int64
		Points     int64
	}

	before, err := db.Select[given](ctx, `
		select customer_id, sum(points)::bigint as points from points_entries where order_id = ? group by customer_id order by customer_id`, order.ID)
	if err != nil {
		return err
	}

	entries, err := model.Query[models.PointsEntry]().WhereEq("order_id", order.ID).Count(ctx)
	if err != nil {
		return err
	}

	change := func(customerID, points int64, happened time.Time) error {
		if points == 0 {
			return nil
		}

		entries++
		_, err := add(ctx, &models.PointsEntry{
			CustomerID: customerID, Points: points, Kind: models.PointsOrder, Note: "Order " + order.Number,
			Key: fmt.Sprintf("order:%d:%d", order.ID, entries), OrderID: &order.ID, HappenedAt: happened,
		})

		return err
	}

	had := int64(0)
	for _, b := range before {
		if order.CustomerID != nil && b.CustomerID == *order.CustomerID {
			had = b.Points
		} else if err := change(b.CustomerID, -b.Points, time.Time{}); err != nil {
			return err
		}
	}

	if order.CustomerID == nil {
		return nil
	}

	happened := order.PlacedAt
	if len(before) > 0 {
		happened = time.Time{}
	}

	return change(*order.CustomerID, points-had, happened)
}

// worth is how many points an order earns: for the goods, without tax and
// delivery, as far as they were paid with money that wasn't given back. A
// return in person is an order below zero, and takes points.
func worth(ctx context.Context, order models.Order, rateMilli int64) (int64, error) {
	if !order.Collected() || order.Status == models.OrderCanceled || order.Total == 0 {
		return 0, nil
	}

	type credited struct {
		Paid     int64
		Refunded int64
	}

	// What went back to store credit was never counted...
	c, err := db.SelectOne[credited](ctx, `
		select coalesce(sum(p.amount), 0)::bigint as paid, coalesce(sum((
			select sum(r.amount) from refunds r where r.payment_id = p.id and r.status = 'succeeded'
		)), 0)::bigint as refunded
		from payments p where p.order_id = ? and p.provider = ? and p.status = 'paid'`, order.ID, models.PaidWithCredit)
	if err != nil {
		return 0, err
	}

	kept := order.Total - c.Paid - (order.RefundedTotal - c.Refunded)
	goods := order.Total - order.TaxTotal - order.ShippingTotal

	// The price of the delivery has tax in it too, which is taken off twice then...
	if order.TaxesIncluded {
		onDelivery, err := db.SelectOne[int64](ctx,
			"select coalesce(sum(amount), 0)::bigint from tax_lines where order_id = ? and order_item_id is null", order.ID)
		if err != nil {
			return 0, err
		}

		goods += onDelivery
	}

	counted := int64(math.Round(float64(goods) * (float64(kept) / float64(order.Total))))

	return counted * rateMilli / int64(1000*math.Pow10(money.Decimals(order.Currency))), nil
}
