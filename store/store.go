// Package store tells which store the work at hand is for. An installation
// starts with one, whose settings are in the environment. The settings of the
// others are in the database.
package store

import (
	"context"
	"errors"
	"regexp"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/mail"
	"go.laravel.com/middleware"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type Store struct {
	ID       int64
	Name     string
	Currency string
	// URL is where Slate itself is reached, without a trailing slash.
	URL string
	// SiteURL is where shoppers browse. It is URL unless the storefront is
	// hosted somewhere else.
	SiteURL string
	// Production is true on a live installation.
	Production bool
	// Sender is who the store's emails come from. It is empty for the first
	// store, whose sender is in the environment.
	Sender mail.Address
	// ReplyTo is where answers to those emails go, if that is somewhere else.
	ReplyTo []mail.Address
	// PriceListID is the price list of the store, if it has one.
	PriceListID *int64
}

// Package reads the store's settings from the environment.
type Package struct{}

func (Package) Register(app *laravel.Registrar) error {
	cfg, env := app.Config(), app.Env()

	currency := strings.ToUpper(env.String("STORE_CURRENCY"))
	if currency == "" {
		currency = "USD"
	}

	if !regexp.MustCompile(`^[A-Z]{3}$`).MatchString(currency) {
		return errors.New("STORE_CURRENCY must be a three letter currency code, such as USD")
	}

	siteURL := strings.TrimRight(env.String("STOREFRONT_URL"), "/")
	if siteURL == "" {
		siteURL = cfg.App.URL
	}

	*laravel.Builder[Store](app) = Store{
		ID:         models.FirstStore,
		Name:       cfg.App.Name,
		Currency:   currency,
		URL:        cfg.App.URL,
		SiteURL:    siteURL,
		Production: cfg.App.Env == config.Production,
	}

	app.Middleware(func(m *laravel.Middleware) {
		if proxies := env.List("TRUSTED_PROXIES"); len(proxies) > 0 {
			m.Proxies = proxies
		}

		// ByHost trusts the hosts of every store, which only the database knows...
		m.Remove(middleware.TrustHosts{})
		m.Global.Prepend(ByHost{})
	})

	return nil
}

// Absolute completes the address of something Slate serves itself, so that a
// storefront elsewhere can use it.
func (s Store) Absolute(address string) string {
	if strings.HasPrefix(address, "/") {
		return s.URL + address
	}

	return address
}

// Relative is the opposite of Absolute. Slate stores the addresses of its own
// files this way, so that they keep working when the store's address changes.
// Every store has the same files, and links to them may name the first one.
func Relative(ctx context.Context, address string) string {
	for _, s := range []*Store{From(ctx), First(ctx)} {
		if strings.HasPrefix(address, s.URL+"/") {
			return strings.TrimPrefix(address, s.URL)
		}
	}

	return address
}
