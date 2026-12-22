// Package integrations manages API keys and webhooks.
package integrations

import (
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/apikeys"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/webhooks"
)

type failure struct {
	models.OutboxDelivery
	Topic string `json:"topic"`
}

func Index(r *web.Request) *web.Response {
	keys, err := model.Query[models.APIKey]().OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	endpoints, err := model.Query[models.WebhookEndpoint]().OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	failures, err := db.Select[failure](r, `
		select d.*, e.topic from outbox_deliveries d join outbox_events e on e.id = d.outbox_event_id
		where d.status = 'failed' or d.status = 'pending' and d.attempts > 0
		order by d.updated_at desc limit 50`)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Integrations", inertia.Props{
		"keys": keys, "endpoints": endpoints, "failures": failures, "scopes": apikeys.Scopes, "topics": outbox.Topics,
	})
}

type keyForm struct {
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
}

func (f *keyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Scopes, rule.Required, rule.Each(rule.In(apikeys.Scopes...))),
	)
}

func StoreKey(r *web.Request) *web.Response {
	f, err := r.Validate[keyForm]()
	if err != nil {
		return web.Fail(err)
	}

	secret, err := apikeys.Create(r, f.Name, f.Scopes)
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "secret", secret)

	return respond.Saved(r, nil, "API key created. Copy it now, because it won't be shown again.")
}

func DestroyKey(r *web.Request) *web.Response {
	key, err := model.FromRoute[models.APIKey](r, "key")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &key), "API key deleted. It no longer works.")
}

type endpointForm struct {
	URL    string   `json:"url"`
	Topics []string `json:"topics"`
}

func (f *endpointForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.URL, rule.Required, rule.Max(2000)),
		rule.Field(&f.Topics, rule.Required, rule.Each(rule.In(outbox.Topics...))),
	)
}

func StoreEndpoint(r *web.Request) *web.Response {
	f, err := r.Validate[endpointForm]()
	if err != nil {
		return web.Fail(err)
	}

	if err := webhooks.CheckURL(f.URL); err != nil {
		return web.Invalid("url", err.Error())
	}

	secret := webhooks.NewSecret()
	endpoint := models.WebhookEndpoint{
		URL: f.URL, Secret: crypt.NewEncrypted(secret), Topics: db.NewJSON(f.Topics), Active: true,
	}
	if err := model.Create(r, &endpoint); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "secret", secret)

	return respond.Saved(r, nil, "Webhook created. Copy its signing secret now, because it won't be shown again.")
}

func DestroyEndpoint(r *web.Request) *web.Response {
	endpoint, err := model.FromRoute[models.WebhookEndpoint](r, "endpoint")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &endpoint), "Webhook deleted.")
}

// Retry sends a failed event again soon.
func Retry(r *web.Request) *web.Response {
	delivery, err := model.FromRoute[models.OutboxDelivery](r, "delivery")
	if err != nil {
		return web.Fail(err)
	}

	if delivery.Status == "delivered" {
		return respond.Saved(r, nil, "This event has already been delivered.")
	}

	err = model.Update(r, &delivery, db.Values{"status": "pending", "attempts": 0, "next_attempt_at": date.Now(r)})

	return respond.Saved(r, err, "Slate will try again in a moment.")
}
