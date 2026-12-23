// Package googlefeed publishes a product feed that Google Merchant Center
// fetches, so that products can appear in Google Shopping.
package googlefeed

import (
	"context"
	"encoding/xml"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const id = "google_feed"

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          id,
		Name:        "Google Shopping",
		Description: "Publishes a product feed at /feeds/google.xml. Add that address in Google Merchant Center as a scheduled fetch.",
		Settings: []module.Setting{
			{Key: "hold_back", Label: "Units to hold back", Kind: module.Text, Default: "0", Help: "Google shows a product as out of stock once this many or fewer are left, because its copy of the feed can be a day old."},
			{Key: "product_path", Label: "Product page address", Kind: module.Text, Default: "/products/{handle}", Required: true, Help: "Where your storefront shows a product."},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Web(func(route *routing.Router) { route.Get("/feeds/google.xml", show) })

	return nil
}

func (Module) Check(_ context.Context, settings module.Settings) error {
	if n, err := strconv.ParseInt(settings["hold_back"], 10, 64); err != nil || n < 0 {
		return &module.Problem{Key: "hold_back", Message: "Enter a whole number, such as 0 or 2."}
	}

	if !strings.Contains(settings["product_path"], "{handle}") {
		return &module.Problem{Key: "product_path", Message: "The address must contain {handle}."}
	}

	return nil
}

type feed struct {
	XMLName xml.Name `xml:"rss"`
	Version string   `xml:"version,attr"`
	Google  string   `xml:"xmlns:g,attr"`
	Title   string   `xml:"channel>title"`
	Link    string   `xml:"channel>link"`
	About   string   `xml:"channel>description"`
	Entries []entry  `xml:"channel>item"`
}

type entry struct {
	ID               string   `xml:"g:id"`
	Title            string   `xml:"g:title"`
	Description      string   `xml:"g:description"`
	Link             string   `xml:"g:link"`
	ImageLink        string   `xml:"g:image_link"`
	MoreImages       []string `xml:"g:additional_image_link"`
	Availability     string   `xml:"g:availability"`
	Price            string   `xml:"g:price"`
	SalePrice        string   `xml:"g:sale_price,omitempty"`
	Brand            string   `xml:"g:brand,omitempty"`
	GTIN             string   `xml:"g:gtin,omitempty"`
	IdentifierExists string   `xml:"g:identifier_exists,omitempty"`
	ItemGroupID      string   `xml:"g:item_group_id,omitempty"`
	Condition        string   `xml:"g:condition"`
	ProductType      string   `xml:"g:product_type,omitempty"`
	ShippingWeight   string   `xml:"g:shipping_weight,omitempty"`
}

func show(r *web.Request) *web.Response {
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

	entries, err := entries(r, settings)
	if err != nil {
		return web.Fail(err)
	}

	s := store.From(r)

	body, err := xml.MarshalIndent(feed{
		Version: "2.0", Google: "http://base.google.com/ns/1.0", Title: s.Name, Link: s.SiteURL, About: s.Name, Entries: entries,
	}, "", "  ")
	if err != nil {
		return web.Fail(err)
	}

	return web.Text(xml.Header+string(body)).
		WithHeader("Content-Type", "application/xml; charset=utf-8").
		WithHeader("Cache-Control", "public, max-age=300")
}

func entries(ctx context.Context, settings module.Settings) ([]entry, error) {
	holdBack, err := strconv.ParseInt(settings["hold_back"], 10, 64)
	if err != nil {
		return nil, err
	}

	all := []entry{}

	for products, err := range model.Query[models.Product]().WhereEq("status", models.ProductActive).ChunkByID(ctx, 200) {
		if err != nil {
			return nil, err
		}

		if err := catalog.Load(ctx, products); err != nil {
			return nil, err
		}

		var ids []int64
		for _, p := range products {
			for _, v := range p.Variants {
				ids = append(ids, v.ID)
			}
		}

		stock, err := inventory.Available(ctx, ids)
		if err != nil {
			return nil, err
		}

		for _, p := range products {
			all = append(all, describe(ctx, p, stock, holdBack, settings["product_path"])...)
		}
	}

	return all, nil
}

func describe(ctx context.Context, p models.Product, stock map[int64]int64, holdBack int64, path string) []entry {
	// Google rejects products without a picture...
	pictures := images.Of(p)
	if len(pictures) == 0 {
		return nil
	}

	s := store.From(ctx)
	entries := make([]entry, 0, len(p.Variants))

	for _, v := range p.Variants {
		e := entry{
			ID:           strconv.FormatInt(v.ID, 10),
			Title:        cut(p.Title, 150),
			Description:  cut(plain(p.Description, p.Title), 5000),
			Link:         absolute(s.SiteURL, strings.ReplaceAll(path, "{handle}", url.PathEscape(p.Handle))),
			ImageLink:    images.Address(ctx, pictures[0]),
			Availability: "in_stock",
			Price:        money.Format(v.Price, s.Currency),
			Brand:        cut(p.Vendor, 70),
			Condition:    "new",
			ProductType:  p.ProductType,
		}

		if v.WeightGrams > 0 && v.RequiresShipping {
			e.ShippingWeight = strconv.FormatInt(v.WeightGrams, 10) + " g"
		}

		if own := p.ImageOf(v); own != nil {
			e.ImageLink = images.Address(ctx, *own)
		}

		for _, image := range pictures {
			if address := images.Address(ctx, image); address != e.ImageLink && len(e.MoreImages) < 10 {
				e.MoreImages = append(e.MoreImages, address)
			}
		}

		if left, tracked := stock[v.ID]; tracked && left <= holdBack {
			e.Availability = "out_of_stock"
		}

		if v.CompareAtPrice != nil && *v.CompareAtPrice > v.Price {
			e.Price, e.SalePrice = money.Format(*v.CompareAtPrice, s.Currency), money.Format(v.Price, s.Currency)
		}

		if len(p.Variants) > 1 {
			e.Title = cut(p.Title+" - "+v.Title, 150)
			e.ItemGroupID = strconv.FormatInt(p.ID, 10)
			e.Link += "?variant=" + e.ID
		}

		if gtin.MatchString(v.Barcode) {
			e.GTIN = v.Barcode
		} else {
			e.IdentifierExists = "no"
		}

		entries = append(entries, e)
	}

	return entries
}

var (
	gtin = regexp.MustCompile(`^(\d{8}|\d{12,14})$`)
	tag  = regexp.MustCompile(`<[^>]*>`)
	gaps = regexp.MustCompile(`\s+`)
)

func plain(description, fallback string) string {
	text := strings.TrimSpace(gaps.ReplaceAllString(html.UnescapeString(tag.ReplaceAllString(description, " ")), " "))
	if text == "" {
		return fallback
	}

	return text
}

func cut(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}

	return text
}

func absolute(base, address string) string {
	if strings.HasPrefix(address, "/") {
		return fmt.Sprintf("%s%s", base, address)
	}

	return address
}
