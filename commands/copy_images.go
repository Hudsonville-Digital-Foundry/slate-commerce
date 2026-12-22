package commands

import (
	"context"
	"crypto/sha256"
	"fmt"
	"mime"
	"slices"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const largestImage = 25 << 20

// CopyImages brings images that still live on Shopify's servers, which stop
// serving them when the old store closes.
type CopyImages struct{}

func (*CopyImages) Name() string { return "images:copy" }
func (*CopyImages) Description() string {
	return "Copy product images from other websites into this store"
}

func (*CopyImages) Run(ctx context.Context, c *console.Console) error {
	own := config.From(ctx).App.URL + "/"
	disk := storage.Use("public")
	copied, failed := 0, 0

	for image, err := range model.Query[models.ProductImage]().LazyByID(ctx, 100) {
		if err != nil {
			return err
		}

		if strings.HasPrefix(image.URL, own) || !strings.HasPrefix(image.URL, "http") {
			continue
		}

		if err := copyImage(ctx, disk, &image); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}

			c.Warnf("%s: %v", image.URL, err)
			failed++

			continue
		}

		copied++
	}

	c.Successf("Copied %d images. %d could not be copied.", copied, failed)

	return nil
}

func copyImage(ctx context.Context, disk *storage.Disk, image *models.ProductImage) error {
	res, err := httpclient.Timeout(time.Minute).Get(ctx, image.URL)
	if err != nil {
		return err
	}

	if res.Failed() {
		return fmt.Errorf("status %d", res.Status)
	}

	kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	extension := strings.TrimPrefix(kind, "image/")

	if !slices.Contains([]string{"jpeg", "png", "webp", "gif", "avif"}, extension) || len(res.Body) > largestImage {
		return fmt.Errorf("this isn't an image that Slate can keep")
	}

	path := fmt.Sprintf("products/%x.%s", sha256.Sum256(res.Body), extension)
	if err := disk.Put(ctx, path, res.Body); err != nil {
		return err
	}

	url, err := disk.URL(ctx, path)
	if err != nil {
		return err
	}

	return model.Update(ctx, image, db.Values{"url": url})
}
