package syncs

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

// IndexComparison shows how often the other systems had something else than
// the rules say, and for how long.
func IndexComparison(r *web.Request) *web.Response {
	f, err := r.Query[syncing.ComparisonFilter]()
	if err != nil {
		return web.Fail(err)
	}

	hours, err := syncing.Compared(r, f)
	if err != nil {
		return web.Fail(err)
	}

	differences, err := syncing.Differences(r, f, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	connections, err := model.Query[models.SyncConnection]().WhereNe("connector", syncing.SlateConnector).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Sync/Comparison", inertia.Props{
		"hours": hours, "differences": differences.WithQueryString(), "connections": connections, "filters": f,
		"minutes": int(syncing.Prompt.Minutes()), "days": syncing.ComparedDays,
	})
}
