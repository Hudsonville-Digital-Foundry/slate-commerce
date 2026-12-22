// Package respond holds the answers that admin forms share.
package respond

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
)

// Saved goes back to the form with a message, or shows what went wrong.
func Saved(r *web.Request, err error, message string) *web.Response {
	if err != nil {
		return problems.Fail(err)
	}

	inertia.Flash(r, "success", message)

	return web.Back()
}

// Moved goes to another page with a message, or shows what went wrong.
func Moved(r *web.Request, err error, to, message string) *web.Response {
	if err != nil {
		return problems.Fail(err)
	}

	inertia.Flash(r, "success", message)

	return web.Redirect(to)
}
