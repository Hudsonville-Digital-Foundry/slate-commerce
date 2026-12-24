// Package orders does what happens to an order after it is placed.
package orders

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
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
	// Service is what the carrier calls the kind of delivery, such as Express.
	Service        string
	TrackingNumber string
	TrackingURL    string
	// Quantities are the units to send. Empty means everything that is left.
	Quantities Quantities
}

// Event is what the events about an order say.
func Event(order models.Order) map[string]any {
	return map[string]any{
		"order_id": order.ID, "number": order.Number, "source": order.Source, "status": order.Status,
		"total": order.Total, "currency": order.Currency,
	}
}

// Fulfill records that items were sent, by a member of staff if one did it.
func Fulfill(ctx context.Context, orderID int64, shipment Shipment, userID *int64) (models.Fulfillment, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.Fulfillment, error) {
		order, items, err := lock(ctx, orderID)
		if err != nil {
			return models.Fulfillment{}, err
		}

		sent, err := sendable(order, items, shipment.Quantities)
		if err != nil {
			return models.Fulfillment{}, err
		}

		locationID, err := onlyLocation(ctx, slices.Collect(maps.Keys(sent)))
		if err != nil {
			return models.Fulfillment{}, err
		}

		fulfillment := models.Fulfillment{
			OrderID:         order.ID,
			Status:          models.FulfillmentSent,
			LocationID:      locationID,
			UserID:          userID,
			Service:         shipment.Service,
			TrackingCompany: shipment.TrackingCompany,
			TrackingNumber:  shipment.TrackingNumber,
			TrackingURL:     shipment.TrackingURL,
		}
		if err := model.Create(ctx, &fulfillment); err != nil {
			return fulfillment, err
		}

		for i := range items {
			quantity := sent[items[i].ID]
			if quantity == 0 {
				continue
			}

			item := models.FulfillmentItem{FulfillmentID: fulfillment.ID, OrderItemID: items[i].ID, Quantity: quantity}
			if err := model.Create(ctx, &item); err != nil {
				return fulfillment, err
			}
			fulfillment.Items = append(fulfillment.Items, item)

			cause := inventory.Cause{FulfillmentID: &fulfillment.ID, UserID: userID}
			if err := inventory.Ship(ctx, items[i], quantity, fmt.Sprintf("fulfill:%d", fulfillment.ID), cause); err != nil {
				return fulfillment, err
			}

			if err := model.Update(ctx, &items[i], db.Values{"fulfilled_quantity": items[i].FulfilledQuantity + quantity}); err != nil {
				return fulfillment, err
			}
		}

		if err := refresh(ctx, &order, items, userID); err != nil {
			return fulfillment, err
		}

		return fulfillment, outbox.Publish(ctx, outbox.OrderFulfilled, map[string]any{
			"order_id": order.ID, "number": order.Number, "fulfillment_id": fulfillment.ID,
		})
	})
}

// sendable is what to send of each item, by its ID. No quantities means
// everything that is left.
func sendable(order models.Order, items []models.OrderItem, quantities Quantities) (map[int64]int64, error) {
	switch {
	case order.Origin != "":
		return nil, &Problem{"order", "This order is from " + order.Origin + ". Send it there, and it changes here too."}
	case order.Status == models.OrderCanceled:
		return nil, &Problem{"order", "This order is canceled."}
	case !order.Sendable():
		return nil, &Problem{"order", "This order hasn't been paid."}
	}

	sent := map[int64]int64{}
	for _, item := range items {
		quantity := quantities.of(item)
		if len(quantities) == 0 {
			quantity = item.Unfulfilled()
		}

		if quantity < 0 || quantity > item.Unfulfilled() {
			return nil, &Problem{"quantities", fmt.Sprintf("Only %d of %s are left to send.", item.Unfulfilled(), item.Title)}
		}

		if quantity > 0 {
			sent[item.ID] = quantity
		}
	}

	if len(sent) == 0 {
		return nil, &Problem{"quantities", "There is nothing to send."}
	}

	return sent, nil
}

