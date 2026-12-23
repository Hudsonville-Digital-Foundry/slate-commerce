package syncs

import (
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

func EditRules(r *web.Request) *web.Response {
	stored, err := model.Query[models.SyncRule]().Get(r)
	if err != nil {
		return web.Fail(err)
	}

	connections, err := model.Query[models.SyncConnection]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	rows, err := describe(r, connections...)
	if err != nil {
		return web.Fail(err)
	}

	rules := []syncing.Rule{}
	for _, field := range slices.Concat([]connector.Field{connector.Stock}, connector.VariantFields, connector.ProductFields) {
		rule := syncing.Rule{Field: field, Mode: models.SyncOff}

		for _, s := range stored {
			if s.Field == field {
				rule.Mode, rule.ConnectionID = s.Mode, s.SyncConnectionID
			}
		}

		rules = append(rules, rule)
	}

	return inertia.Render("Admin/Sync/Rules", inertia.Props{"rules": rules, "connections": rows})
}

type rulesForm struct {
	Rules []syncing.Rule `json:"rules"`
}

func UpdateRules(r *web.Request) *web.Response {
	f, err := r.JSON[rulesForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, syncing.SetRules(r, f.Rules), "Rules saved.")
}
