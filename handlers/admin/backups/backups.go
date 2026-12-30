// Package backups is where owners choose when backups are made and where copies go.
package backups

import (
	"errors"
	"log/slog"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/backups"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/updates"
)

const shown = 30

func Index(r *web.Request) *web.Response {
	props, err := Props(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Backups", props)
}

// Props has what the page shows, which is also a step of the setup.
func Props(r *web.Request) (inertia.Props, error) {
	server, err := updates.From(r).Server(r)
	if err != nil {
		return nil, err
	}

	plan, err := backups.Load(r)
	if err != nil {
		return nil, err
	}

	places, err := backups.Places(r)
	if err != nil {
		return nil, err
	}

	recent, err := backups.Recent(r, shown)
	if err != nil {
		return nil, err
	}

	state, err := backups.Look(r)

	return inertia.Props{
		"installed": server.Installed, "listens": server.Listens,
		"plan": plan, "places": places, "backups": recent, "state": state,
	}, err
}

// Store asks the server for a backup now.
func Store(r *web.Request) *web.Response {
	err := backups.Start(r)
	for _, expected := range []error{updates.ErrBusy, updates.ErrNoUpdater} {
		if errors.Is(err, expected) {
			return web.Invalid("backup", err.Error())
		}
	}
	if err == nil {
		slog.InfoContext(r, "An owner asked for a backup", "user", models.CurrentUser(r).ID)
	}

	return respond.Saved(r, err, "The server starts on it within a minute.")
}
