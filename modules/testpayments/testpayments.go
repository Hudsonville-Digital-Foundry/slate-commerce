// Package testpayments is a payment provider that takes no money. It lets
// people try the whole checkout without an account at a payment company.
package testpayments

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	id        = "test_payments"
	retention = 30 * 24 * time.Hour
)

//go:embed views
var views embed.FS

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          id,
		Name:        "Test payments",
		Description: "Lets you try checkout without taking money. It can't be switched on in production.",
	}
}

func (Module) Register(app *module.Registrar) error {
	files, err := fs.Sub(views, "views")
	if err != nil {
		return err
	}

	app.Payment(Provider{})
	app.Views(files)
	app.Web(func(route *routing.Router) {
		route.Get("/test-payments/{ref}", show)
		route.Post("/test-payments/{ref}", decide)
	})

	return nil
}

var errProduction = &module.Problem{Message: "Test payments let anyone order without paying, so they can't be switched on in production."}

func (Module) Check(ctx context.Context, _ module.Settings) error {
	if store.From(ctx).Production {
		return errProduction
	}

	return nil
}

type Provider struct{}

type record struct {
	Status    payment.Status    `json:"status"`
	Request   payment.Request   `json:"request"`
	Refunds   map[string]string `json:"refunds"`
	ExpiresAt time.Time         `json:"expires_at"`
	// AsksCard says that someone gives a card here without paying, and Card is the
	// one that they gave.
	AsksCard bool   `json:"asks_card"`
	Card     string `json:"card"`
}

func (Provider) Label() string { return "Test payment (no money is taken)" }

func (Provider) Start(ctx context.Context, req payment.Request) (payment.Session, error) {
	if store.From(ctx).Production {
		return payment.Session{}, errProduction
	}

	ref := rand.Text()

	return payment.Session{Ref: ref, URL: store.From(ctx).URL + "/test-payments/" + ref}, save(ctx, ref, record{
		Status: payment.Pending, Request: req, ExpiresAt: req.ExpiresAt, Refunds: map[string]string{},
	})
}

func (Provider) Lookup(ctx context.Context, ref string) (payment.Payment, error) {
	found, err := load(ctx, ref)

	return payment.Payment{Status: found.Status, Amount: found.Request.Amount, Currency: found.Request.Currency}, err
}

func (p Provider) Cancel(ctx context.Context, ref string) (payment.Payment, error) {
	if _, err := finish(ctx, ref, payment.Canceled, ""); err != nil {
		return payment.Payment{}, err
	}

	return p.Lookup(ctx, ref)
}

func (Provider) Refund(ctx context.Context, refund payment.Refund) (string, error) {
	ref := ""

	err := change(ctx, refund.PaymentRef, func(r *record) {
		if r.Refunds[refund.Key] == "" {
			r.Refunds[refund.Key] = rand.Text()
		}
		ref = r.Refunds[refund.Key]
	})

	return ref, err
}

func (Provider) ParseWebhook(context.Context, http.Header, []byte) (string, error) {
	return "", payment.ErrInvalidWebhook
}

func save(ctx context.Context, ref string, r record) error {
	encoded, err := json.Marshal(r)
	if err != nil {
		return err
	}

	return cache.Put(ctx, "test-payment:"+ref, string(encoded), retention)
}

func load(ctx context.Context, ref string) (record, error) {
	var r record

	encoded, found, err := cache.Get[string](ctx, "test-payment:"+ref)
	if err != nil {
		return r, err
	}

	if !found {
		return r, errors.New("there is no such test payment")
	}

	if err := json.Unmarshal([]byte(encoded), &r); err != nil {
		return r, err
	}

	if r.Status == payment.Pending && !date.Now(ctx).Before(r.ExpiresAt) {
		r.Status = payment.Canceled
	}

	return r, nil
}

func change(ctx context.Context, ref string, edit func(r *record)) error {
	return cache.Lock("test-payment-lock:"+ref, 10*time.Second).BlockRun(ctx, 5*time.Second, func(ctx context.Context) error {
		r, err := load(ctx, ref)
		if err != nil {
			return err
		}

		edit(&r)

		return save(ctx, ref, r)
	})
}

func finish(ctx context.Context, ref string, status payment.Status, card string) (record, error) {
	var ended record

	err := change(ctx, ref, func(r *record) {
		if r.Status == payment.Pending {
			r.Status, r.Card = status, card
		}
		ended = *r
	})

	return ended, err
}

func show(r *web.Request) *web.Response {
	found, err := load(r, r.PathValue("ref"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	if found.Status != payment.Pending {
		return web.Redirect(found.Request.ReturnURL)
	}

	return web.View(id+"::show", map[string]any{
		"Store":  store.From(r).Name,
		"Order":  found.Request.Reference,
		"Items":  items(found.Request),
		"Amount": money.Format(found.Request.Amount, found.Request.Currency),
		"Pays":   !found.AsksCard,
		"Keeps":  found.AsksCard || found.Request.KeepCard,
	})
}

type line struct{ Name, Amount string }

func items(req payment.Request) []line {
	lines := make([]line, len(req.Items))
	for i, item := range req.Items {
		lines[i] = line{item.Name, money.Format(item.Amount, req.Currency)}
	}

	return lines
}

type decision struct {
	// Pay is yes, no, or declined_later for a card that only works once.
	Pay string `json:"pay"`
}

func decide(r *web.Request) *web.Response {
	form, err := r.Bind[decision]()
	if err != nil {
		return web.Fail(err)
	}

	status := payment.Canceled
	if form.Pay == "yes" {
		status = payment.Paid
	}

	card := goodCard
	if form.Pay == "declined_later" {
		status, card = payment.Paid, badCard
	}

	ended, err := finish(r, r.PathValue("ref"), status, card)
	if err != nil {
		return web.Fail(err)
	}

	if ended.Status == payment.Canceled {
		return web.Redirect(ended.Request.CancelURL)
	}

	return web.Redirect(ended.Request.ReturnURL)
}
