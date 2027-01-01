// Package googlefeed publishes feeds of the store's products for other places to
// fetch: Google Merchant Center, Meta's catalogs, Pinterest, and ChatGPT. It
// started with Google's, which is where its name is from.
package googlefeed

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const id = "google_feed"

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          id,
		Name:        "Product feeds",
		Description: "Lists your products on Google, Facebook, Instagram, Pinterest, and ChatGPT. Each of them fetches its own feed from your store.",
		Settings: []module.Setting{
			{Key: "hold_back", Label: "Units to hold back", Kind: module.Text, Default: "0", Help: "The feeds show a product as out of stock once this many or fewer are left, because the copy that Google and the others have can be a day old."},
			{Key: "product_path", Label: "Product page address", Kind: module.Text, Default: "/products/{handle}", Required: true, Help: "Where your storefront shows a product."},
			{Key: "brand", Label: "Brand for products without a vendor", Kind: module.Text, Help: "Your store's name is right if you make these products yourself. If you don't, leave this empty and fill in the vendor on each product. Facebook, Instagram, and ChatGPT want a brand for everything."},
			{Key: "countries", Label: "Countries you sell to on ChatGPT", Kind: module.Text, Default: "US", Required: true, Help: "Two-letter codes with commas in between, starting with your own, such as US, CA. Choose the same ones at OpenAI."},
		},
		Addresses: []module.Address{
			{Label: "Google", URL: "/feeds/google.xml"},
			{Label: "Facebook and Instagram", URL: "/feeds/meta.xml"},
			{Label: "Pinterest", URL: "/feeds/pinterest.xml"},
			{Label: "ChatGPT", URL: "/feeds/chatgpt.jsonl.gz"},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Web(func(route *routing.Router) {
		route.Get("/feeds/google.xml", show(google))
		route.Get("/feeds/meta.xml", show(meta))
		route.Get("/feeds/pinterest.xml", show(pinterest))
		route.Get("/feeds/chatgpt.jsonl.gz", show(chatGPT))
	})

	return nil
}

func (Module) Check(_ context.Context, settings module.Settings) error {
	if n, err := strconv.ParseInt(settings["hold_back"], 10, 64); err != nil || n < 0 {
		return &module.Problem{Key: "hold_back", Message: "Enter a whole number, such as 0 or 2."}
	}

	if !strings.Contains(settings["product_path"], "{handle}") {
		return &module.Problem{Key: "product_path", Message: "The address must contain {handle}."}
	}

	for _, code := range countries(settings) {
		if !countryCode.MatchString(code) {
			return &module.Problem{Key: "countries", Message: "Enter two-letter codes with commas in between, such as US, CA."}
		}
	}

	return nil
}

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

func countries(settings module.Settings) []string {
	codes := strings.Split(strings.ToUpper(settings["countries"]), ",")
	for i, code := range codes {
		codes[i] = strings.TrimSpace(code)
	}

	return codes
}

// file is a feed in the format that one platform reads.
type file struct {
	kind string
	body []byte
}

// show answers with the store's products in one platform's format.
func show(write func(s *store.Store, settings module.Settings, items []item) (file, error)) func(r *web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		enabled, err := module.Enabled(r, id)
		if err != nil {
			return web.Fail(err)
		}
		if !enabled {
			return web.Abort(http.StatusNotFound)
		}

		settings, err := module.Load(r, id)
		if err != nil {
			return web.Fail(err)
		}

		items, err := itemsOf(r, settings)
		if err != nil {
			return web.Fail(err)
		}

		feed, err := write(store.From(r), settings, items)
		if err != nil {
			return web.Fail(err)
		}

		return web.Text(string(feed.body)).
			WithHeader("Content-Type", feed.kind).
			WithHeader("Cache-Control", "public, max-age=300")
	}
}
