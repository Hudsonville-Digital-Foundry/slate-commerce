package customers

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type filters struct {
	Search string `json:"search"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	type query = *model.Builder[models.Customer]

	found, err := model.Query[models.Customer]().With("addresses").
		When(f.Search != "", func(q query) query {
			return q.WhereGroup(func(q query) query {
				return q.WhereContains("email", f.Search).
					OrWhereRaw("(first_name || ' ' || last_name) ilike ?", "%"+f.Search+"%")
			})
		}).
		OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Customers/Index", inertia.Props{"customers": found, "filters": f})
}

func Show(r *web.Request) *web.Response {
	customer, err := model.Query[models.Customer]().With("addresses").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	orders, err := model.Query[models.Order]().WhereEq("customer_id", customer.ID).OrderByDesc("placed_at").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	reviews, err := model.Query[models.Review]().With("product").WhereEq("customer_id", customer.ID).OrderByDesc("reviewed_at").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Customers/Show", inertia.Props{"customer": customer, "orders": orders, "reviews": reviews})
}

type form struct {
	Note string `json:"note"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Note, rule.Max(5000)))
}

func Update(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Update(r, &customer, map[string]any{"note": f.Note}), "Customer saved.")
}
