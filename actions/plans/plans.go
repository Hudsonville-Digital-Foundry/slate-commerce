// Package plans keeps the ways to subscribe to products.
package plans

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
)

// Module is the ID of the module that switches subscriptions on.
const Module = "subscriptions"

// Units are what an interval can be counted in.
var Units = []string{"day", "week", "month", "year"}

// There has to be something left to pay for.
const mostOff = 9900

// Problem is something that staff have to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Save adds a plan, or changes the one with the same ID. Subscriptions keep
// the interval and the price that they started with.
func Save(ctx context.Context, plan models.SubscriptionPlan) error {
	plan.Name = strings.TrimSpace(plan.Name)

	switch {
	case plan.Name == "":
		return &Problem{"name", "Give the plan a name, such as Every month."}
	case !slices.Contains(Units, plan.Unit):
		return &Problem{"unit", "Choose days, weeks, months, or years."}
	case plan.Count < 1 || plan.Count > 365:
		return &Problem{"count", "Enter a number from 1 to 365."}
	case plan.PercentOff < 0 || plan.PercentOff > mostOff:
		return &Problem{"percent_off", "Enter a discount from 0 to 99 percent."}
	}

	return models.Save(ctx, plan.ID, &plan)
}

// Delete takes a plan away. Subscriptions that have it go on.
func Delete(ctx context.Context, plan models.SubscriptionPlan) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "delete from product_subscription_plan where subscription_plan_id = ?", plan.ID); err != nil {
			return err
		}

		return model.Update(ctx, &plan, db.Values{"active": false, "deleted_at": date.Now(ctx)})
	})
}

// All lists the plans that weren't deleted.
func All(ctx context.Context) ([]models.SubscriptionPlan, error) {
	return model.Query[models.SubscriptionPlan]().WhereNull("deleted_at").OrderBy("id").Get(ctx)
}

// Offers are the plans that shoppers can choose now, by product ID.
type Offers map[int64][]models.SubscriptionPlan

// For finds the plans of some products. There are none while the module is off.
func For(ctx context.Context, productIDs []int64) (Offers, error) {
	offers := Offers{}

	if on, err := module.Enabled(ctx, Module); err != nil || !on || len(productIDs) == 0 {
		return offers, err
	}

	products, err := model.Query[models.Product]().With("plans").WhereIn("id", productIDs).Get(ctx)

	for _, product := range products {
		for _, plan := range product.Plans {
			if plan.Active {
				offers[product.ID] = append(offers[product.ID], plan)
			}
		}
		slices.SortFunc(offers[product.ID], func(a, b models.SubscriptionPlan) int { return int(a.ID - b.ID) })
	}

	return offers, err
}

// Find returns the plan that a shopper chose for a product, or nil.
func (o Offers) Find(productID, planID int64) *models.SubscriptionPlan {
	at := slices.IndexFunc(o[productID], func(p models.SubscriptionPlan) bool { return p.ID == planID })
	if at < 0 {
		return nil
	}

	return &o[productID][at]
}

// Only reports whether shoppers can't buy a product just once. A product that
// has no plans is sold as usual.
func (o Offers) Only(product models.Product) bool {
	return product.SubscriptionOnly && len(o[product.ID]) > 0
}

// SoldOnce narrows a list of products to those that shoppers can buy without a
// plan. It follows the same rule as Only.
func SoldOnce(ctx context.Context, products *model.Builder[models.Product]) (*model.Builder[models.Product], error) {
	if on, err := module.Enabled(ctx, Module); err != nil || !on {
		return products, err
	}

	return products.WhereRaw(`not (products.subscription_only and exists (select 1 from product_subscription_plan l
		join subscription_plans s on s.id = l.subscription_plan_id where l.product_id = products.id and s.active))`), nil
}

// Price is what someone with a plan pays instead of a price.
func Price(plan models.SubscriptionPlan, price int64) int64 {
	return price - money.MulDiv(price, plan.PercentOff, 10_000)
}

// Products counts the products that have each plan.
func Products(ctx context.Context) (map[int64]int64, error) {
	type count struct{ ID, Products int64 }

	counts, err := db.Select[count](ctx, `select l.subscription_plan_id as id, count(*) as products from product_subscription_plan l
		join products p on p.id = l.product_id where p.deleted_at is null group by l.subscription_plan_id`)

	products := map[int64]int64{}
	for _, c := range counts {
		products[c.ID] = c.Products
	}

	return products, err
}
