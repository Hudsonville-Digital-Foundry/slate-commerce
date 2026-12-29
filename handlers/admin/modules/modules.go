package modules

import (
	"net/http"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Row is a module with its switch and its settings.
type Row struct {
	module.Info
	Enabled bool `json:"enabled"`
	// Values leaves out secrets; Stored lists the ones that are filled in.
	Values module.Settings    `json:"values"`
	Stored []string           `json:"stored"`
	Issues []models.SyncIssue `json:"issues"`
}

func Index(r *web.Request) *web.Response {
	rows, err := Rows(r, func(module.Info) bool { return true })
	if err != nil {
		return web.Fail(err)
	}

	industry, known := module.FindIndustry(module.Industry(r.URL.Query().Get("industry")))
	if !known {
		industry = module.Industries[0]
	}

	return inertia.Render("Admin/Modules", inertia.Props{"modules": rows, "industries": module.Industries, "industry": industry.ID})
}

// Rows describes the modules that a page wants, without their secrets.
func Rows(r *web.Request, wanted func(module.Info) bool) ([]Row, error) {
	registry := module.From(r)
	rows := []Row{}

	for _, m := range registry.Modules() {
		info := m.Info().At(store.First(r).URL)

		// These are set up under Sync or Marketing...
		if registry.Connects(info.ID) || !wanted(info) {
			continue
		}

		enabled, err := module.Enabled(r, info.ID)
		if err != nil {
			return nil, err
		}

		values, err := registry.Load(r, info.ID)
		if err != nil {
			return nil, err
		}

		issues, err := model.Query[models.SyncIssue]().WhereEq("module", info.ID).OrderByDesc("updated_at").Limit(100).Get(r)
		if err != nil {
			return nil, err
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

		if len(info.Industries) == 0 {
			info.Industries = []module.Industry{module.Core}
		}

		rows = append(rows, Row{info, enabled, values, stored, issues})
	}

	return rows, nil
}

// StoreIndustry switches on what one kind of store has a use for.
func StoreIndustry(r *web.Request) *web.Response {
	industry, known := module.FindIndustry(module.Industry(r.PathValue("industry")))
	if !known || industry.ID == module.Core {
		return web.Abort(http.StatusNotFound)
	}

	switched, waiting, err := module.From(r).SwitchOnIndustry(r, industry.ID)

	var message []string
	if len(switched) > 0 {
		message = append(message, "Switched on "+List(switched)+".")
	}
	if len(waiting) > 0 {
		message = append(message, "To switch on "+List(waiting)+", fill in the settings first.")
	}
	if len(message) == 0 {
		message = append(message, "Everything here is on already.")
	}

	return respond.Saved(r, err, strings.Join(message, " "))
}

// List writes names as a sentence does.
func List(names []string) string {
	last := len(names) - 1

	switch last {
	case 0:
		return names[0]
	case 1:
		return names[0] + " and " + names[1]
	}

	return strings.Join(names[:last], ", ") + ", and " + names[last]
}

type form struct {
	Enabled bool            `json:"enabled"`
	Values  module.Settings `json:"values"`
}

func Update(r *web.Request) *web.Response {
	registry := module.From(r)
	id := r.PathValue("module")

	m, ok := registry.Find(id)
	if !ok || registry.Connects(id) {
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
