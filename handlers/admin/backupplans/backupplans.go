// Package backupplans is where owners choose when backups are made.
package backupplans

import (
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/backups"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
)

// Update changes when backups are made, and how many stay on the server.
func Update(r *web.Request) *web.Response {
	plan, err := r.Validate[backups.Plan]()
	if err != nil {
		return web.Fail(err)
	}

	message := "Saved. Slate doesn't make backups by itself anymore."
	if plan.Enabled {
		message = "Saved. Slate makes your backups from now on."
	}

	return respond.Saved(r, backups.Save(r, plan), message)
}
