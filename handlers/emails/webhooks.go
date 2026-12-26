package emails

import (
	"errors"
	"io"
	"net/http"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/mailers"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
)

// StoreResendWebhook takes in what Resend tells about emails that didn't
// arrive.
func StoreResendWebhook(r *web.Request) *web.Response { return hear(r, mailers.Resend) }

// StoreSendGridWebhook is the same for SendGrid.
func StoreSendGridWebhook(r *web.Request) *web.Response { return hear(r, mailers.SendGrid) }

func hear(r *web.Request, service string) *web.Response {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	switch err := marketing.Heard(r, service, r.Header, body); {
	case errors.Is(err, marketing.ErrNoWebhooks):
		return web.Abort(http.StatusNotFound)
	case errors.Is(err, marketing.ErrInvalidWebhook):
		return web.Abort(http.StatusBadRequest)
	case err != nil:
		return web.Fail(err)
	}

	return web.NoContent()
}
