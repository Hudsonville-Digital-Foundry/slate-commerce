package images

import (
	"context"
	"maps"
	"strconv"
	"strings"

	"go.laravel.com/model"
	"golang.org/x/net/html"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Texts name Slate's own images by the same address wherever they are, so that
// they can move. What the public gets has the address of today.

// Short is the name that Slate keeps an image by. Those on other websites keep
// theirs.
func Short(ctx context.Context, address string) string {
	if file, ok := Name(ctx, address); ok {
		return URL(models.StoredImage{Path: file})
	}

	return address
}

// ShortIn gives every image in a text its short name.
func ShortIn(ctx context.Context, body string) string {
	return Each(body, func(attributes map[string]string) { attributes["src"] = Short(ctx, attributes["src"]) })
}

// AbsoluteIn is the opposite of ShortIn, for other systems. They get the
// addresses that they also get for a product's images.
func AbsoluteIn(ctx context.Context, body string) string {
	return Each(body, func(attributes map[string]string) {
		if strings.HasPrefix(attributes["src"], mount) {
			attributes["src"] = store.First(ctx).Absolute(attributes["src"])
		}
	})
}

// Each lets change rewrite the attributes of every image in a text. An image
// that it leaves alone stays exactly as it was written.
func Each(body string, change func(attributes map[string]string)) string {
	if !strings.Contains(strings.ToLower(body), "<img") {
		return body
	}

	var out strings.Builder

	tokens := html.NewTokenizer(strings.NewReader(body))
	for {
		kind := tokens.Next()
		raw := string(tokens.Raw())
		if kind == html.ErrorToken {
			out.WriteString(raw)

			return out.String()
		}

		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			out.WriteString(raw)

			continue
		}

		token := tokens.Token()
		if token.Data != "img" {
			out.WriteString(raw)

			continue
		}

		attributes := map[string]string{}
		for _, a := range token.Attr {
			attributes[a.Key] = a.Val
		}
		before := maps.Clone(attributes)
		change(attributes)

		if maps.Equal(before, attributes) {
			out.WriteString(raw)

			continue
		}

		token.Attr = nil
		for _, key := range []string{"src", "srcset", "sizes", "alt", "width", "height", "loading"} {
			if value, ok := attributes[key]; ok {
				token.Attr = append(token.Attr, html.Attribute{Key: key, Val: value})
			}
		}
		out.WriteString(token.String())
	}
}

// Shown are the addresses of the images in texts.
func Shown(bodies ...string) []string {
	addresses := []string{}
	for _, body := range bodies {
		Each(body, func(attributes map[string]string) { addresses = append(addresses, attributes["src"]) })
	}

	return addresses
}

// FindAll looks up stored images by any address that Slate gives out for them.
// It returns them by their short names.
func FindAll(ctx context.Context, addresses []string) (map[string]*models.StoredImage, error) {
	paths := []string{}
	for _, address := range addresses {
		if file, ok := Name(ctx, address); ok {
			paths = append(paths, file)
		}
	}

	found := map[string]*models.StoredImage{}
	if len(paths) == 0 {
		return found, nil
	}

	stored, err := model.Query[models.StoredImage]().WhereIn("path", paths).Get(ctx)
	for _, image := range stored {
		found[URL(image)] = &image
	}

	return found, err
}

// Show gives an image in a text the address and the sizes that browsers need.
// The stored image is nil for one on another website.
func Show(ctx context.Context, attributes map[string]string, stored *models.StoredImage) {
	image := models.ProductMedium{URL: attributes["src"], StoredImage: stored}
	attributes["src"] = Address(ctx, image)
	attributes["loading"] = "lazy"

	sizes := []string{}
	for _, source := range Sources(ctx, image) {
		sizes = append(sizes, source.URL+" "+strconv.Itoa(source.Width)+"w")
	}
	if len(sizes) > 0 {
		attributes["srcset"], attributes["sizes"] = strings.Join(sizes, ", "), "(min-width: 50rem) 48rem, 100vw"
	}

	if stored != nil && stored.Width > 0 {
		attributes["width"], attributes["height"] = strconv.Itoa(stored.Width), strconv.Itoa(stored.Height)
	}
}

// ShowIn is a description as a website shows it. Only Slate's own images
// change, because the rest may have styles that Slate doesn't know.
func ShowIn(ctx context.Context, body string, stored map[string]*models.StoredImage) string {
	return Each(body, func(attributes map[string]string) {
		if image := stored[attributes["src"]]; image != nil {
			Show(ctx, attributes, image)
		}
	})
}
