package checkout

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// PayLater is what a business chooses at checkout instead of a payment
// provider, when its account may pay after the order.
const PayLater = "terms"

const maxEntryLines = 2000

// Entry is an order that staff enter for a customer. The customer's business
// account, if they have one, decides the prices, the tax and when to pay. It
// is an order of the store that ctx is about.
type Entry struct {
	CustomerID int64
	Lines      []EntryLine
	Address    models.Address
	// ShippingTotal is what the store charges for the delivery.
	ShippingTotal int64
	PONumber      string
	Note          string
	// UserID is the member of staff who enters it.
	UserID int64
}

type EntryLine struct {
	VariantID int64
	Quantity  int64
	// UnitPrice is a price that was agreed on, or nil for the customer's own.
	UnitPrice *int64
}

// Enter places an order that the customer still has to pay. It holds the stock
// like any other order. Cases and minimums are for people who order by
// themselves, so they don't count here. A Problem with a line is about a field
// such as "lines.3.quantity".
func Enter(ctx context.Context, entry Entry) (order models.Order, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		quote, customer, err := priceEntry(ctx, entry)
		if err != nil {
			return err
		}

		switch {
		case customer.Email == nil:
			return &Problem{"customer_id", "This customer has no email address, so we can't tell them how to pay."}
		case len(quote.Problems) > 0:
			return &quote.Problems[0]
		case quote.TaxPending:
			return &Problem{"address.postal_code", "Enter a complete address, so that we can work out the tax."}
		}

		order, err = newOrder(ctx, quote, customer, Details{Destination: Destination{Address: entry.Address}, Email: *customer.Email, PONumber: entry.PONumber})
		if err != nil {
			return err
		}
		order.PlacedByID, order.Note = &entry.UserID, strings.TrimSpace(entry.Note)
		owe(&order, quote.PaymentDays())

		if order.ShippingTotal > 0 {
			order.ShippingMethod = "Delivery"
		}

		if _, err := save(ctx, &order, quote); err != nil {
			return err
		}

		known, err := model.Query[models.CustomerAddress]().WhereEq("customer_id", customer.ID).Exists(ctx)
		if err != nil {
			return err
		}

		// It is filled in the next time that someone orders for them...
		if !known {
			if err := SaveAddress(ctx, customer.ID, entry.Address); err != nil {
				return err
			}
		}

		return announceOwed(ctx, &order)
	})

	if short, ok := errors.AsType[*inventory.OutOfStock](err); ok {
		return order, &Problem{"lines", "There isn't enough left of " + strings.Join(short.Titles, ", ") + "."}
	}

	return order, err
}

// PriceEntry works out what an order would come to, before staff place it.
func PriceEntry(ctx context.Context, entry Entry) (Quote, error) {
	quote, _, err := priceEntry(ctx, entry)

	return quote, err
}

func priceEntry(ctx context.Context, entry Entry) (Quote, models.Customer, error) {
	customer, err := model.Find[models.Customer](ctx, entry.CustomerID)
	if err != nil {
		return Quote{}, customer, err
	}

	switch {
	case len(entry.Lines) == 0:
		return Quote{}, customer, &Problem{"lines", "Add something to the order."}
	case len(entry.Lines) > maxEntryLines:
		return Quote{}, customer, &Problem{"lines", fmt.Sprintf("An order can have up to %d lines.", maxEntryLines)}
	case entry.ShippingTotal < 0:
		return Quote{}, customer, &Problem{"shipping_total", "Enter what the delivery costs, or 0."}
	}

	ids := make([]int64, len(entry.Lines))
	for i, line := range entry.Lines {
		ids[i] = line.VariantID
	}

	found, err := models.Kept[models.Variant]().WhereIn("id", ids).With("product.media.stored_image", "product.media.video.poster").Get(ctx)
	if err != nil {
		return Quote{}, customer, err
	}

	variants := map[int64]*models.Variant{}
	for i := range found {
		variants[found[i].ID] = &found[i]
	}

	b := basket{customerID: &customer.ID, storeID: store.From(ctx).ID, byStaff: true, shipping: entry.ShippingTotal, agreed: map[int64]int64{}}
	for i, line := range entry.Lines {
		variant := variants[line.VariantID]

		switch {
		case variant == nil:
			return Quote{}, customer, &Problem{fmt.Sprintf("lines.%d.variant_id", i), "This product was deleted. Remove it to continue."}
		case line.Quantity < 1 || line.Quantity > MaxQuantity:
			return Quote{}, customer, &Problem{fmt.Sprintf("lines.%d.quantity", i), fmt.Sprintf("Enter a quantity from 1 to %d.", MaxQuantity)}
		case line.UnitPrice != nil && *line.UnitPrice < 0:
			return Quote{}, customer, &Problem{fmt.Sprintf("lines.%d.unit_price", i), "A price can't be less than 0."}
		}

		id := int64(i + 1)
		if line.UnitPrice != nil {
			b.agreed[id] = *line.UnitPrice
		}
		b.items = append(b.items, models.CartItem{ID: id, VariantID: variant.ID, Quantity: line.Quantity, Variant: variant})
	}

	quote, err := b.price(ctx, Destination{Address: entry.Address})

	return quote, customer, err
}

