package checkout

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// paymentWindow is how long stock is held for a shopper who is paying. Stripe
// doesn't accept less than 30 minutes.
const paymentWindow = 35 * time.Minute

// Details is what a shopper fills in at checkout.
type Details struct {
	Destination
	Email    string
	Provider string
	// ExpectedTotal is the total the shopper saw. Nobody is asked to pay
	// anything else.
	ExpectedTotal int64
}

// Place turns a cart into an order that waits for payment, and returns where
// to send the shopper: the payment page, or the order's own page when there
// is nothing left to pay.
func Place(ctx context.Context, cart models.Cart, details Details) (string, error) {
	previous, err := openOrder(ctx, cart.ID)
	if err != nil {
		return "", err
	}

	if previous != nil {
		settled, err := CancelPending(ctx, *previous)
		if err != nil {
			return "", err
		}

		if settled.Collected() {
			return OrderURL(ctx, settled), nil
		}
	}

	order, items, err := place(ctx, cart, details)
	if err != nil {
		return "", err
	}

	if order.Collected() {
		return OrderURL(ctx, order), nil
	}

	return startPayment(ctx, order, items)
}

// OrderURL is the page where a shopper follows their order.
func OrderURL(ctx context.Context, order models.Order) string {
	return store.From(ctx).URL + "/checkout/orders/" + order.Token
}

// DownloadURL is where a shopper gets a file that came with their order.
func DownloadURL(orderURL string, download models.Download) string {
	return orderURL + "/downloads/" + strconv.FormatInt(download.ID, 10)
}

func openOrder(ctx context.Context, cartID int64) (*models.Order, error) {
	order, err := model.Query[models.Order]().WhereEq("cart_id", cartID).WhereNe("payment_status", models.PaymentCanceled).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &order, err
}

func place(ctx context.Context, cart models.Cart, details Details) (order models.Order, items []models.OrderItem, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if cart, err = model.Query[models.Cart]().LockForUpdate().Find(ctx, cart.ID); err != nil {
			return err
		}

		quote, err := Price(ctx, cart, details.Destination)
		if err != nil {
			return err
		}

		if len(quote.Problems) > 0 {
			return &quote.Problems[0]
		}

		if quote.Total != details.ExpectedTotal {
			return &Problem{"cart", "The total has changed to " + money.Format(quote.Total, quote.Currency) + ". Check it and try again."}
		}

		if quote.Total > 0 {
			if err := checkProvider(ctx, details.Provider); err != nil {
				return err
			}
		}

		if order, err = createOrder(ctx, cart, quote, details); err != nil {
			return err
		}

		if items, err = createItems(ctx, order, quote); err != nil {
			return err
		}

		if err := inventory.Reserve(ctx, items); err != nil {
			return err
		}

		if err := useDiscount(ctx, quote.DiscountCode); err != nil {
			return err
		}

		if err := outbox.Publish(ctx, outbox.OrderPlaced, orderEvent(order)); err != nil {
			return err
		}

		if order.Total == 0 {
			return markPaid(ctx, &order)
		}

		return nil
	})

	if short, ok := errors.AsType[*inventory.OutOfStock](err); ok {
		return order, items, &Problem{"cart", "There isn't enough left of " + strings.Join(short.Titles, ", ") + "."}
	}

	if db.IsUniqueViolation(err) {
		return order, items, &Problem{"cart", "This cart is already being checked out. Wait a moment and try again."}
	}

	return order, items, err
}

func checkProvider(ctx context.Context, id string) error {
	options, err := module.From(ctx).Payments(ctx)
	if err != nil {
		return err
	}

	if !slices.ContainsFunc(options, func(o module.PaymentOption) bool { return o.ID == id }) {
		return &Problem{"provider", "Choose how to pay."}
	}

	return nil
}

