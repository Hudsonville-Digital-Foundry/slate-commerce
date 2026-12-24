package customers

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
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
	customer, err := model.Query[models.Customer]().With("addresses", "company").FromRoute(r)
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

	suppression := ""
	if customer.Email != nil {
		if suppression, err = marketing.Suppression(r, *customer.Email); err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("Admin/Customers/Show", inertia.Props{"customer": customer, "orders": orders, "reviews": reviews, "suppression": suppression})
}

type subscriptionForm struct {
	Subscribed bool `json:"subscribed"`
}

// UpdateSubscription is for customers who asked staff to add or remove them.
func UpdateSubscription(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Bind[subscriptionForm]()
	if err != nil {
		return web.Fail(err)
	}

	if customer.Email == nil {
		return web.Invalid("subscribed", "This customer has no email address.")
	}

	if f.Subscribed {
		suppression, err := marketing.Suppression(r, *customer.Email)
		if err != nil {
			return web.Fail(err)
		}
		if suppression == models.SuppressedComplained {
			return web.Invalid("subscribed", "This customer marked an email as spam, so Slate doesn't write to them anymore.")
		}

		return respond.Saved(r, marketing.Subscribe(r, *customer.Email, marketing.SourceStaff, ""), "Customer subscribed.")
	}

	return respond.Saved(r, marketing.Unsubscribe(r, *customer.Email, marketing.SourceStaff), "Customer unsubscribed.")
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
