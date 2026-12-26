package articles

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// CopyImages brings the images of articles from other websites into this
// store, as catalog.CopyImages does for products.
func CopyImages(ctx context.Context, report func(copied int, address string, failure error) error) (int, error) {
	copied, known := 0, map[string]string{}

	bring := func(address string) (string, error) {
		if !strings.HasPrefix(address, "http") {
			return address, nil
		}
		if already, ok := known[address]; ok {
			return already, nil
		}

		known[address] = address

		stored, failure := catalog.FetchImage(ctx, address)
		if ctx.Err() != nil {
			return address, ctx.Err()
		}
		if failure == nil {
			copied++
			known[address] = images.URL(stored)
		}

		return known[address], report(copied, address, failure)
	}

	for revision, err := range model.Query[models.ArticleRevision]().
		WhereRaw("(image_url like 'http%' or body like '%<img%')").LazyByID(ctx, 100) {
		if err != nil {
			return copied, err
		}

		image, err := bring(revision.ImageURL)
		if err != nil {
			return copied, err
		}

		body := images.Each(revision.Body, func(attributes map[string]string) {
			if err == nil {
				attributes["src"], err = bring(attributes["src"])
			}
		})
		if err != nil {
			return copied, err
		}

		if image != revision.ImageURL || body != revision.Body {
			if err := model.Update(ctx, &revision, db.Values{"image_url": image, "body": body}); err != nil {
				return copied, err
			}
		}
	}

	return copied, nil
}