func createOrder(ctx context.Context, cart models.Cart, quote Quote, details Details) (models.Order, error) {
	number, err := NextNumber(ctx)
	if err != nil {
		return models.Order{}, err
	}

	email := strings.ToLower(strings.TrimSpace(details.Email))

	customer, err := Customer(ctx, email, details.Address)
	if err != nil {
		return models.Order{}, err
	}

	now := date.Now(ctx)
	order := models.Order{
		Number:            number,
		Token:             rand.Text(),
		Channel:           models.ChannelOnline,
		CartID:            &cart.ID,
		CustomerID:        &customer.ID,
		Email:             email,
		Currency:          quote.Currency,
		Subtotal:          quote.Subtotal,
		DiscountTotal:     quote.DiscountTotal,
		ShippingTotal:     quote.ShippingTotal,
		TaxTotal:          quote.TaxTotal,
		Total:             quote.Total,
		DiscountCode:      quote.DiscountCode,
		ShippingAddress:   new(db.NewJSON(details.Address)),
		PaymentStatus:     models.PaymentPending,
		FulfillmentStatus: models.Unfulfilled,
		PlacedAt:          now,
		ExpiresAt:         new(now.Add(paymentWindow)),
	}

	if quote.ShippingRate != nil {
		order.ShippingMethod = quote.ShippingRate.Name
	}

	if quote.Total > 0 {
		order.PaymentProvider = details.Provider
	}

	err = model.Create(ctx, &order)

	return order, err
}

// NextNumber takes the next number that people know orders by.
func NextNumber(ctx context.Context) (string, error) {
	number, err := db.SelectOne[int64](ctx, "select nextval('order_numbers')")

	return strconv.FormatInt(number, 10), err
}

// Customer finds the customer with an email address, or creates one.
func Customer(ctx context.Context, email string, address models.Address) (models.Customer, error) {
	customer, _, err := model.FirstOrCreate[models.Customer](ctx, db.Values{"email": email}, db.Values{
		"first_name": address.FirstName, "last_name": address.LastName, "phone": address.Phone, "address": db.NewJSON(address),
	})

	return customer, err
}

func createItems(ctx context.Context, order models.Order, quote Quote) ([]models.OrderItem, error) {
	items := make([]models.OrderItem, len(quote.Lines))

	for i, line := range quote.Lines {
		items[i] = models.OrderItem{
			OrderID:          order.ID,
			VariantID:        &line.VariantID,
			Title:            line.Title,
			VariantTitle:     line.VariantTitle,
			SKU:              line.SKU,
			Price:            line.Price,
			Quantity:         line.Quantity,
			Discount:         line.Discount,
			Tax:              line.Tax,
			Total:            line.Total,
			RequiresShipping: line.variant.RequiresShipping,
			WeightGrams:      line.variant.WeightGrams,
		}

		if err := model.Create(ctx, &items[i]); err != nil {
			return nil, err
		}
	}

	return items, orders.RememberDownloads(ctx, order.ID)
}

func useDiscount(ctx context.Context, code string) error {
	if code == "" {
		return nil
	}

	result, err := db.Exec(ctx, `
		update discounts set used_count = used_count + 1
		where code = ? and (usage_limit is null or used_count < usage_limit)`, code)
	if err != nil {
		return err
	}

	if used, err := result.RowsAffected(); err != nil || used == 0 {
		return errors.Join(err, &Problem{"discount_code", "This discount code has been used up."})
	}

	return nil
}

