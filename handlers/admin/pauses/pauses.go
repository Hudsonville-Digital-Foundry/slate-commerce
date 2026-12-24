// Package pauses lets the owner switch on a copy of the store.
package pauses

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
)

func Show(r *web.Request) *web.Response {
	if !pause.On(r) {
		return web.Redirect("/admin")
	}

	work, err := monitor.From(r).Work(r)
	if err != nil {
		return web.Fail(err)
	}

	waiting := []monitor.WorkCounts{}
	for _, kind := range work {
		if kind.Waiting > 0 {
			waiting = append(waiting, kind)
		}
	}

	return inertia.Render("Admin/Pause", inertia.Props{"backup_from": pause.BackupFrom(r), "waiting": waiting})
}

func Destroy(r *web.Request) *web.Response {
	return respond.Moved(r, pause.End(r), "/admin", "Everything is on. Slate is catching up with what was waiting.")
}
