package modules

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

type row struct {
	module.Info
	Enabled bool `json:"enabled"`
	// Values leaves out secrets; Stored lists the ones that are filled in.
	Values module.Settings    `json:"values"`
	Stored []string           `json:"stored"`
	Issues []models.SyncIssue `json:"issues"`
}

func Index(r *web.Request) *web.Response {
	registry := module.From(r)
	rows := []row{}

	for _, m := range registry.Modules() {
		info := m.Info()

		// These are set up under Sync, once for each account...
		if _, _, connects := registry.Connector(info.ID); connects {
			continue
		}

		enabled, err := module.Enabled(r, info.ID)
		if err != nil {
			return web.Fail(err)
		}

		values, err := registry.Load(r, info.ID)
		if err != nil {
			return web.Fail(err)
		}

		issues, err := model.Query[models.SyncIssue]().WhereEq("module", info.ID).OrderByDesc("updated_at").Limit(100).Get(r)
		if err != nil {
			return web.Fail(err)
		}

		stored := []string{}
		for _, field := range info.Settings {
			if field.Kind == module.Secret {
				if values[field.Key] != "" {
					stored = append(stored, field.Key)
				}
				delete(values, field.Key)
			}
		}

		rows = append(rows, row{info, enabled, values, stored, issues})
	}

	return inertia.Render("Admin/Modules", inertia.Props{"modules": rows})
}

type form struct {
	Enabled bool            `json:"enabled"`
	Values  module.Settings `json:"values"`
}

func Update(r *web.Request) *web.Response {
	registry := module.From(r)
	id := r.PathValue("module")

	m, ok := registry.Find(id)
	if _, _, connects := registry.Connector(id); !ok || connects {
		return web.Abort(http.StatusNotFound)
	}

	f, err := r.JSON[form]()
	if err != nil {
		return web.Fail(err)
	}

	message := m.Info().Name + " is off."
	if f.Enabled {
		message = m.Info().Name + " is on."
	}

	return respond.Saved(r, registry.Configure(r, id, f.Enabled, f.Values), message)
}
