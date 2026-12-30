// Package account holds the page where customers see everything of theirs. It
// is there for stores whose site has no such page, and gets what it shows from
// the storefront API, like any site.
package account

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	pages "github.com/hudsonville-digital-foundry/slate-commerce/handlers/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/regions"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func Show(r *web.Request) *web.Response {
	countries, err := pages.Countries(r)
	if err != nil {
		return web.Fail(err)
	}

	shop := store.From(r)

	return inertia.Render("Account/Show", inertia.Props{
		"countries": countries, "regions": regions.ByCountry,
		"store": map[string]string{"name": shop.Name, "url": shop.SiteURL},
	}).WithHeader("X-Robots-Tag", "noindex")
}
