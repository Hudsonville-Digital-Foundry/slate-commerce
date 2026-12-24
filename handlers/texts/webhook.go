// Package texts takes in what people text to the store.
package texts

import (
	"errors"
	"io"
	"net/http"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/texting"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
)

func StoreWebhook(r *web.Request) *web.Response {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	switch err := texts.Heard(r, r.PathValue("service"), r.URL.RawQuery, r.Header, body); {
	case errors.Is(err, texts.ErrNoService):
		return web.Abort(http.StatusNotFound)
	case errors.Is(err, texting.ErrInvalidWebhook):
		return web.Abort(http.StatusBadRequest)
	case err != nil:
		return web.Fail(err)
	}

	return web.NoContent()
}
