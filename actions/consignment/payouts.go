package consignment

import (
	"cmp"
	"context"
	"crypto/rand"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Balance is what the store owes an owner. Payable is the part whose waiting
// time is over.
type Balance struct {
	Owed    int64 `json:"owed"`
	Payable int64 `json:"payable"`
}

func BalanceOf(ctx context.Context, customerID int64) (Balance, error) {
	return db.SelectOne[Balance](ctx, `
		select coalesce(sum(amount), 0)::bigint as owed,
			greatest(coalesce(sum(amount) filter (where payable_at <= ?), 0), 0)::bigint as payable
		from consignment_entries where customer_id = ?`, date.Now(ctx), customerID)
}

type Payout struct {
	// Key makes repeating it safe. A random one is used when it is empty.
	Key        string
	CustomerID int64
	Method     string
	Amount     int64
	Note       string
	UserID     *int64
}

// Pay records that an owner got money, or gives it to them as store credit.
func Pay(ctx context.Context, p Payout) error {
	p.Key = cmp.Or(p.Key, rand.Text())

	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.Customer]().LockForUpdate().Find(ctx, p.CustomerID); err != nil {
			return err
		}

		if done, err := model.Query[models.ConsignmentPayout]().WhereEq("key", p.Key).Exists(ctx); err != nil || done {
			return err
		}

		balance, err := BalanceOf(ctx, p.CustomerID)
		if err != nil {
			return err
		}

		currency := store.From(ctx).Currency

		switch {
		case !slices.Contains([]string{models.PayoutCash, models.PayoutCredit, models.PayoutCheck}, p.Method):
			return &Problem{"method", "Choose how you pay."}
		case p.Amount < 1 || p.Amount > balance.Owed:
			return &Problem{"amount", "You owe this customer " + money.Format(max(balance.Owed, 0), currency) + "."}
		}

		number, err := db.SelectOne[int64](ctx, "select nextval('consignment_payout_numbers')")
		if err != nil {
			return err
		}

		now := date.Now(ctx)
		payout := models.ConsignmentPayout{
			StoreID: store.From(ctx).ID, Key: p.Key, Number: "P" + strconv.FormatInt(number, 10), CustomerID: p.CustomerID, UserID: p.UserID, Method: p.Method,
			Currency: currency, Amount: p.Amount, Note: strings.TrimSpace(p.Note), PaidAt: now,
		}
		if err := model.Create(ctx, &payout); err != nil {
			return err
		}

		err = model.Create(ctx, &models.ConsignmentEntry{
			StoreID: store.From(ctx).ID, CustomerID: p.CustomerID, ConsignmentPayoutID: &payout.ID, UserID: p.UserID, Kind: models.ConsignmentPaid, Amount: -p.Amount,
			Note: "Payout " + payout.Number, Key: "payout:" + p.Key, PayableAt: now, HappenedAt: now,
		})
		if err != nil || p.Method != models.PayoutCredit {
			return err
		}

		return credit.Add(ctx, credit.Entry{
			CustomerID: p.CustomerID, Amount: p.Amount, Kind: models.CreditConsignment, Note: "Consignment payout " + payout.Number,
			Key: "consignment-payout:" + p.Key, UserID: p.UserID,
		})
	})
}

// Correct changes what the store owes by hand, such as for a fee.
func Correct(ctx context.Context, customerID, amount int64, note, key string, userID *int64) error {
	if amount == 0 || max(amount, -amount) > mostMoney {
		return &Problem{"amount", "Enter an amount."}
	}

	now := date.Now(ctx)
	_, _, err := model.FirstOrCreate[models.ConsignmentEntry](ctx, db.Values{"key": "correction:" + cmp.Or(key, rand.Text())}, db.Values{
		"store_id": store.From(ctx).ID, "customer_id": customerID, "user_id": userID, "kind": models.ConsignmentCorrection, "amount": amount, "note": strings.TrimSpace(note),
		"payable_at": now, "happened_at": now,
	})

	return err
}
