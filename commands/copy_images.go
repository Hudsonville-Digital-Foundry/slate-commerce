package commands

import (
	"context"

	"go.laravel.com/console"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
)

// CopyImages brings images that still live on Shopify's servers, which stop
// serving them when the old store closes.
type CopyImages struct{}

func (*CopyImages) Name() string { return "images:copy" }
func (*CopyImages) Description() string {
	return "Copy product images from other websites into this store"
}

func (*CopyImages) Run(ctx context.Context, c *console.Console) error {
	failed := 0

	copied, err := catalog.CopyImages(ctx, func(_ int, address string, failure error) error {
		if failure != nil {
			failed++
			c.Warnf("%s: %v", address, failure)
		}

		return nil
	})
	if err != nil {
		return err
	}

	c.Successf("Copied %d images. %d could not be copied.", copied, failed)

	return nil
}
