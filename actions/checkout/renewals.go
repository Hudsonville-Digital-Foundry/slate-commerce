package checkout

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
)

// PriceRenewal works out what the next order of a subscription costs. The
// subscription has to be loaded with its items.
func PriceRenewal(ctx context.Context, s models.Subscription) (Quote, error) {
	items, err := model.Query[models.SubscriptionItem]().WhereEq("subscription_id", s.ID).OrderBy("id").
		With("variant.product.media.stored_image", "variant.product.media.video.poster").Get(ctx)
	if err != nil {
		return Quote{}, err
	}

	b := basket{customerID: &s.CustomerID, storeID: s.StoreID, renews: true, taxesIncluded: s.TaxesIncluded, agreed: map[int64]int64{}}
	for _, item := range items {
		b.agreed[item.ID] = item.Price
		b.items = append(b.items, models.CartItem{
			ID: item.ID, VariantID: item.VariantID, Quantity: item.Quantity, Properties: item.Properties, Variant: item.Variant,
		})
	}

	to := Destination{Address: s.Address.V, ShippingRateID: s.ShippingRateID}
	quote, err := b.price(ctx, to)

	// The delivery option that they chose may be gone by now...
	if err == nil && slices.ContainsFunc(quote.Problems, func(p Problem) bool { return p.Field == "shipping_rate_id" }) {
		to.ShippingRateID = ""

		return b.price(ctx, to)
	}

	return quote, err
}

// PlaceRenewal places the next order of a subscription, which holds the stock.
// ChargeRenewal takes the payment that it returns. There is none when there is
// nothing to pay.
func PlaceRenewal(ctx context.Context, s models.Subscription) (order models.Order, due *models.Payment, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		quote, err := PriceRenewal(ctx, s)
		if err != nil {
			return err
		}

		if len(quote.Problems) > 0 {
			return &quote.Problems[0]
		}

		if quote.TaxPending {
			return &Problem{"address.postal_code", "We can't work out the tax for this address."}
		}

		customer, err := model.Find[models.Customer](ctx, s.CustomerID)
		if err != nil {
			return err
		}

		order, err = newOrder(ctx, quote, customer, Details{Destination: Destination{Address: s.Address.V}, Email: s.Email})
		if err != nil {
			return err
		}
		// Slate finds out by itself what became of the payment...
		order.SubscriptionID, order.ExpiresAt = &s.ID, nil

		if _, err := save(ctx, &order, quote); err != nil {
			return err
		}

		if err := outbox.Publish(ctx, outbox.OrderPlaced, orders.Event(order)); err != nil {
			return err
		}

		if order.Total == 0 {
			return markPaid(ctx, &order)
		}

		due = &models.Payment{
			OrderID: order.ID, Provider: s.Provider, Card: cmp.Or(s.Card, "none"), Status: string(payment.Pending),
			Amount: order.Total, Currency: order.Currency,
		}

		return model.Create(ctx, due)
	})

	if short, ok := errors.AsType[*inventory.OutOfStock](err); ok {
		return order, nil, &Problem{"cart", "There isn't enough left of " + strings.Join(short.Titles, ", ") + "."}
	}

	return order, due, err
}

// PendingRenewal returns the order that a subscription is still being charged
// for, or nil.
func PendingRenewal(ctx context.Context, subscriptionID int64) (*models.Order, *models.Payment, error) {
	order, err := model.Query[models.Order]().WhereEq("subscription_id", subscriptionID).WhereEq("status", models.OrderPending).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}

	due, err := pendingPayment(ctx, order.ID)

	return &order, due, err
}

// ChargeRenewal charges the saved card for an order. An order that can't be paid
// is canceled, and the error is a payment.ErrRefused. After any other error,
// nobody knows whether it was paid, so call it again with repeated.
//
// Ended runs in the transaction that records the outcome, and only once.
func ChargeRenewal(ctx context.Context, order models.Order, due models.Payment, repeated bool, ended func(ctx context.Context, order models.Order, refused error) error) error {
	provider, ok := module.From(ctx).Payment(due.Provider)
	keeper, keeps := provider.(payment.Keeper)
	if !ok || !keeps {
		return errors.New("the module that keeps the card isn't installed")
	}

	ref, paid, refused := keeper.Charge(ctx, payment.Charge{
		Key: "order-" + order.Token, Card: due.Card, Reference: order.Number, Amount: due.Amount, Currency: due.Currency, Repeated: repeated,
	})
	if refused != nil && !errors.Is(refused, payment.ErrRefused) {
		return refused
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		order, err := model.Query[models.Order]().LockForUpdate().Find(ctx, order.ID)
		if err != nil || order.Status != models.OrderPending {
			return err
		}

		if refused != nil {
			if err := cancelLocked(ctx, &order, models.PaymentVoided); err != nil {
				return err
			}

			return ended(ctx, order, refused)
		}

		if err := model.Update(ctx, &due, db.Values{"ref": ref}); err != nil {
			return err
		}

		if order, err = record(ctx, due, paid, models.PaymentVoided); err != nil || !order.Collected() {
			return err
		}

		return ended(ctx, order, nil)
	})

	return cmp.Or(err, refused)
}
