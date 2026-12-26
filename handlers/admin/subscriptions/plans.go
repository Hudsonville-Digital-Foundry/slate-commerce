package subscriptions

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/plans"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

func IndexPlans(r *web.Request) *web.Response {
	found, err := plans.All(r)
	if err != nil {
		return web.Fail(err)
	}

	products, err := plans.Products(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Subscriptions/Plans", inertia.Props{"plans": found, "products": products})
}

type planForm struct {
	Name       string `json:"name"`
	Unit       string `json:"unit"`
	Count      int    `json:"count"`
	PercentOff int64  `json:"percent_off"`
	Active     bool   `json:"active"`
}

func (f *planForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Max(100)))
}

func StorePlan(r *web.Request) *web.Response {
	return savePlan(r, models.SubscriptionPlan{}, "Plan added. Choose it on the products that you sell this way.")
}

func UpdatePlan(r *web.Request) *web.Response {
	plan, err := findPlan(r)
	if err != nil {
		return web.Fail(err)
	}

	return savePlan(r, plan, "Plan saved.")
}

func savePlan(r *web.Request, plan models.SubscriptionPlan, message string) *web.Response {
	f, err := r.Validate[planForm]()
	if err != nil {
		return web.Fail(err)
	}

	plan.Name, plan.Unit, plan.Count, plan.PercentOff, plan.Active = f.Name, f.Unit, f.Count, f.PercentOff, f.Active

	return respond.Saved(r, plans.Save(r, plan), message)
}

func DestroyPlan(r *web.Request) *web.Response {
	plan, err := findPlan(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, plans.Delete(r, plan), "Plan deleted. Subscriptions that have it go on.")
}

func findPlan(r *web.Request) (models.SubscriptionPlan, error) {
	return model.Query[models.SubscriptionPlan]().WhereNull("deleted_at").FromRoute(r)
}
