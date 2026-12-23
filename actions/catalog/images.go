package catalog

import (
	"context"
	"crypto/sha256"
	"fmt"
	"mime"
	"slices"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/webhooks"
)

const largestImage = 25 << 20

// CopyImages brings product images from other websites into this store, so
// that those can close. After each image it reports how many were copied so
// far, and why this one wasn't.
func CopyImages(ctx context.Context, report func(copied int, address string, failure error) error) (int, error) {
	own := config.From(ctx).App.URL + "/"
	disk := storage.Use("public")
	copied := 0

	for image, err := range model.Query[models.ProductImage]().LazyByID(ctx, 100) {
		if err != nil {
			return copied, err
		}

		if strings.HasPrefix(image.URL, own) || !strings.HasPrefix(image.URL, "http") {
			continue
		}

		address := image.URL

		failure := copyImage(ctx, disk, &image)
		if ctx.Err() != nil {
			return copied, ctx.Err()
		}
		if failure == nil {
			copied++
		}

		if err := report(copied, address, failure); err != nil {
			return copied, err
		}
	}

	return copied, nil
}

func copyImage(ctx context.Context, disk *storage.Disk, image *models.ProductImage) error {
	request := httpclient.Timeout(time.Minute)
	if store.From(ctx).Production {
		request = request.Transport(webhooks.PublicOnly)
	}

	res, err := request.Get(ctx, image.URL)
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
