// Package policies guards routes by what staff may do and by the modules that are
// switched on.
package policies

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

// Require only lets staff with every one of the permissions through.
func Require(permissions ...access.Permission) web.Middleware {
	return allow(func(a *access.Access) bool { return a.Can(permissions...) })
}

// RequireAny only lets staff with at least one of the permissions through.
func RequireAny(permissions ...access.Permission) web.Middleware {
	return allow(func(a *access.Access) bool { return a.CanAny(permissions...) })
}

func allow(may func(*access.Access) bool) web.Middleware {
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		if err := auth.Allow(may(access.From(r))); err != nil {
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
