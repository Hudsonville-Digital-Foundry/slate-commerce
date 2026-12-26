package square

import (
	"context"
	"crypto/rand"
	"maps"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

func (c client) pullSales(ctx context.Context, locations map[string]int64) error {
	after, err := since(ctx, "sales_since")
	if err != nil {
		return err
	}

	connected, err := since(ctx, "connected_at")
	if err != nil {
		return err
	}

	started := date.Now(ctx)
	refunds := []sale{}

	variants, err := module.Links(ctx, id, variationLink)
	if err != nil {
		return err
	}

	for ids := range slices.Chunk(slices.Sorted(maps.Keys(locations)), 10) {
		err := c.sales(ctx, ids, after.Add(-overlap), func(s sale) error {
			if len(s.Returns) > 0 {
				refunds = append(refunds, s)
			}

			// An old sale also shows up when something about it changes...
			if len(s.Items) == 0 || s.at().Before(connected.Add(-overlap)) {
				return nil
			}

			return saveSale(ctx, s, variants)
		})
		if err != nil {
			return err
		}
	}

	// Square may list a refund before its sale...
	for _, s := range refunds {
		if err := saveRefunds(ctx, s); err != nil {
			return err
		}
	}

	return module.Remember(ctx, id, "sales_since", started.UTC().Format(time.RFC3339))
}

// saveSale lists a sale among the orders. It doesn't touch stock, because
// Square reports that separately. Square counts a tip as part of the total, and
// Slate doesn't.
func saveSale(ctx context.Context, s sale, variants map[string]int64) error {
	known, err := model.Query[models.Order]().WhereEq("source", id).WhereEq("external_id", s.ID).Exists(ctx)
	if err != nil || known {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		number, err := checkout.NextNumber(ctx)
		if err != nil {
			return err
		}

		at := s.at()
		total := s.Total.Amount - s.Tip.Amount

		order := models.Order{
			Number: number, Token: rand.Text(), Source: id, ExternalID: &s.ID, Currency: s.Total.Currency,
			Subtotal: total - s.Tax.Amount + s.Discount.Amount, DiscountTotal: s.Discount.Amount, TaxTotal: s.Tax.Amount,
			Total: total, TipTotal: s.Tip.Amount, Status: models.OrderCompleted, PaymentStatus: models.PaymentPaid, FulfillmentStatus: models.Fulfilled,
			PlacedAt: at, PaidAt: &at,
		}
		if err := model.Create(ctx, &order); err != nil {
			return err
		}

		items := make([]models.OrderItem, 0, len(s.Items))
		for _, line := range s.Items {
			quantity, ok := whole(line.Quantity)
			if !ok || quantity < 1 {
				quantity = 1
			}

			item := models.OrderItem{
				OrderID: order.ID, Title: line.Name, VariantTitle: line.Variation, Price: line.Price.Amount, Quantity: quantity,
				Discount: line.Discount.Amount, Tax: line.Tax.Amount, Total: line.Total.Amount, FulfilledQuantity: quantity,
				ExternalID: line.UID,
			}
			if variantID, ok := variants[line.VariationID]; ok {
				item.VariantID = &variantID
			}

			items = append(items, item)
		}

		if err := model.InsertMany(ctx, items); err != nil {
			return err
		}

		// Older sales may be from when the items cost something else...
		if at.Before(date.Now(ctx).AddDate(0, 0, -7)) {
			return nil
		}

		return catalog.KeepCosts(ctx, order.ID)
	})
}

// saveRefunds writes a refund on the order it is for. Stock that was put back
// is reported separately, like that of a sale.
func saveRefunds(ctx context.Context, s sale) error {
	for _, returned := range s.Returns {
		if returned.SaleID == "" {
			continue
		}

		err := db.Transaction(ctx, func(ctx context.Context) error {
			order, err := model.Query[models.Order]().WhereEq("source", id).WhereEq("external_id", returned.SaleID).LockForUpdate().First(ctx)
			if db.IsNotFound(err) {
				// It was sold before Square was connected...
				return nil
			}
			if err != nil {
				return err
			}

			return saveRefund(ctx, order, s, returned)
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func saveRefund(ctx context.Context, order models.Order, s sale, returned saleReturn) error {
	status := models.RefundSucceeded
	if s.refused() {
		status = models.RefundFailed
	}

	key := saleKeyPrefix + s.ID + ":" + returned.SaleID

	refund, err := model.Query[models.Refund]().WhereEq("key", key).First(ctx)
	switch {
	case db.IsNotFound(err):
		if err := createRefund(ctx, order, s, returned, key, status); err != nil {
			return err
		}
	case err != nil:
		return err
	case refund.Status == status:
		return nil
	default:
		if err := model.Update(ctx, &refund, db.Values{"status": status}); err != nil {
			return err
		}
	}

	return addUpRefunds(ctx, order)
}

func createRefund(ctx context.Context, order models.Order, s sale, returned saleReturn, key, status string) error {
	reasons := []string{}
	for _, r := range s.Refunds {
		if r.Reason != "" && !slices.Contains(reasons, r.Reason) {
			reasons = append(reasons, r.Reason)
		}
	}

	refund := models.Refund{
		OrderID: order.ID, Key: key, Amount: returned.Amounts.Total.Amount - returned.Amounts.Tip.Amount,
		Reason: strings.Join(reasons, ", "), Status: status, ProviderRef: s.ID, CreatedAt: s.at(),
	}
	if err := model.Create(ctx, &refund); err != nil {
		return err
	}

	items, err := model.Query[models.OrderItem]().WhereEq("order_id", order.ID).WhereNe("external_id", "").Get(ctx)
	if err != nil {
		return err
	}

	quantities := map[int64]int64{}
	for _, line := range returned.Items {
		quantity, ok := whole(line.Quantity)
		at := slices.IndexFunc(items, func(i models.OrderItem) bool { return i.ExternalID == line.SaleItemUID })
		if at >= 0 && ok && quantity > 0 {
			quantities[items[at].ID] += quantity
		}
	}

	for _, itemID := range slices.Sorted(maps.Keys(quantities)) {
		if err := model.Create(ctx, &models.RefundItem{RefundID: refund.ID, OrderItemID: itemID, Quantity: quantities[itemID]}); err != nil {
			return err
		}
	}

	return nil
}

// addUpRefunds makes an order match the refunds it has.
func addUpRefunds(ctx context.Context, order models.Order) error {
	refunded, err := model.Query[models.Refund]().WhereEq("order_id", order.ID).WhereEq("status", models.RefundSucceeded).Sum[int64](ctx, "amount")
	if err != nil {
		return err
	}

	refunded = min(max(refunded, 0), max(order.Total, 0))

	status := models.PaymentPaid
	switch {
	case refunded > 0 && refunded == order.Total:
		status = models.PaymentRefunded
	case refunded > 0:
		status = models.PaymentPartiallyRefunded
	}

	if err := model.Update(ctx, &order, db.Values{"refunded_total": refunded, "payment_status": status}); err != nil {
		return err
	}

	_, err = db.Exec(ctx, `
		update order_items set updated_at = now(), returned_quantity = least(fulfilled_quantity, (
			select coalesce(sum(i.quantity), 0) from refund_items i join refunds r on r.id = i.refund_id
			where i.order_item_id = order_items.id and r.status = 'succeeded'))
		where order_id = ?`, order.ID)

	return err
}