func startPayment(ctx context.Context, order models.Order, items []models.OrderItem) (string, error) {
	provider, _ := module.From(ctx).Payment(order.PaymentProvider)
	orderURL := OrderURL(ctx, order)

	req := payment.Request{
		Key:       "order-" + order.Token,
		Reference: order.Number,
		Email:     order.Email,
		Currency:  order.Currency,
		Amount:    order.Total,
		ExpiresAt: *order.ExpiresAt,
		ReturnURL: orderURL,
		CancelURL: orderURL + "?canceled=1",
	}

	if order.ShippingAddress != nil && slices.ContainsFunc(items, func(i models.OrderItem) bool { return i.RequiresShipping }) {
		req.ShipTo = &order.ShippingAddress.V
	}

	for _, item := range items {
		if amount := item.Total - item.Tax; amount > 0 {
			req.Items = append(req.Items, payment.Item{Name: fmt.Sprintf("%s × %d", item.Title, item.Quantity), Amount: amount})
		}
	}
	if order.ShippingTotal > 0 {
		req.Items = append(req.Items, payment.Item{Name: "Delivery: " + order.ShippingMethod, Amount: order.ShippingTotal})
	}
	if order.TaxTotal > 0 {
		req.Items = append(req.Items, payment.Item{Name: "Tax", Amount: order.TaxTotal})
	}

	session, err := provider.Start(ctx, req)
	if err != nil {
		slog.ErrorContext(ctx, "a payment could not be started", "order", order.Number, "provider", order.PaymentProvider, "error", err)

		if err := cancel(ctx, order.ID); err != nil {
			return "", err
		}

		return "", &Problem{"provider", "We couldn't reach the payment service. You haven't been charged. Please try again."}
	}

	saved, err := model.Query[models.Order]().WhereEq("id", order.ID).WhereEq("payment_status", models.PaymentPending).
		Update(ctx, db.Values{"payment_ref": session.Ref, "payment_url": session.URL})
	if err != nil {
		return "", err
	}

	if saved == 0 {
		// Another tab canceled this order while the payment was being set up...
		if _, err := provider.Cancel(ctx, session.Ref); err != nil {
			return "", err
		}

		return "", &Problem{"cart", "This cart was checked out again in another window. Continue there, or try again."}
	}

	return session.URL, nil
}

// Settle asks the payment provider what became of an order's payment and
// records the answer. Webhooks and shoppers coming back only trigger it, so
// neither can say that an order was paid.
func Settle(ctx context.Context, order models.Order) (models.Order, error) {
	provider, ok := module.From(ctx).Payment(order.PaymentProvider)
	if order.PaymentStatus != models.PaymentPending || order.PaymentRef == "" || !ok {
		return order, nil
	}

	paid, err := provider.Lookup(ctx, order.PaymentRef)
	if err != nil {
		return order, err
	}

	return record(ctx, order.ID, paid)
}

// SettleRef settles the order that a payment belongs to, if there is one.
func SettleRef(ctx context.Context, provider, ref string) error {
	order, err := model.Query[models.Order]().WhereEq("payment_provider", provider).WhereEq("payment_ref", ref).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	_, err = Settle(ctx, order)

	return err
}

// CancelPending stops an order from being paid and gives its stock back,
// unless it turns out that the shopper paid first.
func CancelPending(ctx context.Context, order models.Order) (models.Order, error) {
	if order.PaymentStatus != models.PaymentPending {
		return order, nil
	}

	if order.PaymentRef == "" {
		if err := cancel(ctx, order.ID); err != nil {
			return order, err
		}

		return model.Find[models.Order](ctx, order.ID)
	}

	provider, ok := module.From(ctx).Payment(order.PaymentProvider)
	if !ok {
		return order, fmt.Errorf("the module that took the payment for order %s isn't installed", order.Number)
	}

	ended, err := provider.Cancel(ctx, order.PaymentRef)
	if err != nil {
		return order, err
	}

	if ended.Status == payment.Pending {
		return order, &Problem{"cart", "The payment for order " + order.Number + " is still being processed, so it can't be canceled yet. Try again later."}
	}

	return record(ctx, order.ID, ended)
}

// ExpireOverdue cancels orders whose shoppers never paid.
func ExpireOverdue(ctx context.Context) error {
	overdue, err := model.Query[models.Order]().
		WhereEq("payment_status", models.PaymentPending).WhereLe("expires_at", date.Now(ctx)).
		OrderBy("expires_at").Limit(100).Get(ctx)
	if err != nil {
		return err
	}

	var failures []error
	for _, order := range overdue {
		if _, err := CancelPending(ctx, order); err != nil {
			failures = append(failures, fmt.Errorf("order %s: %w", order.Number, err))
		}
	}

	return errors.Join(failures...)
}

