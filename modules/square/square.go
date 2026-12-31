// Package square keeps a store in step with Square Point of Sale. Slate owns
// the products, both sides share the stock, and sales made in person show up
// next to online orders.
package square

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"time"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	id = "square"

	// The kinds of links this module keeps.
	itemLink      = "item"
	variationLink = "variation"
	locationLink  = "location"
	saleKeyPrefix = "square:"
	ownReference  = "slate:"
	webhookPath   = "/webhooks/square"
)

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          id,
		Name:        "Square",
		Description: "Shares products and stock with Square Point of Sale, and lists sales made in person next to online orders.",
		Settings: []module.Setting{
			{Key: "access_token", Label: "Access token", Kind: module.Secret, Required: true, Help: "From your application in the Square Developer Console."},
			{Key: "environment", Label: "Environment", Kind: module.Select, Options: []string{"sandbox", "production"}, Default: "sandbox"},
			{Key: "first_counts", Label: "Whose stock counts are right today?", Kind: module.Select, Options: []string{"square", "slate"}, Default: "square", Help: "Used once, when the two are first connected. After that, both sides follow each other."},
			{Key: "webhook_key", Label: "Webhook signature key", Kind: module.Secret, Help: "Optional. Subscribe to inventory.count.updated, order.updated, and refund.created at the notification URL below to see changes within seconds. Without it, Slate checks every two minutes.", Address: &module.Address{Label: "Notification URL", URL: "/api/webhooks/square"}},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.OrderSource()
	app.Subscribe(handle, outbox.ProductCreated, outbox.ProductUpdated, outbox.ProductDeleted, outbox.InventoryChanged)
	app.Every(2*time.Minute, "sync", Sync)
	app.Every(time.Hour, "reconcile", Reconcile)
	app.API(func(route *routing.Router) { route.Post(webhookPath, webhook) })

	return nil
}

func (Module) Check(ctx context.Context, settings module.Settings) error {
	c := newClient(settings)

	locations, err := c.locations(ctx)
	if err != nil {
		return &module.Problem{Key: "access_token", Message: "Square didn't accept these settings: " + err.Error()}
	}

	if len(locations) == 0 {
		return &module.Problem{Key: "access_token", Message: "This Square account has no active locations."}
	}

	for _, location := range locations {
		if currency := store.First(ctx).Currency; location.Currency != currency {
			return &module.Problem{Key: "access_token", Message: "Square sells in " + location.Currency + ", but this store sells in " + currency + "."}
		}
	}

	return nil
}

// Sync does everything that Square doesn't have to be asked twice for: it
// connects the two systems the first time, then pulls stock and sales.
func Sync(ctx context.Context) error {
	c, err := connect(ctx)
	if err != nil {
		return err
	}

	linked, err := c.linkLocations(ctx)
	if err != nil {
		return err
	}

	connected, err := module.State(ctx, id, "connected_at")
	if err != nil {
		return err
	}

	if connected == "" {
		if err := c.connectCatalog(ctx, linked); err != nil {
			return err
		}
	}

	if err := c.pullStock(ctx, linked); err != nil {
		return err
	}

	return c.pullSales(ctx, linked)
}

// webhook only makes the next sync happen sooner. What it says isn't used,
// so events that are lost, repeated or out of order do no harm.
func webhook(r *web.Request) *web.Response {
	settings, err := module.Load(r, id)
	if err != nil {
		return web.Fail(err)
	}

	enabled, err := module.Enabled(r, id)
	if err != nil {
		return web.Fail(err)
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	address := store.First(r).URL + "/api" + webhookPath
	if !enabled || !signed(settings["webhook_key"], address, body, r.Header.Get("X-Square-Hmacsha256-Signature")) {
		return web.Abort(http.StatusForbidden)
	}

	r.Background(func(ctx context.Context) error {
		_, err := module.Exclusively(ctx, id+":sync", Sync)

		return err
	})

	return web.NoContent()
}

func signed(key, address string, body []byte, signature string) bool {
	if key == "" {
		return false
	}

	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(address))
	mac.Write(body)

	return hmac.Equal([]byte(base64.StdEncoding.EncodeToString(mac.Sum(nil))), []byte(signature))
}
