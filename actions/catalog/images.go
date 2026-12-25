package catalog

import (
	"context"
	"fmt"
	"mime"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/webhooks"
)

// CopyImages brings the images of products and collections from other websites
// into this store, so that those can close. After each image it reports how many were copied so
// far, and why this one wasn't.
func CopyImages(ctx context.Context, report func(copied int, address string, failure error) error) (int, error) {
	copied := 0

	for image, err := range model.Query[models.ProductMedium]().WhereNull("video_id").LazyByID(ctx, 100) {
		if err != nil {
			return copied, err
		}

		if !strings.HasPrefix(image.URL, "http") {
			continue
		}

		address := image.URL

		failure := copyImage(ctx, &image)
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

	for c, err := range model.Query[models.Collection]().WhereRaw("image_url like 'http%'").LazyByID(ctx, 100) {
		if err != nil {
			return copied, err
		}

		address := c.ImageURL

		stored, failure := FetchImage(ctx, address)
		if ctx.Err() != nil {
			return copied, ctx.Err()
		}
		if failure == nil {
			failure = model.Update(ctx, &c, db.Values{"image_url": images.URL(stored), "stored_image_id": stored.ID})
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

func copyImage(ctx context.Context, image *models.ProductMedium) error {
	stored, err := FetchImage(ctx, image.URL)
	if err != nil {
		return err
	}

	return model.Update(ctx, image, db.Values{"url": images.URL(stored), "stored_image_id": stored.ID})
}

// FetchImage keeps an image of another website in this store.
func FetchImage(ctx context.Context, address string) (models.StoredImage, error) {
	request := httpclient.Timeout(time.Minute)
	if store.From(ctx).Production {
		request = request.Transport(webhooks.PublicOnly)
	}

	res, err := request.Get(ctx, address)
	if err != nil {
		return models.StoredImage{}, err
	}

	if res.Failed() {
		return models.StoredImage{}, fmt.Errorf("status %d", res.Status)
	}

	kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	extension := strings.TrimPrefix(kind, "image/")

	if !slices.Contains([]string{"jpeg", "png", "webp", "gif", "avif"}, extension) || len(res.Body) > images.Largest {
		return models.StoredImage{}, fmt.Errorf("this isn't an image that Slate can keep")
	}

	return images.Keep(ctx, res.Body, extension)
}
