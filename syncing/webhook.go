package syncing

import (
	"io"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const maxNotification = 5 << 20

// notified only makes the next read happen sooner. What a notification says
// isn't used, so ones that are lost, repeated or out of order do no harm.
func notified(r *web.Request) *web.Response {
	c, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	client, err := Open(r, c)
	if err != nil {
		return web.Fail(err)
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxNotification))
	if err != nil {
		return web.Fail(err)
	}

	notifier, ok := client.(connector.Notifier)
	if !ok || !notifier.Genuine(r.Header, body) {
		return web.Abort(http.StatusUnauthorized)
	}

	if err := change(r, c.ID, db.Values{"due_at": date.Now(r)}); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
