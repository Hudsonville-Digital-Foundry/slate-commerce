// Package stores is where owners add stores and change their settings.
package stores

import (
	"context"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/stores"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func Index(r *web.Request) *web.Response {
	rows, err := model.Query[models.Store]().WhereNe("id", models.FirstStore).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	lists, err := model.Query[models.PriceList]().OrderBy("name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	first, err := First(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Stores", inertia.Props{"first": first, "others": rows, "price_lists": lists})
}

// First is what the form for the first store shows.
func First(ctx context.Context) (map[string]any, error) {
	saved, err := model.Find[models.Store](ctx, models.FirstStore)
	if err != nil {
		return nil, err
	}

	first := store.First(ctx)
	siteURL := first.SiteURL
	if siteURL == first.URL {
		siteURL = ""
	}

	return map[string]any{
		"id": first.ID, "name": first.Name, "url": first.URL, "site_url": siteURL, "reply_to": saved.ReplyTo, "in_env": saved.Name == "",
	}, nil
}

type form struct{ stores.Details }

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.URL, rule.Required, rule.Max(255)),
		rule.Field(&f.SiteURL, rule.Max(255)),
		rule.Field(&f.Email, rule.Email, rule.Max(255)),
		rule.Field(&f.ReplyTo, rule.Email, rule.Max(255)),
	)
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	saved, err := stores.Save(r, models.Store{}, f.Details)

	return respond.Moved(r, err, "/admin/stores?store="+strconv.FormatInt(saved.ID, 10), saved.Name+" is added, and you're working on it now.")
}

type firstForm struct{ stores.FirstDetails }

func (f *firstForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.SiteURL, rule.Max(255)),
		rule.Field(&f.ReplyTo, rule.Email, rule.Max(255)),
	)
}

func Update(r *web.Request) *web.Response {
	row, err := model.FromRoute[models.Store](r)
	if err != nil {
		return web.Fail(err)
	}

	if row.ID == models.FirstStore {
		f, err := r.Validate[firstForm]()
		if err != nil {
			return web.Fail(err)
		}

		return respond.Saved(r, stores.SaveFirst(r, f.FirstDetails), "Store saved.")
	}

	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	_, err = stores.Save(r, row, f.Details)

	return respond.Saved(r, err, "Store saved.")
}

func Destroy(r *web.Request) *web.Response {
	row, err := model.FromRoute[models.Store](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, stores.Delete(r, row), "/admin/stores?store=1", "Store deleted.")
}
