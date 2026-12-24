package consignment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
)

func share(amount, ppm int64) int64 { return money.MulDiv(amount, ppm, 1_000_000) }

// earned is what the owner of a line gets after everything that has happened to
// the order so far.
func earned(order models.Order, line models.OrderItem, ppm int64) (quantity, amount int64) {
	kept := line.Quantity - line.RemovedQuantity - line.ReturnedQuantity
	if !order.Collected() || order.Status == models.OrderCanceled || order.PaymentStatus == models.PaymentRefunded || kept <= 0 {
		return 0, 0
	}

	net := line.Price*line.Quantity - line.Discount
	if order.TaxesIncluded {
		net -= line.Tax
	}

	// Registers such as Lightspeed's sell a returned item for a negative price...
	if line.Price < 0 {
		return -kept, -share(money.MulDiv(-net, kept, line.Quantity), ppm)
	}

	return kept, share(money.MulDiv(net, kept, line.Quantity), ppm)
}

// Reconcile compares what the owners of the items in an order have earned with
// what was recorded, and records the difference. Repeating it does nothing.
func Reconcile(ctx context.Context, orderID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		order, err := model.Query[models.Order]().LockForUpdate().Find(ctx, orderID)
		if err != nil {
			return err
		}

		// An order that is copied from another system gets new lines when it
		// changes, so only the variants tell what was sold...
		lines, err := model.Query[models.OrderItem]().WhereEq("order_id", orderID).WhereNotNull("variant_id").Get(ctx)
		if err != nil {
			return err
		}

		variants := make([]int64, len(lines))
		for i, line := range lines {
			variants[i] = *line.VariantID
		}

		items, err := model.Query[models.ConsignmentItem]().
			WhereRaw("(variant_id = any(?) or id in (select consignment_item_id from consignment_entries where order_id = ?))", variants, orderID).
			OrderBy("id").LockForUpdate().Get(ctx)
		if err != nil {
			return err
		}

		for i := range items {
			if err := reconcile(ctx, order, lines, &items[i]); err != nil {
				return err
			}
		}

		_, err = db.Exec(ctx, `
			insert into consignment_orders (order_id, seen_at) values (?, ?)
			on conflict (order_id) do update set seen_at = excluded.seen_at`, orderID, date.Now(ctx))

		return err
	})
}

func reconcile(ctx context.Context, order models.Order, lines []models.OrderItem, item *models.ConsignmentItem) error {
	var quantity, amount int64
	for _, line := range lines {
		if *line.VariantID == item.VariantID {
			q, a := earned(order, line, item.SharePPM)
			quantity, amount = quantity+q, amount+a
		}
	}

	known, err := model.Query[models.ConsignmentEntry]().WhereEq("order_id", order.ID).WhereEq("consignment_item_id", item.ID).
		OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	for _, entry := range known {
		quantity, amount = quantity-entry.Quantity, amount-entry.Amount
	}

	if quantity == 0 && amount == 0 {
		return nil
	}

	agreement, err := model.Find[models.Consignment](ctx, item.ConsignmentID)
	if err != nil {
		return err
	}

	entry := models.ConsignmentEntry{
		StoreID: order.StoreID, CustomerID: agreement.CustomerID, ConsignmentItemID: &item.ID, OrderID: &order.ID, Kind: models.ConsignmentSale,
		Quantity: quantity, Amount: amount, Note: item.Title, Key: fmt.Sprintf("order:%d:%d:%d", order.ID, item.ID, len(known)),
	}
	if quantity < 0 || amount < 0 {
		entry.Kind = models.ConsignmentReturn
	}

	// A return takes the money away on the day it would have counted, so that it
	// never touches what other sales earned...
	if len(known) > 0 {
		entry.HappenedAt, entry.PayableAt = date.Now(ctx), known[0].PayableAt
	} else {
		entry.HappenedAt = order.PlacedAt
		if order.PaidAt != nil {
			entry.HappenedAt = *order.PaidAt
		}
		entry.PayableAt = entry.HappenedAt.AddDate(0, 0, int(agreement.WaitingDays))

		if entry.Kind == models.ConsignmentReturn {
			sale, err := model.Query[models.ConsignmentEntry]().WhereEq("consignment_item_id", item.ID).
				WhereEq("kind", models.ConsignmentSale).WhereRaw("happened_at <= ?", entry.HappenedAt).OrderByDesc("happened_at").First(ctx)
			if err != nil && !db.IsNotFound(err) {
				return err
			}
			if err == nil {
				entry.PayableAt = sale.PayableAt
			}
		}
	}

	if err := model.Create(ctx, &entry); err != nil {
		return err
	}

	return model.Update(ctx, item, db.Values{"sold_quantity": item.SoldQuantity + quantity})
}

// Changes in the moment before an order was looked at might have been missed.
const overlap = 5 * time.Second

// CatchUp reconciles orders that changed without telling anyone, such as those
// copied from another system, or while the module was off.
func CatchUp(ctx context.Context) error {
	changed, err := db.Select[int64](ctx, `
		select distinct o.id from consignment_items c
		join order_items i on i.variant_id = c.variant_id
		join orders o on o.id = i.order_id
		left join consignment_orders s on s.order_id = o.id
		where s.order_id is null or o.updated_at >= s.seen_at - make_interval(secs => ?)
		order by o.id limit 500`, overlap.Seconds())
	if err != nil {
		return err
	}

	var failures []error
	for _, id := range changed {
		if err := Reconcile(ctx, id); err != nil {
			failures = append(failures, fmt.Errorf("order %d: %w", id, err))
		}
	}

	return errors.Join(failures...)
}
