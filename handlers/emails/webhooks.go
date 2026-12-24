package emails

import (
	"errors"
	"io"
	"net/http"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
)

// StoreWebhook takes in what the mail provider tells about emails that
// didn't arrive.
func StoreWebhook(r *web.Request) *web.Response {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	switch err := marketing.Heard(r, r.Header, body); {
	case errors.Is(err, marketing.ErrNoWebhooks):
		return web.Abort(http.StatusNotFound)
	case errors.Is(err, marketing.ErrInvalidWebhook):
		return web.Abort(http.StatusBadRequest)
	case err != nil:
		return web.Fail(err)
	}

	return web.NoContent()
}
