package repairs

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/tax"
)

// Payment is money that staff took, or gave back when the amount is below zero.
type Payment struct {
	Method string
	Amount int64
	Note   string
	// Key makes repeating it safe. A random one is used when it is empty.
	Key    string
	UserID *int64
}

// ByHand lists how staff can say that a repair was paid.
var ByHand = []string{models.PayoutCash, models.PayoutCheck, models.PaidAtRegister, models.PayoutCredit}

func AddPayment(ctx context.Context, id int64, p Payment) error {
	p.Key = cmp.Or(p.Key, rand.Text())

	return db.Transaction(ctx, func(ctx context.Context) error {
		repair, err := lock(ctx, id)
		if err != nil {
			return err
		}

		if done, err := model.Query[models.RepairPayment]().WhereEq("key", "staff:"+p.Key).Exists(ctx); err != nil || done {
			return err
		}

		if err := model.Load(ctx, &repair, "items", "payments"); err != nil {
			return err
		}

		most := max(repair.Total(), repair.Deposit) - repair.Paid()

		switch {
		case !slices.Contains(ByHand, p.Method):
			return &Problem{"method", "Choose how they paid."}
		case p.Amount == 0:
			return &Problem{"amount", "Enter an amount."}
		case p.Amount > most:
			return &Problem{"amount", "There is " + money.Format(max(most, 0), repair.Currency) + " left to pay."}
		case -p.Amount > repair.Paid():
			return &Problem{"amount", "The customer paid " + money.Format(repair.Paid(), repair.Currency) + "."}
		}

		if p.Method == models.PayoutCredit {
			kind := models.CreditUsed
			if p.Amount < 0 {
				kind = models.CreditAdjusted
			}

			err := credit.Add(ctx, credit.Entry{
				CustomerID: repair.CustomerID, Amount: -p.Amount, Kind: kind, Note: "Repair " + repair.Number, Key: "repair:" + p.Key,
				UserID: p.UserID,
			})
			if err != nil {
				return err
			}
		}

		return record(ctx, repair, models.RepairPayment{
			Method: p.Method, Amount: p.Amount, Note: strings.TrimSpace(p.Note), Key: "staff:" + p.Key, UserID: p.UserID,
		})
	})
}

func record(ctx context.Context, repair models.Repair, p models.RepairPayment) error {
	p.RepairID, p.PaidAt = repair.ID, date.Now(ctx)
	if err := model.Create(ctx, &p); err != nil {
		return err
	}

	what := "Paid " + money.Format(p.Amount, repair.Currency)
	if p.Amount < 0 {
		what = "Gave back " + money.Format(-p.Amount, repair.Currency)
	}

	return log(ctx, repair.ID, p.UserID, what)
}

// Due is what a customer can pay online now: the deposit once they approved the
// estimate, or everything that is left when the repair is ready. It needs the
// items and the payments.
func Due(repair models.Repair) (amount int64, deposit bool) {
	left := repair.Total() - repair.Paid()

	switch {
	case repair.Status == models.RepairReady:
		// The rest is only tax when they paid more than the work costs, and an
		// order can't say that...
		if repair.TaxPending || repair.Paid() > repair.Subtotal() || repair.Paid() < 0 {
			return 0, false
		}

		return max(left, 0), false
	case repair.Status == models.RepairWorking || repair.Status == models.RepairWaiting:
		return max(min(repair.Deposit-repair.Paid(), left), 0), true
	}

	return 0, false
}

// Pay makes an order for what is due, and returns where the customer pays it.
func Pay(ctx context.Context, repair models.Repair, provider string, expected int64) (string, error) {
	if err := endOrders(ctx, repair.ID); err != nil {
		return "", err
	}

	if err := model.Load(ctx, &repair, "customer", "items", "payments"); err != nil {
		return "", err
	}

	due, deposit := Due(repair)
	if due == 0 {
		return URL(ctx, repair), nil
	}

	if due != expected {
		return "", &Problem{"payment", "What you have to pay has changed. Reload the page and check it again."}
	}

	terms, err := pricing.For(ctx, &repair.CustomerID, nil)
	if err != nil {
		return "", err
	}

	bill := checkout.Bill{
		Customer: *repair.Customer, Company: terms.Company, Provider: provider,
		Placed: func(ctx context.Context, order models.Order) error {
			_, err := db.Exec(ctx, "insert into repair_orders (order_id, repair_id) values (?, ?)", order.ID, repair.ID)

			return err
		},
	}

	if deposit {
		// The tax is on the order for the rest, once the work is done...
		bill.Taxes.Included = repair.TaxesIncluded
		bill.Lines = []checkout.BillLine{{Title: "Deposit for repair " + repair.Number, Quantity: 1, Price: due}}

		return checkout.PayBill(ctx, bill)
	}

	bill.Paid, bill.PaidTitle = repair.Paid(), "Paid before"
	bill.Taxes = checkout.Taxes{Provider: repair.TaxProvider, Reference: repair.TaxReference, Estimated: repair.TaxEstimated, Included: repair.TaxesIncluded}

	slices.SortFunc(repair.Items, func(a, b models.RepairItem) int { return a.Position - b.Position })
	for _, item := range repair.Items {
		var taxes []tax.Tax
		if err := json.Unmarshal(item.Taxes.V, &taxes); err != nil {
			return "", err
		}

		bill.Lines = append(bill.Lines, checkout.BillLine{
			Title: item.Title + " (repair " + repair.Number + ")", Quantity: item.Quantity, Price: item.Price, Taxes: taxes,
		})
	}

	return checkout.PayBill(ctx, bill)
}

// endOrders stops the payments that the customer started before, and records
// those that turn out to be paid.
func endOrders(ctx context.Context, repairID int64) error {
	open, err := model.Query[models.Order]().WhereEq("status", models.OrderPending).
		WhereRaw("id in (select order_id from repair_orders where repair_id = ?)", repairID).Get(ctx)
	if err != nil {
		return err
	}

	for _, order := range open {
		if _, err := checkout.CancelPending(ctx, order); err != nil {
			return err
		}
	}

	return CatchUp(ctx, repairID)
}

// CatchUp records what became of the orders of one repair.
func CatchUp(ctx context.Context, repairID int64) error {
	ids, err := db.Select[int64](ctx, "select order_id from repair_orders where repair_id = ? order by order_id", repairID)

	failures := []error{err}
	for _, id := range ids {
		failures = append(failures, Reconcile(ctx, id))
	}

	return errors.Join(failures...)
}

// Reconcile compares what an order paid with what was recorded for the repair,
// and records the difference. Repeating it does nothing, and so does an order
// that isn't for a repair.
func Reconcile(ctx context.Context, orderID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		repairIDs, err := db.Select[int64](ctx, "select repair_id from repair_orders where order_id = ?", orderID)
		if err != nil || len(repairIDs) == 0 {
			return err
		}

		repair, err := lock(ctx, repairIDs[0])
		if err != nil {
			return err
		}

		order, err := model.Find[models.Order](ctx, orderID)
		if err != nil {
			return err
		}

		known, err := model.Query[models.RepairPayment]().WhereEq("order_id", orderID).Get(ctx)
		if err != nil {
			return err
		}

		var difference int64
		if order.Collected() {
			difference = order.Total - order.RefundedTotal
		}
		for _, p := range known {
			difference -= p.Amount
		}

		if difference == 0 {
			return nil
		}

		return record(ctx, repair, models.RepairPayment{
			OrderID: &order.ID, Method: models.PaidOnline, Amount: difference, Note: "Order " + order.Number,
			Key: fmt.Sprintf("order:%d:%d", order.ID, len(known)),
		})
	})
}
