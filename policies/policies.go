// Package policies says what each role may do. Owners may do everything,
// managers run the store, and fulfillment staff send orders and count stock.
package policies

import (
	"context"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

// ManageStore covers products, prices, discounts, customers, refunds and
// store settings.
func ManageStore() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(user.Role == models.RoleOwner || user.Role == models.RoleManager)
	}
}

// ManageInstallation covers what could take over the store: staff, modules,
// API keys, webhooks and the hosted site.
func ManageInstallation() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(user.Role == models.RoleOwner)
	}
}

// Require only lets staff with an ability through to a group of routes.
func Require(ability auth.Ability[models.User]) web.Middleware {
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		if err := auth.Authorize(r, ability); err != nil {
			return web.Fail(err)
		}

		return next(r)
	})
}

// WhileOn hides a group of routes while a module is switched off.
func WhileOn(id string) web.Middleware {
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		on, err := module.Enabled(r, id)
		if err != nil {
			return web.Fail(err)
		}

		if !on {
			return web.Abort(http.StatusNotFound)
		}

		return next(r)
	})
}
