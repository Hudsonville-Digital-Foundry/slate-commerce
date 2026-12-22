package syncing

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// errLater stops a read that has gone on long enough.
var errLater = errors.New("syncing: the rest comes later")

// copyOrders lists the connection's new and changed orders in Slate. They
// never touch stock, because their effect on it has been synced already, and
// customers get no emails about them.
//
// A connection whose orders can't be read still syncs everything else, so a
// failure is only noted.
func (r *run) copyOrders(ctx context.Context) error {
	c := r.connection

	reader, ok := r.client.(connector.OrderReader)
	if !ok || !c.CopiesOrders {
		return nil
	}

	var reached, since, last time.Time
	if c.OrdersSince != nil {
		reached, since = *c.OrdersSince, *c.OrdersSince

		if !c.OrdersBehind {
			since = since.Add(-overlap)
		}
	}

	started, before := date.Now(ctx), reached

	failure := reader.ReadOrders(ctx, since, func(orders []connector.Order) error {
		for _, o := range orders {
			if o.Updated.Before(last) {
				return errors.New("the orders arrived out of order, so some could be missed")
			}
			last = o.Updated

			copied, err := r.copyOrder(ctx, o)
			if err != nil {
				return err
			}
			if copied {
				r.job.Orders++
			}
		}

		if last.After(reached) {
			reached = last

			if err := r.update(ctx, db.Values{"orders_since": reached}); err != nil {
				return err
			}
		}

		if err := r.progress(ctx); err != nil {
			return err
		}

		// Without progress, the next run would stop at the same point...
		if reached.After(before) && date.Now(ctx).Sub(started) >= ordersFor {
			return errLater
		}

		return nil
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}

	values := db.Values{"orders_behind": errors.Is(failure, errLater), "orders_error": ""}
	if failure != nil && !errors.Is(failure, errLater) {
		values["orders_error"] = explain(failure)
	}

	if err := linkItems(ctx, c.ID); err != nil {
		return err
	}

	return r.update(ctx, values)
}

// copyOrder reports whether anything about the order was new.
func (r *run) copyOrder(ctx context.Context, o connector.Order) (bool, error) {
	c := r.connection
	externalID := c.Account + ":" + o.ID

	digest, err := digestOf(o)
	if err != nil {
		return false, err
	}

	order, err := model.Query[models.Order]().WhereEq("channel", c.Connector).WhereEq("external_id", externalID).First(ctx)
	if db.IsNotFound(err) && o.ImportedAs != "" {
		order, err = model.Query[models.Order]().WhereEq("channel", models.ChannelImport).
			WhereEq("external_id", o.ImportedAs).WhereEq("placed_at", o.Created).First(ctx)
	}
	if err != nil && !db.IsNotFound(err) {
		return false, err
	}

	known := err == nil
	if !known && o.Attempt || known && order.ExternalDigest == digest && value64(order.SyncConnectionID) == c.ID {
		return false, nil
	}

	return true, db.Transaction(ctx, func(ctx context.Context) error {
		if known {
			// Staff may be writing a note on it...
			if order, err = model.Query[models.Order]().LockForUpdate().Find(ctx, order.ID); err != nil {
				return err
			}
		}

		describeOrder(ctx, &order, o)
		order.Channel, order.ExternalID, order.ExternalDigest = c.Connector, &externalID, digest
		order.SyncConnectionID, order.Origin = &c.ID, c.Name

		if email := order.Email; order.CustomerID == nil && strings.Contains(email, "@") {
			customer, err := checkout.Customer(ctx, email, order.ShippingAddress.V)
			if err != nil {
				return err
			}
			order.CustomerID = &customer.ID
		}

		if !known {
			if order.Number, err = checkout.NextNumber(ctx); err != nil {
				return err
			}
			order.Token, order.Note = rand.Text(), clean(o.Note, 5000)
		}

		if err := models.Save(ctx, order.ID, &order); err != nil {
			return err
		}

		if _, err := model.Query[models.OrderItem]().WhereEq("order_id", order.ID).Delete(ctx); err != nil {
			return err
		}

		return model.InsertMany(ctx, describeItems(order.ID, o.Items))
	})
}

func digestOf(o connector.Order) (string, error) {
	// A system may touch an order without changing anything that is copied...
	o.Updated = time.Time{}

	encoded, err := json.Marshal(o)
	sum := sha256.Sum256(encoded)

	return hex.EncodeToString(sum[:]), err
}

func describeOrder(ctx context.Context, order *models.Order, o connector.Order) {
	order.ExternalNumber, order.OriginPlace, order.ExternalURL = clean(o.Number, 255), clean(o.Place, 255), o.URL
	order.PlacedAt, order.PaidAt, order.CanceledAt = o.Placed, o.PaidAt, o.Canceled

	if order.Currency = strings.ToUpper(o.Currency); len(order.Currency) != 3 {
		order.Currency = store.From(ctx).Currency
	}

	// Systems count differently what is part of a subtotal. This one always
	// adds up...
	order.Subtotal = o.Total - o.Tax - o.Shipping + o.Discount
	order.DiscountTotal, order.ShippingTotal, order.TaxTotal, order.Total = o.Discount, o.Shipping, o.Tax, o.Total
	order.RefundedTotal = min(max(o.Refunded, 0), max(o.Total, 0))
	order.ShippingMethod, order.DiscountCode = clean(o.ShippingMethod, 255), clean(o.DiscountCode, 255)

	switch {
	case order.RefundedTotal > 0 && order.RefundedTotal == order.Total:
		order.PaymentStatus = models.PaymentRefunded
	case order.RefundedTotal > 0:
		order.PaymentStatus = models.PaymentPartiallyRefunded
	case o.Paid:
		order.PaymentStatus = models.PaymentPaid
	case o.Canceled != nil:
		order.PaymentStatus = models.PaymentCanceled
	default:
		order.PaymentStatus = models.PaymentPending
	}

	order.FulfillmentStatus = fulfillment(o.Items)

	// A system can stop sharing who bought something, but what is known
	// already stays...
	if email := strings.ToLower(clean(o.Email, 255)); email != "" {
		order.Email = email
	}

	if order.ShippingAddress == nil || o.Address != (connector.Address{}) {
		a := o.Address
		order.ShippingAddress = new(db.NewJSON(models.Address{
			FirstName: clean(a.FirstName, 255), LastName: clean(a.LastName, 255), Company: clean(a.Company, 255),
			Address1: clean(a.Address1, 255), Address2: clean(a.Address2, 255), City: clean(a.City, 255), Region: clean(a.Region, 255),
			PostalCode: clean(a.PostalCode, 255), Country: clean(a.Country, 255), Phone: clean(a.Phone, 255),
		}))
	}
}

func fulfillment(items []connector.OrderItem) string {
	left, fulfilled := int64(0), int64(0)
	for _, item := range items {
		left += item.Quantity - item.Fulfilled - item.Removed
		fulfilled += item.Fulfilled
	}

	switch {
	case left <= 0 && (fulfilled > 0 || len(items) == 0):
		return models.Fulfilled
	case fulfilled > 0:
		return models.PartiallyFulfilled
	default:
		return models.Unfulfilled
	}
}

func describeItems(orderID int64, items []connector.OrderItem) []models.OrderItem {
	described := make([]models.OrderItem, len(items))

	for i, item := range items {
		quantity := max(item.Quantity, 0)
		fulfilled := min(max(item.Fulfilled, 0), quantity)

		described[i] = models.OrderItem{
			OrderID: orderID, Title: cmp.Or(clean(item.Title, 255), "Item without a name"), VariantTitle: clean(item.VariantTitle, 255), SKU: clean(item.SKU, 255),
			Price: item.Price, Quantity: quantity, Discount: item.Discount, Tax: item.Tax, Total: item.Total, RequiresShipping: item.Shippable,
			FulfilledQuantity: fulfilled, RemovedQuantity: min(max(item.Removed, 0), quantity-fulfilled), ExternalVariantID: clean(item.VariantID, 255),
		}
	}

	return described
}

// clean makes text fit, because one odd order must not hold up the others.
func clean(text string, limit int) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\x00", ""))

	if letters := []rune(text); len(letters) > limit {
		return string(letters[:limit])
	}

	return text
}

// linkItems finds out which of Slate's variants were ordered. Some products
// only arrive in Slate after the orders that have them.
func linkItems(ctx context.Context, connectionID int64) error {
	_, err := db.Exec(ctx, `
		update order_items i set variant_id = v.id
		from orders o, sync_records theirs, sync_records ours, sync_connections slate, variants v
		where o.id = i.order_id and o.sync_connection_id = ? and i.variant_id is null and i.external_variant_id <> ''
			and theirs.sync_connection_id = o.sync_connection_id and theirs.external_id = i.external_variant_id and theirs.sync_variant_id is not null
			and slate.connector = ? and ours.sync_connection_id = slate.id and ours.sync_variant_id = theirs.sync_variant_id
			and v.id::text = ours.external_id`, connectionID, SlateConnector)

	return err
}

// CopyOrders says whether a connection's orders are copied into Slate. Those
// that were copied stay.
func CopyOrders(ctx context.Context, c models.SyncConnection, copies bool) error {
	return change(ctx, c.ID, db.Values{"copies_orders": copies, "orders_behind": false, "orders_error": "", "due_at": date.Now(ctx)})
}
