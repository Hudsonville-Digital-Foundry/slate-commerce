package articles

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/model"
	"golang.org/x/net/html"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Slate names its own images by the same address wherever they are, so that
// they can move. What the public gets has the address of today.

// shorten is the name that Slate keeps an image by. Those on other websites
// keep theirs.
func shorten(ctx context.Context, address string) string {
	if file, ok := images.Name(ctx, address); ok {
		return images.URL(models.StoredImage{Path: file})
	}

	return address
}

// eachImage lets change rewrite the attributes of every image in a body.
func eachImage(body string, change func(attributes map[string]string)) string {
	if !strings.Contains(body, "<img") {
		return body
	}

	var out strings.Builder

	tokens := html.NewTokenizer(strings.NewReader(body))
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			return out.String()
		}

		raw := string(tokens.Raw())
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
		change(attributes)

		token.Attr = nil
		for _, key := range []string{"src", "srcset", "sizes", "alt", "width", "height", "loading"} {
			if value, ok := attributes[key]; ok {
				token.Attr = append(token.Attr, html.Attribute{Key: key, Val: value})
			}
		}
		out.WriteString(token.String())
	}
}

// Pictures finds the stored images that revisions show, by the address that
// they have there.
func Pictures(ctx context.Context, revisions ...models.ArticleRevision) (map[string]*models.StoredImage, error) {
	paths := []string{}
	add := func(address string) {
		if file, ok := images.Name(ctx, address); ok {
			paths = append(paths, file)
		}
	}

	for _, revision := range revisions {
		add(revision.ImageURL)
		eachImage(revision.Body, func(attributes map[string]string) { add(attributes["src"]) })
	}

	found := map[string]*models.StoredImage{}
	if len(paths) == 0 {
		return found, nil
	}

	stored, err := model.Query[models.StoredImage]().WhereIn("path", paths).Get(ctx)
	for _, image := range stored {
		found[images.URL(image)] = &image
	}

	return found, err
}

// Render is the body as a website shows it, where browsers can choose from the
// sizes of each image.
func Render(ctx context.Context, body string, pictures map[string]*models.StoredImage) string {
	return eachImage(body, func(attributes map[string]string) {
		image := models.ProductMedium{URL: attributes["src"], StoredImage: pictures[attributes["src"]]}
		attributes["src"] = images.Address(ctx, image)
		attributes["loading"] = "lazy"

		sizes := []string{}
		for _, source := range images.Sources(ctx, image) {
			sizes = append(sizes, source.URL+" "+strconv.Itoa(source.Width)+"w")
		}
		if len(sizes) > 0 {
			attributes["srcset"], attributes["sizes"] = strings.Join(sizes, ", "), "(min-width: 50rem) 48rem, 100vw"
		}

		if stored := image.StoredImage; stored != nil && stored.Width > 0 {
			attributes["width"], attributes["height"] = strconv.Itoa(stored.Width), strconv.Itoa(stored.Height)
		}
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

	revision.Body = eachImage(revision.Body, func(attributes map[string]string) { attributes["src"] = address(attributes["src"]) })
	if revision.ImageURL != "" {
		revision.ImageURL = address(revision.ImageURL)
	}

	return revision, nil
}
