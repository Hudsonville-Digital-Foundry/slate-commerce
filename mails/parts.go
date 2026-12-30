package mails

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/model"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Line is something that someone ordered, for mails.parts.lines.
type Line struct {
	Title    string
	Variant  string
	Quantity int64
	// Details are what is in a bundle, or what the customer asked for.
	Details  []string
	Total    string
	ImageURL string
}

// Amount is a row of what an order comes to, for mails.parts.totals.
type Amount struct {
	Label  string
	Note   string
	Amount string
	Strong bool
}

// Place is an address, for mails.parts.addresses.
type Place struct {
	Title string
	Lines []string
}

// pictureWidth is more than twice as wide as an email shows them, for sharp
// screens.
const pictureWidth = 200

// picturesOf finds a picture for each of these variants that has one. They are
// how the products look today, because orders don't keep any.
func picturesOf(ctx context.Context, variants []int64) (map[int64]string, error) {
	pictures := map[int64]string{}
	if len(variants) == 0 {
		return pictures, nil
	}

	found, err := model.Query[models.Variant]().WhereIn("id", variants).
		With("product.media.stored_image", "product.media.video.poster", "photos.stored_image").Get(ctx)
	for _, variant := range found {
		if address := pictureOf(ctx, *variant.Product, variant); address != "" {
			pictures[variant.ID] = address
		}
	}

	return pictures, err
}

func pictureOf(ctx context.Context, product models.Product, variant models.Variant) string {
	shown := images.Showing(product, variant)
	if all := images.Of(product); shown == nil && len(all) > 0 {
		first := slices.MinFunc(all, func(a, b models.ProductMedium) int { return cmp.Compare(a.Position, b.Position) })
		shown = &first
	}
	if shown == nil {
		return ""
	}

	return store.From(ctx).Absolute(images.AtLeast(ctx, *shown, pictureWidth))
}

// named puts what a variant is called after its product.
func named(title, variant string) string {
	if variant == "" {
		return title
	}

	return title + " (" + variant + ")"
}

func detailsOf(item models.OrderItem) []string {
	var details []string

	for i, part := range item.Components {
		detail := strconv.FormatInt(part.Quantity, 10) + " × " + named(part.Title, part.VariantTitle)
		if i == 0 && item.Quantity > 1 {
			detail = "In each one: " + detail
		}
		details = append(details, detail)
	}

	return append(details, asked(item.Properties.V)...)
}

func asked(properties models.Properties) []string {
	var details []string
	for _, p := range properties {
		details = append(details, p.Name+": "+p.Value)
	}

	return details
}

func placeOf(title string, a models.Address) Place {
	country := a.Country
	if region, err := language.ParseRegion(a.Country); err == nil {
		country = display.English.Regions().Name(region)
	}

	town := strings.TrimSpace(a.Region + " " + a.PostalCode)
	if a.City != "" && town != "" {
		town = a.City + ", " + town
	}

	place := Place{Title: title}
	for _, line := range []string{strings.TrimSpace(a.FirstName + " " + a.LastName), a.Company, a.Address1, a.Address2, cmp.Or(town, a.City), country} {
		if line != "" {
			place.Lines = append(place.Lines, line)
		}
	}

	return place
}
