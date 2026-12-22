// Package orders does what happens to an order after it is placed.
package orders

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
)

// Problem is something about a request that staff have to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Quantities holds units by order item ID, written as text because request
// binding only reads maps with text keys.
type Quantities map[string]int64

func (q Quantities) of(item models.OrderItem) int64 { return q[strconv.FormatInt(item.ID, 10)] }

type Shipment struct {
	TrackingCompany string
	TrackingNumber  string
	TrackingURL     string
	// Quantities are the units to send. Empty means everything that is left.
	Quantities Quantities
}

// Fulfill records that items were sent.
func Fulfill(ctx context.Context, orderID int64, shipment Shipment) (models.Fulfillment, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.Fulfillment, error) {
		order, items, err := lock(ctx, orderID)
		if err != nil {
			return models.Fulfillment{}, err
		}

		if order.Origin != "" {
			return models.Fulfillment{}, &Problem{"order", "This order is from " + order.Origin + ". Send it there, and it changes here too."}
		}

		if !order.Collected() {
			return models.Fulfillment{}, &Problem{"order", "This order hasn't been paid."}
		}

		var sent []models.FulfilledItem
		for _, item := range items {
			quantity := shipment.Quantities.of(item)
			if len(shipment.Quantities) == 0 {
				quantity = item.Unfulfilled()
			}

			if quantity < 0 || quantity > item.Unfulfilled() {
				return models.Fulfillment{}, &Problem{"quantities", fmt.Sprintf("Only %d of %s are left to send.", item.Unfulfilled(), item.Title)}
			}

			if quantity > 0 {
				sent = append(sent, models.FulfilledItem{OrderItemID: item.ID, Title: item.Title, Quantity: quantity})
			}
		}

		if len(sent) == 0 {
			return models.Fulfillment{}, &Problem{"quantities", "There is nothing to send."}
		}

		fulfillment := models.Fulfillment{
			OrderID:         order.ID,
			TrackingCompany: shipment.TrackingCompany,
			TrackingNumber:  shipment.TrackingNumber,
			TrackingURL:     shipment.TrackingURL,
			Items:           db.NewJSON(sent),
		}
		if err := model.Create(ctx, &fulfillment); err != nil {
			return fulfillment, err
		}

		for i := range items {
			at := slices.IndexFunc(sent, func(s models.FulfilledItem) bool { return s.OrderItemID == items[i].ID })
			if at < 0 {
				continue
			}

			quantity := sent[at].Quantity
			if err := inventory.Ship(ctx, items[i], quantity, fmt.Sprintf("fulfill:%d", fulfillment.ID)); err != nil {
				return fulfillment, err
			}

			if err := model.Update(ctx, &items[i], db.Values{"fulfilled_quantity": items[i].FulfilledQuantity + quantity}); err != nil {
				return fulfillment, err
			}
		}

		if err := refreshFulfillment(ctx, &order, items); err != nil {
			return fulfillment, err
		}

		return fulfillment, outbox.Publish(ctx, outbox.OrderFulfilled, map[string]any{
			"order_id": order.ID, "number": order.Number, "fulfillment_id": fulfillment.ID,
		})
	})
}

func lock(ctx context.Context, orderID int64) (models.Order, []models.OrderItem, error) {
	order, err := model.Query[models.Order]().LockForUpdate().Find(ctx, orderID)
	if err != nil {
		return order, nil, err
	}

	// Stock is always locked in the order of its variants...
	items, err := model.Query[models.OrderItem]().WhereEq("order_id", orderID).OrderBy("variant_id").OrderBy("id").Get(ctx)

	return order, items, err
}

func refreshFulfillment(ctx context.Context, order *models.Order, items []models.OrderItem) error {
	var sent, left int64
	for _, item := range items {
		sent += item.FulfilledQuantity
		left += item.Unfulfilled()
	}

	status := models.PartiallyFulfilled

	switch {
	case left == 0:
		status = models.Fulfilled
	case sent == 0:
		status = models.Unfulfilled
	}

	return model.Update(ctx, order, db.Values{"fulfillment_status": status})
}

type RefundRequest struct {
	Amount int64
	Reason string
	// Restock holds the units to put back on sale.
	Restock Quantities
	// Key makes repeating a request safe. A random one is used when it is empty.
	Key string
}

