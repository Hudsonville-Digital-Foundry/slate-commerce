// Package credit is the only code that changes a customer's store credit.
// Every change is an entry in a ledger, and each entry has a key so that
// repeating it does nothing.
package credit

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Problem is something about a request that has to be corrected.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

type Entry struct {
	CustomerID int64
	// Amount is below zero for credit that is spent.
	Amount int64
	// Kind is one of the kinds in models, such as models.CreditTradeIn.
	Kind    string
	Note    string
	Key     string
	OrderID *int64
	// UserID is the member of staff who did it.
	UserID *int64
	// HappenedAt is now when it is zero.
	HappenedAt time.Time
	// Done says that this already happened somewhere without a connection. It is
	// recorded even when the customer didn't have that much.
	Done bool
}

// Add records an entry that wasn't recorded yet.
func Add(ctx context.Context, e Entry) error {
	if e.HappenedAt.IsZero() {
		e.HappenedAt = date.Now(ctx)
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		customer, err := model.Query[models.Customer]().LockForUpdate().Find(ctx, e.CustomerID)
		if err != nil {
			return err
		}

		if known, err := model.Query[models.CreditEntry]().WhereEq("key", e.Key).Exists(ctx); err != nil || known {
			return err
		}

		if e.Amount < 0 && !e.Done && customer.StoreCredit+e.Amount < 0 {
			return &Problem{"amount", "This customer has " + money.Format(max(customer.StoreCredit, 0), store.From(ctx).Currency) + " of store credit."}
		}

		storeID := store.From(ctx).ID
		if e.OrderID != nil {
			if storeID, err = db.SelectOne[int64](ctx, "select store_id from orders where id = ?", *e.OrderID); err != nil {
				return err
			}
		}

		err = model.Create(ctx, &models.CreditEntry{
			StoreID: storeID, CustomerID: e.CustomerID, Amount: e.Amount, Kind: e.Kind, Note: e.Note, Key: e.Key, OrderID: e.OrderID, UserID: e.UserID,
			HappenedAt: e.HappenedAt,
		})
		if err != nil {
			return err
		}

		return model.Update(ctx, &customer, db.Values{"store_credit": customer.StoreCredit + e.Amount})
	})
}
