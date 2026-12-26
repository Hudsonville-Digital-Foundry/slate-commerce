package articles

import (
	"context"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Pictures finds the stored images that revisions show, by the address that
// they have there.
func Pictures(ctx context.Context, revisions ...models.ArticleRevision) (map[string]*models.StoredImage, error) {
	addresses := []string{}
	for _, revision := range revisions {
		addresses = append(append(addresses, revision.ImageURL), images.Shown(revision.Body)...)
	}

	return images.FindAll(ctx, addresses)
}

// Render is the body as a website shows it, where browsers can choose from the
// sizes of each image.
func Render(ctx context.Context, body string, pictures map[string]*models.StoredImage) string {
	return images.Each(body, func(attributes map[string]string) {
		images.Show(ctx, attributes, pictures[attributes["src"]])
	})
}

// Editable is a revision as the editor shows it, with images where they are
// today. Saving it gives them their short names again.
func Editable(ctx context.Context, revision models.ArticleRevision) (models.ArticleRevision, error) {
	pictures, err := Pictures(ctx, revision)
	if err != nil {
		return revision, err
	}

	address := func(short string) string {
		return images.Address(ctx, models.ProductMedium{URL: short, StoredImage: pictures[short]})
	}

	revision.Body = images.Each(revision.Body, func(attributes map[string]string) { attributes["src"] = address(attributes["src"]) })
	if revision.ImageURL != "" {
		revision.ImageURL = address(revision.ImageURL)
	}

	return revision, nil
}
