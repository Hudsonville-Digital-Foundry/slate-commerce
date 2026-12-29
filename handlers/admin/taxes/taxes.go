// Package taxes covers what tax a store adds, and whether its prices include it.
package taxes

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func Edit(r *web.Request) *web.Response {
	props, err := Props(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Settings/Taxes", props)
}

// Props are the tax rates, and how the store that staff are working on uses them.
func Props(ctx context.Context) (inertia.Props, error) {
	rates, err := model.Query[models.TaxRate]().OrderBy("country").OrderBy("region").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	_, service, err := module.From(ctx).Tax(ctx)
	if err != nil {
		return nil, err
	}

	included, err := store.PricesIncludeTax(store.Managing(ctx))
	if err != nil {
		return nil, err
	}

	return inertia.Props{"prices_include_tax": included, "tax_rates": rates, "tax_service": service.Name}, nil
}

type form struct {
	PricesIncludeTax bool `json:"prices_include_tax"`
}

// Update says whether the prices of a store have the tax in them.
func Update(r *web.Request) *web.Response {
	f, err := r.Bind[form]()
	if err != nil {
		return web.Fail(err)
	}

	settings, err := store.StorefrontSettings(store.Managing(r))
	if err != nil {
		return web.Fail(err)
	}

	settings.PricesIncludeTax = f.PricesIncludeTax

	return respond.Saved(r, models.Save(r, settings.ID, &settings), "Saved.")
}
