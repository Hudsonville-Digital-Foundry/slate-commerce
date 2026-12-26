package syncs

import (
	"encoding/json"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

// EditRules shows the rules. With a draft, the advice is about what would be
// saved.
func EditRules(r *web.Request) *web.Response {
	rules, err := syncing.Rules(r)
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

	var draft []syncing.Rule
	if text := r.URL.Query().Get("draft"); text != "" {
		if err := json.Unmarshal([]byte(text), &draft); err != nil {
			return web.Abort(http.StatusBadRequest)
		}
	}

	advice, err := syncing.Advise(r, draft)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Sync/Rules", inertia.Props{"rules": rules, "connections": rows, "advice": advice})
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
