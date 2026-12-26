// Package stores adds and changes the stores of an installation.
package stores

import (
	"cmp"
	"context"
	"net/url"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Problem is something about a store that staff have to correct.
type Problem struct{ Field, Message string }

func (p *Problem) Error() string { return p.Message }

type Details struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	SiteURL string `json:"site_url"`
	Email   string `json:"email"`
	ReplyTo string `json:"reply_to"`
	// PriceListID is what shoppers pay, or nil for the usual prices.
	PriceListID *int64 `json:"price_list_id"`
}

// Save adds a store, or changes the one that the row holds. The settings of the
// first store are in the environment.
func Save(ctx context.Context, row models.Store, d Details) (models.Store, error) {
	if row.ID == models.FirstStore {
		return row, &Problem{"name", "The first store's name and addresses are in .env on the server."}
	}

	address, err := clean(d.URL)
	if err != nil {
		return row, &Problem{"url", "Enter an address without a path, such as https://shop.example.com."}
	}

	siteURL := ""
	if d.SiteURL != "" {
		if siteURL, err = clean(d.SiteURL); err != nil {
			return row, &Problem{"site_url", "Enter an address without a path, such as https://www.example.com."}
		}
	}

	others, err := store.All(ctx)
	if err != nil {
		return row, err
	}

	for _, other := range others {
		if other.ID != row.ID && hostOf(other.URL) == hostOf(address) {
			return row, &Problem{"url", cmp.Or(other.Name, "Another store") + " already has this domain. Every store needs one of its own."}
		}
	}

	row.PriceListID = d.PriceListID
	row.Name, row.URL, row.SiteURL, row.Email, row.ReplyTo = strings.TrimSpace(d.Name), &address, siteURL, d.Email, d.ReplyTo

	err = models.Save(ctx, row.ID, &row)
	if db.IsUniqueViolation(err) {
		return row, &Problem{"url", "Another store already has this domain."}
	}

	if db.FailureOf(err) == db.ForeignKeyViolation {
		return row, &Problem{"price_list_id", "This price list is gone. Choose another one."}
	}

	return row, err
}

// Delete removes a store that has nothing yet.
func Delete(ctx context.Context, row models.Store) error {
	if row.ID == models.FirstStore {
		return &Problem{"store", "The first store can't be deleted."}
	}

	limited, err := model.Query[models.User]().WhereRaw("store_ids @> to_jsonb(?::bigint)", row.ID).Exists(ctx)
	if err != nil {
		return err
	}
	if limited {
		return &Problem{"store", "Someone on your staff only works on some stores, and " + row.Name + " is one of them. Change that under Staff first."}
	}

	err = model.Delete(ctx, &row)
	if db.FailureOf(err) == db.ForeignKeyViolation {
		return &Problem{"store", row.Name + " has products, orders, or settings, so it can't be deleted."}
	}

	return err
}

func hostOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}

	return strings.ToLower(u.Hostname())
}

func clean(address string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return "", err
	}

	if u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || strings.Trim(u.Path, "/") != "" || u.RawQuery+u.Fragment != "" || u.User != nil {
		return "", &url.Error{Op: "read", URL: address, Err: url.InvalidHostError(address)}
	}

	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}
