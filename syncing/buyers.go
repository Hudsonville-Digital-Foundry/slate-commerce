package syncing

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// ForgetBuyer removes what identifies a buyer from the orders that were copied
// from one kind of system. What was sold, and for how much, stays.
func ForgetBuyer(ctx context.Context, connectorID string, names []string) error {
	lowered := make([]string, len(names))
	for i, name := range names {
		lowered[i] = strings.ToLower(name)
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		orders, err := model.Query[models.Order]().WhereEq("source", connectorID).WhereNe("external_buyer", "").
			WhereRaw("lower(external_buyer) = any(?)", lowered).LockForUpdate().Get(ctx)
		if err != nil {
			return err
		}

		for _, order := range orders {
			customerID := order.CustomerID

			// The note can hold what the buyer wrote...
			if err := model.Update(ctx, &order, db.Values{
				"email": "", "external_buyer": "", "note": "", "customer_id": nil, "shipping_address": db.NewJSON(models.Address{}), "billing_address": nil,
			}); err != nil {
				return err
			}

			if customerID == nil {
				continue
			}

			// Whoever also bought elsewhere, has an account, or buys for a business stays a customer...
			if _, err := model.Query[models.Customer]().WhereEq("id", *customerID).WhereEq("accepts_marketing", false).WhereNull("signed_in_at").WhereNull("company_id").
				WhereRaw("not exists (select 1 from marketing_subscriptions s where s.customer_id = customers.id)").
				WhereRaw("not exists (select 1 from orders o where o.customer_id = customers.id)").Delete(ctx); err != nil {
				return err
			}
		}

		return nil
	})
}
