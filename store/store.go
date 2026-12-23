// Package store holds the settings of the one store that an installation runs.
package store

import (
	"context"
	"errors"
	"regexp"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

type Store struct {
	Name     string
	Currency string
	// URL is where Slate itself is reached, without a trailing slash.
	URL string
	// SiteURL is where shoppers browse. It is URL unless the storefront is
	// hosted somewhere else.
	SiteURL string
	// Production is true on a live installation.
	Production bool
}

func From(ctx context.Context) *Store {
	return laravel.ServicesOf[*Store](ctx)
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
		Name:       cfg.App.Name,
		Currency:   currency,
		URL:        cfg.App.URL,
		SiteURL:    siteURL,
		Production: cfg.App.Env == config.Production,
	}

	if proxies := env.List("TRUSTED_PROXIES"); len(proxies) > 0 {
		app.Middleware(func(m *laravel.Middleware) { m.Proxies = proxies })
	}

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
func (s Store) Relative(address string) string {
	if strings.HasPrefix(address, s.URL+"/") {
		return strings.TrimPrefix(address, s.URL)
	}

	return address
}
