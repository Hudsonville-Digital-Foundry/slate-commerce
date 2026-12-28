// Package previews leads staff from the admin to the shop's own pages.
package previews

import (
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Show opens a product's page in the shop. While shoppers can't see the product,
// the address has a token that lets the shop show it anyway.
func Show(r *web.Request) *web.Response {
	product, err := models.Kept[models.Product]().With("stores").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	shop, err := shopOf(r, product)
	if err != nil {
		return web.Fail(err)
	}
	ctx := store.With(r.Context(), shop)

	address, err := marketing.ProductURL(ctx, product)
	if err != nil {
		return web.Fail(err)
	}

	onSale, err := models.OnSale(shop.ID).WhereEq("id", product.ID).Exists(ctx)
	if err != nil {
		return web.Fail(err)
	}

	if !onSale {
		token, err := catalog.PreviewToken(ctx, product)
		if err != nil {
			return web.Fail(err)
		}

		separator := "?"
		if strings.Contains(address, "?") {
			separator = "&"
		}
		address += separator + "slate_preview=" + url.QueryEscape(token)
	}

	return web.Redirect(address).WithHeader("Cache-Control", "no-store")
}

// shopOf picks the store that staff are working on, unless only another one of
// theirs sells the product.
func shopOf(r *web.Request, product models.Product) (*store.Store, error) {
	managed, sellers := store.Managed(r), product.SoldBy()
	if slices.Contains(sellers, managed.ID) {
		return managed, nil
	}

	theirs, err := store.Theirs(r)
	if at := slices.IndexFunc(theirs, func(s *store.Store) bool { return slices.Contains(sellers, s.ID) }); at >= 0 {
		return theirs[at], err
	}

	return managed, err
}