// Refund returns money to the shopper. A refund whose outcome isn't known
// stays pending, and RetryRefunds finishes it.
func Refund(ctx context.Context, orderID int64, req RefundRequest) (models.Refund, error) {
	req.Key = cmp.Or(req.Key, rand.Text())

	refund, err := db.TransactionValue(ctx, func(ctx context.Context) (models.Refund, error) {
		order, items, err := lock(ctx, orderID)
		if err != nil {
			return models.Refund{}, err
		}

		if again, err := model.Query[models.Refund]().WhereEq("key", req.Key).First(ctx); !db.IsNotFound(err) {
			return again, err
		}

		if order.Channel != models.ChannelOnline || !order.Collected() {
			return models.Refund{}, &Problem{"order", "This order wasn't paid through Slate, so refund it where it was paid."}
		}

		pending, err := model.Query[models.Refund]().WhereEq("order_id", order.ID).WhereEq("status", models.RefundPending).Sum[int64](ctx, "amount")
		if err != nil {
			return models.Refund{}, err
		}

		if left := order.Total - order.RefundedTotal - pending; req.Amount <= 0 || req.Amount > left {
			return models.Refund{}, &Problem{"amount", "You can refund up to " + money.Format(left, order.Currency) + "."}
		}

		restock := map[string]int64{}
		for _, item := range items {
			quantity := req.Restock.of(item)
			if quantity < 0 || quantity > item.Unfulfilled()+item.FulfilledQuantity-item.ReturnedQuantity {
				return models.Refund{}, &Problem{"restock", "You can't put back more of " + item.Title + " than was ordered."}
			}

			if quantity > 0 {
				restock[strconv.FormatInt(item.ID, 10)] = quantity
			}
		}

		refund := models.Refund{
			OrderID: order.ID, Key: req.Key, Amount: req.Amount, Reason: strings.TrimSpace(req.Reason),
			Status: models.RefundPending, Restock: db.NewJSON(restock),
		}

		err = model.Create(ctx, &refund)

		return refund, err
	})
	if err != nil || refund.Status != models.RefundPending {
		return refund, err
	}

	return finishRefund(ctx, refund)
}

func finishRefund(ctx context.Context, refund models.Refund) (models.Refund, error) {
	order, err := model.Find[models.Order](ctx, refund.OrderID)
	if err != nil {
		return refund, err
	}

	provider, ok := module.From(ctx).Payment(order.PaymentProvider)
	if !ok {
		return refund, &Problem{"order", "The module that took this payment isn't installed anymore."}
	}

	ref, refundErr := provider.Refund(ctx, payment.Refund{
		Key: "refund-" + refund.Key, PaymentRef: order.PaymentRef, Amount: refund.Amount, Currency: order.Currency,
	})

	switch {
	case errors.Is(refundErr, payment.ErrRefused):
		err := model.Update(ctx, &refund, db.Values{"status": models.RefundFailed, "error": refundErr.Error()})

		return refund, errors.Join(err, &Problem{"amount", "The payment provider refused the refund."})
	case refundErr != nil:
		err = model.Update(ctx, &refund, db.Values{"error": refundErr.Error()})

		return refund, err
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		order, items, err := lock(ctx, order.ID)
		if err != nil {
			return err
		}

		if refund, err = model.Fresh(ctx, &refund); err != nil || refund.Status != models.RefundPending {
			return err
		}

		if err := model.Update(ctx, &refund, db.Values{"status": models.RefundSucceeded, "provider_ref": ref, "error": ""}); err != nil {
			return err
		}

		status := models.PaymentPartiallyRefunded
		if order.RefundedTotal+refund.Amount == order.Total {
			status = models.PaymentRefunded
		}

		err = model.Update(ctx, &order, db.Values{"refunded_total": order.RefundedTotal + refund.Amount, "payment_status": status})
		if err != nil {
			return err
		}

		if err := putBack(ctx, items, refund); err != nil {
			return err
		}

		if err := refreshFulfillment(ctx, &order, items); err != nil {
			return err
		}

		return outbox.Publish(ctx, outbox.OrderRefunded, map[string]any{
			"order_id": order.ID, "number": order.Number, "refund_id": refund.ID, "amount": refund.Amount, "currency": order.Currency,
		})
	})

	return refund, err
}

// putBack takes unsent units off the order first, then returns sent ones.
func putBack(ctx context.Context, items []models.OrderItem, refund models.Refund) error {
	key := fmt.Sprintf("refund:%d", refund.ID)

	for i := range items {
		item := &items[i]
		quantity := refund.Restock.V[strconv.FormatInt(item.ID, 10)]
		unsent := min(quantity, item.Unfulfilled())
		returned := min(quantity-unsent, item.FulfilledQuantity-item.ReturnedQuantity)

		if err := inventory.Release(ctx, *item, unsent, key); err != nil {
			return err
		}

		if err := inventory.Return(ctx, *item, returned, fmt.Sprintf("%s:returned:%d", key, item.ID)); err != nil {
			return err
		}

		err := model.Update(ctx, item, db.Values{
			"removed_quantity": item.RemovedQuantity + unsent, "returned_quantity": item.ReturnedQuantity + returned,
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// RetryRefunds finishes refunds whose outcome wasn't known.
func RetryRefunds(ctx context.Context) error {
	pending, err := model.Query[models.Refund]().WhereEq("status", models.RefundPending).
		WhereLe("updated_at", date.Now(ctx).Add(-5*time.Minute)).OrderBy("id").Limit(50).Get(ctx)

	failures := []error{err}
	for _, refund := range pending {
		_, err := finishRefund(ctx, refund)
		failures = append(failures, err)
	}

	return errors.Join(failures...)
}
