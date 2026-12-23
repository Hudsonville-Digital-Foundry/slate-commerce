package syncs

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type jobFilters struct {
	Connection int64  `json:"connection"`
	Status     string `json:"status"`
}

func IndexJobs(r *web.Request) *web.Response {
	f, err := r.Query[jobFilters]()
	if err != nil {
		return web.Fail(err)
	}

	jobs, err := model.Query[models.SyncJob]().
		WhereEqIf(f.Connection != 0, "sync_connection_id", f.Connection).
		WhereEqIf(f.Status != "", "status", f.Status).
		OrderByDesc("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	connections, err := model.Query[models.SyncConnection]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Sync/Jobs", inertia.Props{"jobs": jobs, "connections": connections, "filters": f})
}

func ShowJob(r *web.Request) *web.Response {
	job, err := model.FromRoute[models.SyncJob](r, "job")
	if err != nil {
		return web.Fail(err)
	}

	connection, err := model.Find[models.SyncConnection](r, job.SyncConnectionID)
	if err != nil {
		return web.Fail(err)
	}

	changes, err := model.Query[models.SyncChange]().WhereEq("sync_job_id", job.ID).With("product").OrderBy("id").Paginate(r, r.Page(100))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Sync/Job", inertia.Props{"job": job, "connection": connection, "changes": changes})
}
