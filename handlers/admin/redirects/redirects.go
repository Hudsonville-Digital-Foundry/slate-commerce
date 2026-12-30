package redirects

import (
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/redirects"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type filters struct {
	Search string `json:"search"`
	// ID finds one of them, or everything when it is 0.
	ID int64 `json:"id,omitzero"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	type query = *model.Builder[models.Redirect]

	found, err := model.Query[models.Redirect]().WhereEq("store_id", store.Managed(r).ID).
		When(f.ID != 0, func(q query) query { return q.WhereEq("id", f.ID) }).
		When(f.Search != "", func(q query) query {
			return q.WhereGroup(func(q query) query {
				return q.WhereContains("path", f.Search).OrWhereRaw("strpos(lower(target), lower(?)) > 0", f.Search)
			})
		}).
		OrderByDesc("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	for i, redirect := range found.Items() {
		found.Items()[i].Path = redirects.From(redirect)
	}

	return inertia.Render("Admin/Redirects", inertia.Props{"redirects": found, "filters": f, "usual": redirects.Usual})
}

type form struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func Store(r *web.Request) *web.Response { return save(r, models.Redirect{}) }

func Update(r *web.Request) *web.Response {
	redirect, err := model.FromRoute[models.Redirect](r)
	if err != nil {
		return web.Fail(err)
	}

	return save(r, redirect)
}

func save(r *web.Request, redirect models.Redirect) *web.Response {
	f, err := r.Bind[form]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, redirects.Save(store.Managing(r), &redirect, redirects.Rule{From: f.From, To: f.To}), "Redirect saved.")
}

func Destroy(r *web.Request) *web.Response {
	redirect, err := model.FromRoute[models.Redirect](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &redirect), "Redirect deleted.")
}

type usualForm struct {
	Platform string `json:"platform"`
}

func (f *usualForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Platform, rule.Required, rule.In("shopify", "woocommerce")))
}

// StoreUsual adds the rules that fit most stores on another platform.
func StoreUsual(r *web.Request) *web.Response {
	f, err := r.Validate[usualForm]()
	if err != nil {
		return web.Fail(err)
	}

	added, err := redirects.AddUsual(store.Managing(r), f.Platform)

	message := "These redirects were already there."
	if added > 0 {
		message = "Added " + strconv.Itoa(added) + " redirects. Try a few of your old addresses."
	}

	return respond.Saved(r, err, message)
}
