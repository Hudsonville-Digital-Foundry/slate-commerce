// Package whatsnew shows staff what changed in Slate.
package whatsnew

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/whatsnew"
)

func Index(r *web.Request) *web.Response {
	releases, err := whatsnew.All(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/WhatsNew", inertia.Props{"releases": releases, "version": whatsnew.Current(r)})
}
