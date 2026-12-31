// Package backupkeys is where owners get the key that opens encrypted backups.
package backupkeys

import (
	"log/slog"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/backups"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Show gives an owner the recovery key, to keep somewhere else.
func Show(r *web.Request) *web.Response {
	key, err := backups.Key(r)
	if err != nil {
		return web.Fail(err)
	}
	slog.InfoContext(r, "An owner looked at the recovery key of the backups", "user", models.CurrentUser(r).ID)

	return web.JSON(map[string]string{"key": key}).WithHeader("Cache-Control", "no-store")
}

// Update notes that an owner saved the recovery key.
func Update(r *web.Request) *web.Response {
	return respond.Saved(r, backups.KeepKey(r), "Good. With that key, you can open your copies even when this server is gone.")
}
