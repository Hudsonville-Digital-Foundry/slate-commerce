package migrations

import (
	"context"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
)

// Images used to be stored with the store's full address, which broke them
// when that address changed.
func shortenProductImageAddresses(ctx context.Context) error {
	_, host, _ := strings.Cut(config.From(ctx).App.URL, "://")

	// An upload through a proxy that Slate didn't trust was stored with http.
	for _, own := range []string{"https://" + host, "http://" + host} {
		_, err := db.Exec(ctx, "update product_images set url = substr(url, length(?) + 1) where starts_with(url, ?)", own, own+"/")
		if err != nil {
			return err
		}
	}

	return nil
}