func record(ctx context.Context, orderID int64, result payment.Payment) (models.Order, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.Order, error) {
		order, err := model.Query[models.Order]().LockForUpdate().Find(ctx, orderID)
		if err != nil {
			return order, err
		}

		switch {
		case result.Status == payment.Canceled && order.PaymentStatus == models.PaymentPending:
			err = cancelLocked(ctx, &order)

			return order, err
		case result.Status != payment.Paid || order.Collected():
			return order, nil
		case order.PaymentStatus == models.PaymentCanceled:
			err = model.Update(ctx, &order, db.Values{
				"attention": "This order was paid after it was canceled. Refund it at the payment provider, or fulfill it by hand.",
			})

			return order, err
		case result.Amount != order.Total || result.Currency != order.Currency:
			err = model.Update(ctx, &order, db.Values{
				"attention": "The payment is " + money.Format(result.Amount, result.Currency) + ", but the order is " +
					money.Format(order.Total, order.Currency) + ". Check it at the payment provider.",
				"expires_at": nil,
			})

			return order, err
		}

		err = markPaid(ctx, &order)

		return order, err
	})
}

func markPaid(ctx context.Context, order *models.Order) error {
	err := model.Update(ctx, order, db.Values{
		"payment_status": models.PaymentPaid, "paid_at": date.Now(ctx), "expires_at": nil,
	})
	if err != nil {
		return err
	}

	if err := orders.Deliver(ctx, order); err != nil {
		return err
	}

	return outbox.Publish(ctx, outbox.OrderPaid, orderEvent(*order))
}

func cancel(ctx context.Context, orderID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		order, err := model.Query[models.Order]().LockForUpdate().Find(ctx, orderID)
		if err != nil || order.PaymentStatus != models.PaymentPending {
			return err
		}

		return cancelLocked(ctx, &order)
	})
}

func cancelLocked(ctx context.Context, order *models.Order) error {
	items, err := model.Query[models.OrderItem]().WhereEq("order_id", order.ID).OrderBy("variant_id").Get(ctx)
	if err != nil {
		return err
	}

	for _, item := range items {
		if err := inventory.Release(ctx, item, item.Quantity, "cancel"); err != nil {
			return err
		}
	}

	if order.DiscountCode != "" {
		_, err := db.Exec(ctx, "update discounts set used_count = greatest(used_count - 1, 0) where code = ?", order.DiscountCode)
		if err != nil {
			return err
		}
	}

	err = model.Update(ctx, order, db.Values{
		"payment_status": models.PaymentCanceled, "canceled_at": date.Now(ctx), "expires_at": nil,
	})
	if err != nil {
		return err
	}

	return outbox.Publish(ctx, outbox.OrderCanceled, orderEvent(*order))
}

func orderEvent(order models.Order) map[string]any {
	return map[string]any{"order_id": order.ID, "number": order.Number, "channel": order.Channel, "total": order.Total, "currency": order.Currency}
}

// availableTo is the stock a cart can order: what is for sale, and what the
// cart's own unpaid order is holding.
func availableTo(ctx context.Context, cart models.Cart, variantIDs []int64) (map[int64]int64, error) {
	available, err := inventory.Available(ctx, variantIDs)
	if err != nil {
		return nil, err
	}

	held, err := db.Select[models.Allocation](ctx, `
		select a.* from allocations a
		join order_items i on i.id = a.order_item_id
		join orders o on o.id = i.order_id
		where o.cart_id = ? and o.payment_status = 'pending'`, cart.ID)

	for _, a := range held {
		if _, tracked := available[a.VariantID]; tracked {
			available[a.VariantID] += a.Quantity
		}
	}

	return available, err
}