// onlyLocation is where all of these items leave from, or nil when there is no
// such place.
func onlyLocation(ctx context.Context, itemIDs []int64) (*int64, error) {
	ids, err := db.Select[int64](ctx, "select distinct location_id from allocations where order_item_id = any(?) and quantity > 0 limit 2", itemIDs)
	if err != nil || len(ids) != 1 {
		return nil, err
	}

	return &ids[0], nil
}

// unship takes a parcel back that never left. The order has to be locked.
func unship(ctx context.Context, order *models.Order, items []models.OrderItem, fulfillment models.Fulfillment, userID *int64) error {
	inParcel := map[int64]int64{}
	for _, i := range fulfillment.Items {
		inParcel[i.OrderItemID] = i.Quantity
	}

	for i := range items {
		item := &items[i]
		quantity := inParcel[item.ID]
		if quantity == 0 {
			continue
		}

		if item.FulfilledQuantity-quantity < item.ReturnedQuantity {
			return &Problem{"order", "Some of what was in this parcel came back already."}
		}

		cause := inventory.Cause{FulfillmentID: &fulfillment.ID, UserID: userID}
		err := inventory.Unship(ctx, *item, fmt.Sprintf("fulfill:%d", fulfillment.ID), fmt.Sprintf("unfulfill:%d", fulfillment.ID), cause)
		if err != nil {
			return err
		}

		if err := model.Update(ctx, item, db.Values{"fulfilled_quantity": item.FulfilledQuantity - quantity}); err != nil {
			return err
		}
	}

	if err := model.Update(ctx, &fulfillment, db.Values{"status": models.FulfillmentCanceled}); err != nil {
		return err
	}

	if order.Status == models.OrderCompleted {
		if err := model.Update(ctx, order, db.Values{"status": models.OrderOpen}); err != nil {
			return err
		}
	}

	return refresh(ctx, order, items, userID)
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

// Refresh works out how far an order is after it was paid. The order has to be
// locked.
func Refresh(ctx context.Context, order *models.Order) error {
	items, err := model.Query[models.OrderItem]().WhereEq("order_id", order.ID).Get(ctx)
	if err != nil {
		return err
	}

	return refresh(ctx, order, items, nil)
}

// refresh works out how far an order is from its items and its payments.
func refresh(ctx context.Context, order *models.Order, items []models.OrderItem, userID *int64) error {
	var sent, left int64
	for _, item := range items {
		sent += item.FulfilledQuantity
		left += item.Unfulfilled()
	}

	values := db.Values{"fulfillment_status": models.PartiallyFulfilled}

	switch {
	case sent == 0:
		values["fulfillment_status"] = models.Unfulfilled
	case left == 0:
		values["fulfillment_status"] = models.Fulfilled
	}

	over := order.Status == models.OrderOpen && order.Collected() && left == 0
	undone := over && sent == 0 && order.PaymentStatus == models.PaymentRefunded

	if over && !undone {
		values["status"] = models.OrderCompleted
	}

	if err := model.Update(ctx, order, values); err != nil || !undone {
		return err
	}

	return End(ctx, order, order.PaymentStatus, userID)
}

// End cancels an order. What hasn't been sent goes back on sale, and the
// discounts can be used again. The order has to be locked.
func End(ctx context.Context, order *models.Order, paymentStatus string, userID *int64) error {
	items, err := model.Query[models.OrderItem]().WhereEq("order_id", order.ID).OrderBy("variant_id").OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	for _, item := range items {
		if err := inventory.Release(ctx, item, item.Unfulfilled(), "cancel", inventory.Cause{UserID: userID}); err != nil {
			return err
		}
	}

	discounts, err := model.Query[models.OrderDiscount]().WhereEq("order_id", order.ID).Get(ctx)
	if err != nil {
		return err
	}

	for _, d := range discounts {
		_, err := model.Query[models.Discount]().WhereEq("id", d.DiscountID).WhereGt("used_count", 0).Decrement(ctx, "used_count", 1)
		if err != nil {
			return err
		}

		_, err = model.Query[models.DiscountCode]().WhereEq("discount_id", d.DiscountID).WhereEq("code", d.Code).WhereGt("used_count", 0).
			Decrement(ctx, "used_count", 1)
		if err != nil {
			return err
		}
	}

	owed := order.Owed()

	err = model.Update(ctx, order, db.Values{
		"status": models.OrderCanceled, "payment_status": paymentStatus, "canceled_at": date.Now(ctx), "expires_at": nil,
	})
	if err != nil {
		return err
	}

	if owed {
		if err := outbox.Publish(ctx, outbox.OrderWaived, Event(*order)); err != nil {
			return err
		}
	}

	return outbox.Publish(ctx, outbox.OrderCanceled, Event(*order))
}

// Cancel stops an order that was paid but not sent, and returns the money that
// was paid through Slate. When the provider doesn't answer, the order is
// canceled as soon as the refund succeeds.
func Cancel(ctx context.Context, orderID int64, userID *int64) (models.Order, error) {
	req := RefundRequest{Reason: "Order canceled", Restock: Quantities{}, UserID: userID}

	order, err := db.TransactionValue(ctx, func(ctx context.Context) (models.Order, error) {
		order, items, err := lock(ctx, orderID)
		if err != nil {
			return order, err
		}

		switch {
		case order.Origin != "":
			return order, &Problem{"order", "This order is from " + order.Origin + ". Cancel it there, and it changes here too."}
		case order.Status != models.OrderOpen:
			return order, &Problem{"order", "This order can't be canceled anymore."}
		}

		waiting, err := model.Query[models.Refund]().WhereEq("order_id", order.ID).WhereEq("status", models.RefundPending).Exists(ctx)
		if err != nil {
			return order, err
		}

		if waiting {
			return order, &Problem{"order", "A refund of this order is still being sent. Try again when it's done."}
		}

		for _, item := range items {
			if item.FulfilledQuantity > 0 {
				return order, &Problem{"order", "Part of this order was sent already. Refund what doesn't have to be sent instead."}
			}

			req.Restock[strconv.FormatInt(item.ID, 10)] = item.Unfulfilled()
		}

		if req.Amount, err = refundable(ctx, order); err != nil || req.Amount > 0 {
			return order, err
		}

		outcome := order.PaymentStatus
		if order.Owed() {
			outcome = models.PaymentVoided
		}

		return order, End(ctx, &order, outcome, userID)
	})
	if err != nil || order.Status == models.OrderCanceled {
		return order, err
	}

	if _, err := Refund(ctx, orderID, req); err != nil {
		return order, err
	}

	return model.Find[models.Order](ctx, orderID)
}

type RefundRequest struct {
	Amount int64
	Reason string
	// Restock holds the units to put back on sale.
	Restock Quantities
	// Key makes repeating a request safe. A random one is used when it is empty.
	Key string
	// UserID is the member of staff who asked for it, or nil.
	UserID *int64
}

// refundable is what can still go back to the customer through Slate.
func refundable(ctx context.Context, order models.Order) (int64, error) {
	if order.Source != models.SourceOnline || !order.Collected() {
		return 0, nil
	}

	pending, err := model.Query[models.Refund]().WhereEq("order_id", order.ID).WhereEq("status", models.RefundPending).Sum[int64](ctx, "amount")

	return order.Total - order.RefundedTotal - pending, err
}

// refundablePayment finds a payment that has enough left for a refund, or nil.
func refundablePayment(ctx context.Context, orderID, amount int64) (*models.Payment, error) {
	found, err := db.Select[models.Payment](ctx, `
		select p.* from payments p where p.order_id = ? and p.status = 'paid' and ? <= p.amount - (
			select coalesce(sum(r.amount), 0) from refunds r where r.payment_id = p.id and r.status <> 'failed'
		) order by p.id limit 1`, orderID, amount)
	if err != nil || len(found) == 0 {
		return nil, err
	}

	return &found[0], nil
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

		if order.Source != models.SourceOnline || !order.Collected() {
			return models.Refund{}, &Problem{"order", "This order wasn't paid through Slate, so refund it where it was paid."}
		}

		left, err := refundable(ctx, order)
		if err != nil {
			return models.Refund{}, err
		}

		if req.Amount <= 0 || req.Amount > left {
			return models.Refund{}, &Problem{"amount", "You can refund up to " + money.Format(left, order.Currency) + "."}
		}

		from, err := refundablePayment(ctx, order.ID, req.Amount)
		if err != nil {
			return models.Refund{}, err
		}

		if from == nil {
			return models.Refund{}, &Problem{"amount", "No payment of this order has that much left. Refund less at a time."}
		}

		refund := models.Refund{
			OrderID: order.ID, PaymentID: &from.ID, UserID: req.UserID, Key: req.Key, Amount: req.Amount,
			Reason: strings.TrimSpace(req.Reason), Status: models.RefundPending,
		}
		if err := model.Create(ctx, &refund); err != nil {
			return refund, err
		}

		for _, item := range items {
			quantity := req.Restock.of(item)
			if quantity < 0 || quantity > item.Unfulfilled()+item.FulfilledQuantity-item.ReturnedQuantity {
				return refund, &Problem{"restock", "You can't put back more of " + item.Title + " than was ordered."}
			}

			if quantity > 0 {
				if err := model.Create(ctx, &models.RefundItem{RefundID: refund.ID, OrderItemID: item.ID, Quantity: quantity}); err != nil {
					return refund, err
				}
			}
		}

		return refund, nil
	})
	if err != nil || refund.Status != models.RefundPending {
		return refund, err
	}

	return finishRefund(ctx, refund)
}

