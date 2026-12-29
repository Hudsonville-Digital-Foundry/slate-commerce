// Package whatsnew shows staff what changed in Slate.
package whatsnew

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/whatsnew"
)

func Index(r *web.Request) *web.Response {
	releases, err := whatsnew.All(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/WhatsNew", inertia.Props{"releases": releases, "version": whatsnew.Current(r)})
}

type updateInput struct {
	Version string `json:"version"`
}

// Update remembers which news someone closed.
func Update(r *web.Request) *web.Response {
	input, err := r.Validate[updateInput]()
	if err != nil {
		return web.Fail(err)
	}

	if err := whatsnew.Seen(r, models.CurrentUser(r), input.Version); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
