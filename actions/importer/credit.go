package importer

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/accounts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// storeCredit gives customers what they had in another system. Each of them
// gets this once, so that importing a file again adds nothing.
func (j *job) storeCredit(ctx context.Context, rows []row) error {
	if err := require(rows, "balance"); err != nil {
		return err
	}

	currency, seen := store.From(ctx).Currency, map[int64]bool{}

	for _, r := range rows {
		balance, err := money.Parse(strings.NewReplacer("$", "", ",", "", " ", "").Replace(r.get("balance")), currency)

		switch {
		case err != nil:
			j.skip(r, "%q isn't an amount.", r.get("balance"))

			continue
		case balance < 0:
			j.skip(r, "a balance below zero means that the customer owes you money. Slate only imports credit.")

			continue
		case balance == 0:
			j.Skipped++

			continue
		}

		if err := j.openBalance(ctx, r, balance, seen); err != nil {
			return err
		}
	}

	return nil
}

func (j *job) skip(r row, format string, args ...any) {
	j.Skipped++
	j.problem(r, format, args...)
}

func (j *job) openBalance(ctx context.Context, r row, balance int64, seen map[int64]bool) error {
	first, last := r.get("first name"), r.get("last name")
	if first+last == "" {
		first, last, _ = strings.Cut(strings.TrimSpace(r.get("name")), " ")
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		customer, _, err := accounts.Match(ctx, accounts.Person{
			FirstName: first, LastName: last, Email: r.get("email"), Phone: strings.TrimPrefix(r.get("phone"), "'"),
		})
		if p, ok := errors.AsType[*accounts.Problem](err); ok {
			j.skip(r, "%s", p.Message)

			return nil
		}
		if err != nil {
			return err
		}

		if seen[customer.ID] {
			j.skip(r, "an earlier row is about the same customer. Put their whole balance on one row.")

			return nil
		}
		seen[customer.ID] = true

		key := "opening:" + strconv.FormatInt(customer.ID, 10)

		known, err := model.Query[models.CreditEntry]().WhereEq("key", key).First(ctx)
		if err == nil {
			j.Skipped++
			if known.Amount != balance {
				j.problem(r, "this customer already got %s from an earlier file. Change their credit on their page.", money.Format(known.Amount, store.From(ctx).Currency))
			}

			return nil
		}
		if !db.IsNotFound(err) {
			return err
		}

		j.count(true)

		return credit.Add(ctx, credit.Entry{
			CustomerID: customer.ID, Amount: balance, Kind: models.CreditAdjusted, Note: "Balance from " + j.Filename, Key: key,
		})
	})
}
