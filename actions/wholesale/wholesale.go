// Package wholesale changes business accounts and their price lists. What a
// buyer pays in the end is decided by the pricing package.
package wholesale

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	maxTiers = 20

	// MaxPaymentDays is the longest that an account can have to pay.
	MaxPaymentDays = 365
)

// Problem is something that staff have to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Item is what a price list says about one variant.
type Item struct {
	VariantID       int64          `json:"variant_id"`
	MinimumQuantity int64          `json:"minimum_quantity"`
	CaseQuantity    int64          `json:"case_quantity"`
	Prices          []pricing.Tier `json:"prices"`
}

// SaveProduct replaces everything that a price list says about a product. No
// items takes the product off the list.
func SaveProduct(ctx context.Context, listID, productID int64, items []Item) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.PriceList]().LockForUpdate().Find(ctx, listID); err != nil {
			return err
		}

		// Deleted variants count too, so that nothing stays behind for them...
		variants, err := model.Query[models.Variant]().WhereEq("product_id", productID).Get(ctx)
		if err != nil {
			return err
		}

		ids := make([]int64, len(variants))
		for i, v := range variants {
			ids[i] = v.ID
		}

		if _, err := model.Query[models.PriceListPrice]().WhereEq("price_list_id", listID).WhereIn("variant_id", ids).Delete(ctx); err != nil {
			return err
		}
		if _, err := model.Query[models.PriceListRule]().WhereEq("price_list_id", listID).WhereIn("variant_id", ids).Delete(ctx); err != nil {
			return err
		}

		// Only the list that this one is based on has rules now...
		terms, err := pricing.ForList(ctx, listID, ids)
		if err != nil {
			return err
		}

		seen := map[int64]bool{}
		for i, item := range items {
			field := fmt.Sprintf("items.%d", i)
			if !slices.Contains(ids, item.VariantID) || seen[item.VariantID] {
				return &Problem{field, "This variant isn't part of the product. Reload the page."}
			}
			seen[item.VariantID] = true

			if err := saveItem(ctx, listID, terms, item, field); err != nil {
				return err
			}
		}

		return nil
	})
}

func saveItem(ctx context.Context, listID int64, terms pricing.Terms, item Item, field string) error {
	minimum, inCase := max(item.MinimumQuantity, 1), max(item.CaseQuantity, 1)

	switch {
	case minimum > checkout.MaxQuantity || inCase > checkout.MaxQuantity:
		return &Problem{field, fmt.Sprintf("An order can have up to %d of a variant.", checkout.MaxQuantity)}
	case len(item.Prices) > maxTiers:
		return &Problem{field, fmt.Sprintf("A variant can have up to %d prices.", maxTiers)}
	}

	if usualMinimum, usualCase := terms.Quantities(item.VariantID); minimum != usualMinimum || inCase != usualCase {
		rule := models.PriceListRule{PriceListID: listID, VariantID: item.VariantID, MinimumQuantity: minimum, CaseQuantity: inCase}
		if err := model.Create(ctx, &rule); err != nil {
			return err
		}
	}

	tiers := slices.SortedFunc(slices.Values(item.Prices), func(a, b pricing.Tier) int { return cmp.Compare(a.Quantity, b.Quantity) })
	for i, tier := range tiers {
		switch {
		case tier.Quantity < 1 || tier.Price < 0:
			return &Problem{field, "Give each price an amount and a quantity of at least 1."}
		case i > 0 && tier.Quantity == tiers[i-1].Quantity:
			return &Problem{field, fmt.Sprintf("There are two prices for %d or more.", tier.Quantity)}
		}

		price := models.PriceListPrice{PriceListID: listID, VariantID: item.VariantID, Quantity: tier.Quantity, Price: tier.Price}
		if err := model.Create(ctx, &price); err != nil {
			return err
		}
	}

	return nil
}

// SaveList adds a price list, or changes the one with the same ID. What it is
// based on stays as it was when it was added.
func SaveList(ctx context.Context, list *models.PriceList) error {
	if list.ID == 0 && list.BasedOnID != nil {
		base, err := model.Find[models.PriceList](ctx, *list.BasedOnID)
		if err != nil {
			return err
		}

		if base.BasedOnID != nil {
			return &Problem{"based_on_id", base.Name + " is based on another list itself. Choose that one."}
		}
	}

	return models.Save(ctx, list.ID, list)
}

// OwnList gives an account a price list that starts out the same as the one it
// has, so that its prices can be changed without touching anyone else's.
func OwnList(ctx context.Context, companyID int64) (list models.PriceList, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		company, err := model.Query[models.Company]().LockForUpdate().Find(ctx, companyID)
		if err != nil {
			return err
		}

		list = models.PriceList{Name: company.Name}

		if company.PriceListID != nil {
			current, err := model.Find[models.PriceList](ctx, *company.PriceListID)
			if err != nil {
				return err
			}

			if current.BasedOnID != nil {
				return &Problem{"price_list_id", current.Name + " is based on another list itself. Change that list, or choose another one first."}
			}

			list.BasedOnID, list.MinimumOrder, list.AllowsDiscounts = &current.ID, current.MinimumOrder, current.AllowsDiscounts
		}

		if err := model.Create(ctx, &list); err != nil {
			return err
		}

		return model.Update(ctx, &company, db.Values{"price_list_id": list.ID})
	})

	return list, err
}

// DeleteList deletes a price list that no account uses.
func DeleteList(ctx context.Context, list models.PriceList) error {
	used, err := model.Query[models.Company]().WhereEq("price_list_id", list.ID).Exists(ctx)
	if err != nil {
		return err
	}

	if used {
		return &Problem{"price_list", "Some accounts still have this price list. Give them another one first."}
	}

	if used, err = model.Query[models.Store]().WhereEq("price_list_id", list.ID).Exists(ctx); err != nil {
		return err
	}

	if used {
		return &Problem{"price_list", "A store still has these prices. Give it another price list first."}
	}

	base, err := model.Query[models.PriceList]().WhereEq("based_on_id", list.ID).Exists(ctx)
	if err != nil {
		return err
	}

	if base {
		return &Problem{"price_list", "Another price list is based on this one. Delete that one first."}
	}

	return model.Delete(ctx, &list)
}

// AddPerson lets someone buy for a company. They sign in with this email
// address, and become a customer if they aren't one yet.
func AddPerson(ctx context.Context, company models.Company, email, firstName, lastName string) error {
	return addPerson(ctx, company, email, models.Address{FirstName: firstName, LastName: lastName})
}

func addPerson(ctx context.Context, company models.Company, email string, address models.Address) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		customer, err := checkout.Customer(ctx, checkout.NormalizeEmail(email), address)
		if err != nil {
			return err
		}

		if customer.CompanyID != nil && *customer.CompanyID == company.ID {
			return &Problem{"email", "This person buys for the account already."}
		}

		added, err := model.Query[models.Customer]().WhereEq("id", customer.ID).WhereNull("company_id").
			Update(ctx, db.Values{"company_id": company.ID})
		if err == nil && added == 0 {
			return &Problem{"email", "This person buys for another account. Remove them there first."}
		}

		return err
	})
}

// DeleteCompany deletes an account that never ordered. The people in it stay
// customers.
func DeleteCompany(ctx context.Context, company models.Company) error {
	ordered, err := model.Query[models.Order]().WhereEq("company_id", company.ID).Exists(ctx)
	if err != nil {
		return err
	}

	if ordered {
		return &Problem{"company", "This account has orders, so it can't be deleted. Remove its people instead."}
	}

	return model.Delete(ctx, &company)
}
