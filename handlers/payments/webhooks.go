// Package payments receives webhooks from payment providers.
package payments

import (
	"errors"
	"io"
	"net/http"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
)

func Webhook(r *web.Request) *web.Response {
	id := r.PathValue("provider")

	provider, ok := module.From(r).Payment(id)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	ref, err := provider.ParseWebhook(r, r.Header, body)
	if errors.Is(err, payment.ErrInvalidWebhook) {
		return web.Abort(http.StatusBadRequest)
	}
	if err != nil {
		return web.Fail(err)
	}

	if ref != "" {
		if err := checkout.SettleRef(r, id, ref); err != nil {
			return web.Fail(err)
		}
	}

	return web.NoContent()
}
