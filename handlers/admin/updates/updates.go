// Package updates lets owners install new versions of Slate.
package updates

import (
	"errors"
	"log/slog"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/updates"
)

func Show(r *web.Request) *web.Response {
	u := updates.From(r)

	newer, lookedAt, err := u.Newer(r)
	if err != nil {
		return web.Fail(err)
	}

	server, err := u.Server(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Updates", inertia.Props{
		"version": u.Version, "newer": newer, "closes": newer != nil && u.Closes(newer.Version),
		"looked_at": lookedAt, "server": server,
	})
}

type storeInput struct {
	Version string `json:"version"`
}

// Store starts an update.
func Store(r *web.Request) *web.Response {
	input, err := r.Validate[storeInput]()
	if err != nil {
		return web.Fail(err)
	}

	if err := updates.From(r).Install(r, input.Version); err != nil {
		return refuse(err)
	}
	slog.InfoContext(r, "An owner asked for an update", "version", input.Version, "user", models.CurrentUser(r).ID)

	return web.Redirect("/admin/updates")
}

type updateInput struct {
	Automatic bool `json:"automatic"`
}

// Update switches automatic updates on or off.
func Update(r *web.Request) *web.Response {
	input, err := r.Validate[updateInput]()
	if err != nil {
		return web.Fail(err)
	}

	if err := updates.From(r).Automatic(r, input.Automatic); err != nil {
		return refuse(err)
	}

	return respond.Saved(r, nil, "Saved. The server takes this over within a minute.")
}

// StoreLook looks for new versions now.
func StoreLook(r *web.Request) *web.Response {
	if err := updates.From(r).Look(r); err != nil {
		slog.WarnContext(r, "Slate couldn't look for new versions", "error", err)

		return web.Invalid("look", "Slate couldn't reach GitHub to look for new versions. Try again later.")
	}

	return web.Redirect("/admin/updates")
}

// ShowProgress is JSON, because an update can close the store for a while, and
// the page has to cope with the answers that it gets then.
func ShowProgress(r *web.Request) *web.Response {
	server, err := updates.From(r).Server(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"update": server.Update, "version": updates.From(r).Version})
}

func refuse(err error) *web.Response {
	for _, expected := range []error{updates.ErrBusy, updates.ErrNothing, updates.ErrNoUpdater} {
		if errors.Is(err, expected) {
			return web.Invalid("update", err.Error())
		}
	}

	return web.Fail(err)
}
