package store

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type currentKey struct{}

// From returns the store that ctx is about: the one whose address a request
// came to, or the one that On chose. Without either, it is the first store.
func From(ctx context.Context) *Store {
	if s, ok := ctx.Value(currentKey{}).(*Store); ok {
		return s
	}

	return First(ctx)
}

// First returns the store that the installation started with. Its address is
// the one that other systems know the installation by, such as for webhooks.
func First(ctx context.Context) *Store {
	installed := laravel.ServicesOf[*installation](ctx)
	s := installed.env

	row, err := installed.saved.Get(func() (models.Store, error) {
		return model.Find[models.Store](ctx, models.FirstStore)
	})
	if err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "Slate can't read the first store's settings, so it uses what it knows", "error", err)
	}

	// It has a name from the first time that staff save it. The rest counts from
	// then on too, also what they left empty...
	if row.Name == "" {
		return &s
	}

	cfg := config.From(ctx)
	s.Name, s.SiteURL = row.Name, cmp.Or(row.SiteURL, s.URL)

	// The installer gives the sender the name of the store. Any other name was
	// somebody's choice...
	sender := row.Name
	if name := cfg.Mail.FromName; name != "" && name != installed.env.Name {
		sender = name
	}
	s.Sender = mail.Addr(cfg.Mail.FromAddress, sender)

	if row.ReplyTo != "" {
		s.ReplyTo = []mail.Address{mail.Addr(row.ReplyTo)}
	}

	return &s
}

// FirstChanged makes First read the store's settings again.
func FirstChanged(ctx context.Context) {
	laravel.ServicesOf[*installation](ctx).saved.Forget()
}

// With makes s the store that ctx is about.
func With(ctx context.Context, s *Store) context.Context {
	return context.WithValue(ctx, currentKey{}, s)
}

// On makes the store with an ID the one that ctx is about. Work in the
// background uses it with the store of the record that it is about.
func On(ctx context.Context, id int64) (context.Context, error) {
	s, err := Find(ctx, id)
	if err != nil {
		return nil, err
	}

	return With(ctx, s), nil
}

func Find(ctx context.Context, id int64) (*Store, error) {
	if id == models.FirstStore {
		return First(ctx), nil
	}

	row, err := model.Find[models.Store](ctx, id)
	if err != nil {
		return nil, err
	}

	return describe(ctx, row), nil
}

// All returns every store, the first one first.
func All(ctx context.Context) ([]*Store, error) {
	rows, err := model.Query[models.Store]().WhereNe("id", models.FirstStore).OrderBy("id").Get(ctx)

	stores := []*Store{First(ctx)}
	for _, row := range rows {
		stores = append(stores, describe(ctx, row))
	}

	return stores, err
}

func describe(ctx context.Context, row models.Store) *Store {
	s := *First(ctx)
	s.ReplyTo = nil
	s.ID, s.Name, s.PriceListID = row.ID, row.Name, row.PriceListID
	s.Sender = mail.Addr(cmp.Or(row.Email, config.From(ctx).Mail.FromAddress), row.Name)

	if row.URL != nil {
		s.URL = *row.URL
	}
	s.SiteURL, s.SiteServer = cmp.Or(row.SiteURL, s.URL), nil

	if row.ReplyTo != "" {
		s.ReplyTo = []mail.Address{mail.Addr(row.ReplyTo)}
	}

	return &s
}

func (s Store) host() string {
	address, err := url.Parse(s.URL)
	if err != nil {
		return ""
	}

	return strings.ToLower(address.Hostname())
}

// ByHost finds the store that a request is for by the address it came to. It
// refuses addresses that aren't any store's, because a forged one could end up
// in links. Like the middleware it replaces, it doesn't on a developer's
// computer.
type ByHost struct{}

func (ByHost) Handle(r *web.Request, next web.Next) *web.Response {
	host, first := strings.ToLower(r.Hostname()), First(r)
	if host == first.host() {
		return next(r)
	}

	stores, err := All(r)
	if err != nil {
		return web.Fail(err)
	}

	for _, s := range stores[1:] {
		if s.host() == host {
			return next(r.WithContext(With(r.Context(), s)))
		}
	}

	env := config.From(r).App.Env
	if env != config.Local && env != config.Testing && !strings.HasSuffix(host, "."+first.host()) {
		return web.Abortf(http.StatusBadRequest, "The host `%s` isn't trusted.", host)
	}

	return next(r)
}
