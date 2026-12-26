package checkout

import (
	"context"
	"crypto/rand"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/tax"
)

// Taxes are the taxes on a sale that isn't in a cart.
type Taxes struct {
	Lines []([]tax.Tax)
	// Pending says that nobody knows the tax, and Lines is empty then.
	Pending bool
	// Included says that the prices already have the tax in them.
	Included  bool
	Provider  string
	Reference string
	Estimated bool
}

// TaxOn works out the taxes on a sale as checkout does.
func TaxOn(ctx context.Context, sale tax.Sale) (Taxes, error) {
	q := Quote{Currency: sale.Currency}

	result, err := q.taxesOn(ctx, sale)
	if err != nil || result == nil {
		return Taxes{Pending: true, Included: sale.Included}, err
	}

	return Taxes{Lines: result.Lines, Included: sale.Included, Provider: q.taxProvider, Reference: q.taxReference, Estimated: q.taxEstimated}, nil
}

// Bill is something that a customer pays for without a cart, such as a repair.
type Bill struct {
	Customer models.Customer
	Provider string
	Lines    []BillLine
	// Paid is what the customer paid for it before, and PaidTitle says how. It
	// can't be more than the lines come to before tax.
	Paid      int64
	PaidTitle string
	Taxes     Taxes
	// Placed runs in the transaction that makes the order.
	Placed func(ctx context.Context, order models.Order) error
}

type BillLine struct {
	Title    string
	Quantity int64
	Price    int64
	Taxes    []tax.Tax
}

// PayBill makes an order that waits for payment, and returns where the customer
// pays. Nothing in it has to be sent.
func PayBill(ctx context.Context, bill Bill) (string, error) {
	if err := checkProvider(ctx, bill.Provider, false); err != nil {
		return "", err
	}

	var order models.Order
	var items []models.OrderItem

	err := db.Transaction(ctx, func(ctx context.Context) (err error) {
		if order, items, err = placeBill(ctx, bill); err != nil {
			return err
		}

		if err := outbox.Publish(ctx, outbox.OrderPlaced, orders.Event(order)); err != nil {
			return err
		}

		err = model.Create(ctx, &models.Payment{
			OrderID: order.ID, Provider: bill.Provider, Status: string(payment.Pending), Amount: order.Total, Currency: order.Currency,
		})
		if err != nil {
			return err
		}

		return bill.Placed(ctx, order)
	})
	if err != nil {
		return "", err
	}

	return startPayment(ctx, order, items)
}

func placeBill(ctx context.Context, bill Bill) (models.Order, []models.OrderItem, error) {
	number, err := NextNumber(ctx)
	if err != nil {
		return models.Order{}, nil, err
	}

	now := date.Now(ctx)
	order := models.Order{
		StoreID: store.From(ctx).ID, Number: number, Token: rand.Text(), Source: models.SourceOnline, CustomerID: &bill.Customer.ID, Currency: store.From(ctx).Currency,
		DiscountTotal: bill.Paid, TaxProvider: bill.Taxes.Provider, TaxReference: bill.Taxes.Reference, TaxEstimated: bill.Taxes.Estimated,
		TaxesIncluded: bill.Taxes.Included,
		Status:        models.OrderPending, PaymentStatus: models.PaymentPending, FulfillmentStatus: models.Fulfilled,
		PlacedAt: now, ExpiresAt: new(now.Add(paymentWindow)),
	}

	terms, err := pricing.For(ctx, &bill.Customer.ID, nil)
	if err != nil {
		return models.Order{}, nil, err
	}
	boughtFor(&order, terms.Company)

	if bill.Customer.Email != nil {
		order.Email = *bill.Customer.Email
	}

	amounts := make([]int64, len(bill.Lines))
	for i, line := range bill.Lines {
		amounts[i] = line.Price * line.Quantity
		order.Subtotal += amounts[i]
		order.TaxTotal += tax.Sum(line.Taxes)
	}
	order.Total = tax.Total(order.Subtotal-order.DiscountTotal, order.TaxTotal, order.TaxesIncluded)

	if err := model.Create(ctx, &order); err != nil {
		return order, nil, err
	}

	if bill.Paid > 0 {
		err := model.Create(ctx, &models.OrderDiscount{OrderID: order.ID, Title: bill.PaidTitle, Amount: bill.Paid})
		if err != nil {
			return order, nil, err
		}
	}

	items, paid := make([]models.OrderItem, len(bill.Lines)), money.Share(bill.Paid, amounts)
	for i, line := range bill.Lines {
		due := tax.Sum(line.Taxes)
		items[i] = models.OrderItem{
			OrderID: order.ID, Title: line.Title, Price: line.Price, Quantity: line.Quantity, Discount: paid[i], Tax: due,
			Total: tax.Total(amounts[i]-paid[i], due, order.TaxesIncluded), FulfilledQuantity: line.Quantity,
		}

		if err := model.Create(ctx, &items[i]); err != nil {
			return order, nil, err
		}

		if err := saveTaxes(ctx, order.ID, &items[i].ID, line.Taxes); err != nil {
			return order, nil, err
		}
	}

	return order, items, nil
}
