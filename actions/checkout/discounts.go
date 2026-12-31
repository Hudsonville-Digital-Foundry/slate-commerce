package checkout

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const maxCodes = 100

// NormalizeCode lets shoppers type a code in any case.
func NormalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// SaveDiscount adds a discount, or changes the one with the same ID. It never
// writes how often a discount was used, because checkouts change that at any
// moment. A new discount is for the store that ctx is about.
func SaveDiscount(ctx context.Context, input models.Discount, codes []string) (models.Discount, error) {
	wanted := []string{}
	for _, code := range codes {
		if code = NormalizeCode(code); code != "" && !slices.Contains(wanted, code) {
			wanted = append(wanted, code)
		}
	}

	switch {
	case len(wanted) == 0:
		return input, &Problem{"codes", "Give the discount a code."}
	case len(wanted) > maxCodes:
		return input, &Problem{"codes", "A discount can have up to 100 codes."}
	case slices.ContainsFunc(wanted, func(code string) bool { return utf8.RuneCountInString(code) > 100 }):
		return input, &Problem{"codes", "A code can have up to 100 characters."}
	}

	if input.Kind == models.DiscountFreeShipping {
		input.AppliesTo.V, input.HighestPrice, input.MostOff = nil, 0, 0
	}

	goods, err := catalog.CheckGoods(ctx, input.AppliesTo.V)
	if err != nil {
		return input, err
	}
	input.AppliesTo = db.NewJSON(goods)

	input.Title = cmp.Or(strings.TrimSpace(input.Title), wanted[0])

	saved, err := db.TransactionValue(ctx, func(ctx context.Context) (models.Discount, error) {
		discount := input

		if input.ID == 0 {
			discount.StoreID = store.From(ctx).ID
			if err := model.Create(ctx, &discount); err != nil {
				return discount, err
			}
		} else {
			var err error
			if discount, err = model.Query[models.Discount]().LockForUpdate().Find(ctx, input.ID); err != nil {
				return discount, err
			}

			err = model.Update(ctx, &discount, db.Values{
				"title": input.Title, "kind": input.Kind, "value": input.Value, "minimum_subtotal": input.MinimumSubtotal,
				"usage_limit": input.UsageLimit, "active": input.Active, "starts_at": input.StartsAt, "ends_at": input.EndsAt,
				"applies_to": input.AppliesTo, "highest_price": input.HighestPrice, "most_off": input.MostOff,
			})
			if err != nil {
				return discount, err
			}
		}

		return discount, saveCodes(ctx, discount.ID, wanted)
	})
	if db.IsUniqueViolation(err) {
		return saved, &Problem{"codes", "Another discount already has one of these codes. Stores can't share a code."}
	}

	return saved, err
}

func saveCodes(ctx context.Context, discountID int64, wanted []string) error {
	_, err := model.Query[models.DiscountCode]().WhereEq("discount_id", discountID).WhereNotIn("code", wanted).Delete(ctx)
	if err != nil {
		return err
	}

	known, err := model.Query[models.DiscountCode]().WhereEq("discount_id", discountID).Pluck[string](ctx, "code")
	if err != nil {
		return err
	}

	for _, code := range wanted {
		if slices.Contains(known, code) {
			continue
		}

		if err := model.Create(ctx, &models.DiscountCode{DiscountID: discountID, Code: code}); err != nil {
			return err
		}
	}

	return nil
}
