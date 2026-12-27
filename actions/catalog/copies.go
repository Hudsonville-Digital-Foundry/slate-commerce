package catalog

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const maxPhotos = 12

// Photo is a photo of a variant that is one of a kind.
type Photo struct {
	URL string `json:"url"`
	Alt string `json:"alt"`
	// Thumbnail is only for showing. Saving ignores it.
	Thumbnail string `json:"thumbnail_url"`
}

// ForShoppers leaves out the one-of-a-kind variants that sold, given what there
// is to sell. When nothing else is left, the newest of them stays, because a
// product's page needs a price and storefronts count on a variant.
func ForShoppers(variants []models.Variant, stock map[int64]int64) []models.Variant {
	shown := slices.DeleteFunc(slices.Clone(variants), func(v models.Variant) bool {
		left, tracked := stock[v.ID]

		return v.OneOfAKind && tracked && left <= 0
	})
	if len(shown) > 0 || len(variants) == 0 {
		return shown
	}

	return []models.Variant{slices.MaxFunc(variants, func(a, b models.Variant) int { return int(a.ID - b.ID) })}
}

// OptionsOf are the options of a product with only the values that some of its
// variants have.
func OptionsOf(p models.Product, variants []models.Variant) []models.Option {
	options := make([]models.Option, len(p.Options.V))
	for i, option := range p.Options.V {
		options[i] = models.Option{Name: option.Name, Values: []string{}}

		for _, v := range variants {
			if !slices.Contains(options[i].Values, v.OptionValues.V[i]) {
				options[i].Values = append(options[i].Values, v.OptionValues.V[i])
			}
		}
	}

	return options
}

func savePhotos(ctx context.Context, variantID int64, photos []Photo, field string) error {
	if len(photos) > maxPhotos {
		return &Problem{field, fmt.Sprintf("Add up to %d photos of one copy.", maxPhotos)}
	}

	rows := make([]models.VariantPhoto, len(photos))
	for i, photo := range photos {
		stored, err := images.Find(ctx, photo.URL)
		if err != nil {
			return err
		}
		if stored == nil {
			return &Problem{field + "." + strconv.Itoa(i), "Upload this photo again. Slate doesn't have it."}
		}

		rows[i] = models.VariantPhoto{VariantID: variantID, StoredImageID: stored.ID, Alt: photo.Alt, Position: i}
	}

	if _, err := model.Query[models.VariantPhoto]().WhereEq("variant_id", variantID).Delete(ctx); err != nil || len(rows) == 0 {
		return err
	}

	return model.InsertMany(ctx, rows)
}

func showPhotos(ctx context.Context, photos []models.VariantPhoto) {
	slices.SortFunc(photos, func(a, b models.VariantPhoto) int { return a.Position - b.Position })

	for i, photo := range photos {
		photos[i].URL = images.URL(*photo.StoredImage)
		photos[i].Thumbnail = images.Thumbnail(ctx, models.ProductMedium{StoredImage: photo.StoredImage})
	}
}

// describePhotos is nil when the photos weren't loaded, so that saving leaves
// them alone.
func describePhotos(photos []models.VariantPhoto) []Photo {
	if photos == nil {
		return nil
	}

	described := make([]Photo, len(photos))
	for i, photo := range photos {
		described[i] = Photo{URL: photo.URL, Alt: photo.Alt, Thumbnail: photo.Thumbnail}
	}

	return described
}