func finishRefund(ctx context.Context, refund models.Refund) (models.Refund, error) {
	from, err := model.Query[models.Payment]().Find(ctx, *refund.PaymentID)
	if err != nil {
		return refund, err
	}

	var (
		ref       string
		refundErr error
	)

	// Staff return money themselves that didn't come through a provider...
	if !from.Manual() {
		provider, ok := module.From(ctx).Payment(from.Provider)
		if !ok {
			return refund, &Problem{"order", "The module that took this payment isn't installed anymore."}
		}

		ref, refundErr = provider.Refund(ctx, payment.Refund{
			Key: "refund-" + refund.Key, PaymentRef: from.Ref, Amount: refund.Amount, Currency: from.Currency,
		})
	}

	switch {
	case errors.Is(refundErr, payment.ErrRefused):
		err := model.Update(ctx, &refund, db.Values{"status": models.RefundFailed, "error": refundErr.Error()})

		return refund, errors.Join(err, &Problem{"amount", "The payment provider refused the refund."})
	case refundErr != nil:
		err = model.Update(ctx, &refund, db.Values{"error": refundErr.Error()})

		return refund, err
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		order, items, err := lock(ctx, refund.OrderID)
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

		if err := refresh(ctx, &order, items, refund.UserID); err != nil {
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
	restock, err := model.Query[models.RefundItem]().WhereEq("refund_id", refund.ID).Get(ctx)
	if err != nil {
		return err
	}

	quantities := map[int64]int64{}
	for _, r := range restock {
		quantities[r.OrderItemID] = r.Quantity
	}

	key, cause := fmt.Sprintf("refund:%d", refund.ID), inventory.Cause{RefundID: &refund.ID, UserID: refund.UserID}

	for i := range items {
		item := &items[i]
		quantity := quantities[item.ID]
		unsent := min(quantity, item.Unfulfilled())
		returned := min(quantity-unsent, item.FulfilledQuantity-item.ReturnedQuantity)

		if err := inventory.Release(ctx, *item, unsent, key, cause); err != nil {
			return err
		}

		if err := inventory.Return(ctx, *item, returned, fmt.Sprintf("%s:returned:%d", key, item.ID), cause); err != nil {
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