// Business reports whether the buyer orders for a business account.
func (q Quote) Business() bool { return q.terms.Company != nil }

// PaymentDays is how long this buyer has to pay after they order, or 0 when
// they pay at the checkout.
func (q Quote) PaymentDays() int {
	if q.terms.Company == nil || q.Subscribes() {
		return 0
	}

	return q.terms.Company.PaymentDays
}

// owe makes an order one that is certain, but still has to be paid.
func owe(order *models.Order, days int) {
	order.Status, order.ExpiresAt = models.OrderOpen, nil
	order.DueAt = new(order.PlacedAt.AddDate(0, 0, days))
}

func announceOwed(ctx context.Context, order *models.Order) error {
	if err := outbox.Publish(ctx, outbox.OrderPlaced, orders.Event(*order)); err != nil {
		return err
	}

	if order.Total == 0 {
		return markPaid(ctx, order)
	}

	return outbox.Publish(ctx, outbox.OrderOwed, OwedEvent{OrderID: order.ID})
}

// OwedEvent is what the emails about an unpaid order need to know.
type OwedEvent struct {
	OrderID int64 `json:"order_id"`
	// Reminder is true when staff ask for the money again.
	Reminder bool `json:"reminder"`
}

// Remind emails the customer about an order that they still have to pay.
func Remind(ctx context.Context, order models.Order) error {
	if !order.Owed() {
		return errNotOwed
	}

	return outbox.Publish(ctx, outbox.OrderOwed, OwedEvent{order.ID, true})
}

var errNotOwed = &Problem{"order", "Nobody has to pay for this order anymore."}

// PayOwed starts an online payment for an order that is still owed, and returns
// where to send the customer.
func PayOwed(ctx context.Context, order models.Order, provider string) (string, error) {
	order, err := StopPaying(ctx, order)
	if err != nil {
		return "", err
	}

	if order.Collected() {
		return OrderURL(ctx, order), nil
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		if order, err = model.Query[models.Order]().LockForUpdate().Find(ctx, order.ID); err != nil {
			return err
		}

		if !order.Owed() {
			return errNotOwed
		}

		if err := checkProvider(ctx, provider, false); err != nil {
			return err
		}

		if due, err := pendingPayment(ctx, order.ID); err != nil || due != nil {
			return cmp.Or(err, error(&Problem{"provider", "This order is being paid in another window. Continue there, or try again."}))
		}

		return model.Create(ctx, &models.Payment{
			OrderID: order.ID, Provider: provider, Status: string(payment.Pending), Amount: order.Total, Currency: order.Currency,
		})
	})
	if err != nil {
		return "", err
	}

	items, err := model.Query[models.OrderItem]().WhereEq("order_id", order.ID).OrderBy("id").Get(ctx)
	if err != nil {
		return "", err
	}

	return startPayment(ctx, order, items)
}

// StopPaying ends an online payment that was started for an order and never
// finished. When it turns out to be paid, so is the order that it returns.
func StopPaying(ctx context.Context, order models.Order) (models.Order, error) {
	if !order.Owed() {
		return order, nil
	}

	due, err := pendingPayment(ctx, order.ID)
	if err != nil || due == nil {
		return order, err
	}

	if due.Ref == "" {
		return order, dropPayment(ctx, *due)
	}

	return cancelPayment(ctx, order, *due, models.PaymentVoided)
}

func dropPayment(ctx context.Context, due models.Payment) error {
	_, err := model.Query[models.Payment]().WhereEq("id", due.ID).WhereEq("status", payment.Pending).
		Update(ctx, db.Values{"status": payment.Canceled})

	return err
}

// Received is money that came in outside of Slate.
type Received struct {
	// Method is one of models.ManualPayments.
	Method string
	// Note is something to find it by, such as the number of a check.
	Note   string
	UserID int64
}

// Receive records that an order was paid in full with a check, a transfer or
// anything else that Slate can't see.
func Receive(ctx context.Context, order models.Order, received Received) error {
	order, err := StopPaying(ctx, order)
	if err != nil {
		return err
	}

	if order.Collected() {
		return &Problem{"order", "The customer paid this order online just now."}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		order, err := model.Query[models.Order]().LockForUpdate().Find(ctx, order.ID)
		if err != nil {
			return err
		}

		if !order.Owed() {
			return errNotOwed
		}

		if due, err := pendingPayment(ctx, order.ID); err != nil || due != nil {
			return cmp.Or(err, error(&Problem{"order", "The customer started to pay online just now. Try again in a moment."}))
		}

		now := date.Now(ctx)
		err = model.Create(ctx, &models.Payment{
			OrderID: order.ID, Provider: received.Method, Status: string(payment.Paid), Amount: order.Total, Currency: order.Currency,
			PaidAt: &now, Note: strings.TrimSpace(received.Note), UserID: &received.UserID,
		})
		if err != nil {
			return err
		}

		return markPaid(ctx, &order)
	})
}

// Overdue leaves only the orders that should have been paid by now. Customers
// have until the end of the day that an order is due.
func Overdue(q *model.Builder[models.Order], now time.Time) *model.Builder[models.Order] {
	return q.WhereEq("status", models.OrderOpen).WhereEq("payment_status", models.PaymentPending).WhereLt("due_at", now.AddDate(0, 0, -1))
}
