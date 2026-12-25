package accounts

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const maxAddresses = 50

// Addresses returns a customer's address book with the default one first.
func Addresses(ctx context.Context, customerID int64) ([]models.CustomerAddress, error) {
	return model.Query[models.CustomerAddress]().WhereEq("customer_id", customerID).OrderByDesc("is_default").OrderBy("id").Get(ctx)
}

// SaveAddress adds an address to a customer's address book, or changes one when
// id isn't zero. The first one is always the default.
func SaveAddress(ctx context.Context, customerID, id int64, a models.Address, isDefault bool) error {
	return changeAddresses(ctx, customerID, func(ctx context.Context, book []models.CustomerAddress) error {
		address := models.CustomerAddress{CustomerID: customerID}

		if id != 0 {
			var err error
			if address, err = model.Query[models.CustomerAddress]().WhereEq("customer_id", customerID).Find(ctx, id); err != nil {
				return err
			}
		} else if len(book) >= maxAddresses {
			return &Problem{"address1", "Your address book is full. Delete an address first."}
		}

		address.FirstName, address.LastName, address.Company, address.Phone = a.FirstName, a.LastName, a.Company, a.Phone
		address.Address1, address.Address2, address.City = a.Address1, a.Address2, a.City
		address.Region, address.PostalCode, address.Country = a.Region, a.PostalCode, a.Country

		if isDefault && !address.IsDefault {
			_, err := model.Query[models.CustomerAddress]().WhereEq("customer_id", customerID).WhereEq("is_default", true).
				Update(ctx, db.Values{"is_default": false})
			if err != nil {
				return err
			}
		}
		address.IsDefault = address.IsDefault || isDefault || len(book) == 0

		return models.Save(ctx, address.ID, &address)
	})
}

// DeleteAddress takes an address out of a customer's address book. Another one
// takes its place when it was the default.
func DeleteAddress(ctx context.Context, customerID, id int64) error {
	return changeAddresses(ctx, customerID, func(ctx context.Context, book []models.CustomerAddress) error {
		address, err := model.Query[models.CustomerAddress]().WhereEq("customer_id", customerID).Find(ctx, id)
		if err != nil {
			return err
		}

		if err := model.Delete(ctx, &address); err != nil || !address.IsDefault {
			return err
		}

		for _, other := range book {
			if other.ID != id {
				return model.Update(ctx, &other, db.Values{"is_default": true})
			}
		}

		return nil
	})
}

// changeAddresses makes changes to one address book wait for each other.
func changeAddresses(ctx context.Context, customerID int64, change func(context.Context, []models.CustomerAddress) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.Customer]().LockForUpdate().Find(ctx, customerID); err != nil {
			return err
		}

		book, err := Addresses(ctx, customerID)
		if err != nil {
			return err
		}

		return change(ctx, book)
	})
}
