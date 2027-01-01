package googlefeed

import (
	"cmp"
	"context"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// mostPictures is how many more pictures than the first Google and Pinterest
// take.
const mostPictures = 10

// item is a variant as the feeds describe it.
type item struct {
	ID string
	// Group is the product's ID when it has several variants, or empty.
	Group       string
	Title       string
	Description string
	Link        string
	Picture     string
	Pictures    []string
	InStock     bool
	Price       string
	SalePrice   string
	Brand       string
	GTIN        string
	Condition   string
	Type        string
	WeightGrams int64
	Options     []option
}

type option struct{ Name, Value string }

// option finds what a variant has for one of these names, such as its color.
func (i item) option(names ...string) string {
	for _, o := range i.Options {
		for _, name := range names {
			if strings.EqualFold(o.Name, name) {
				return o.Value
			}
		}
	}

	return ""
}

func itemsOf(ctx context.Context, settings module.Settings) ([]item, error) {
	holdBack, err := strconv.ParseInt(settings["hold_back"], 10, 64)
	if err != nil {
		return nil, err
	}

	all := []item{}

	for products, err := range models.OnSale(store.From(ctx).ID).ChunkByID(ctx, 200) {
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
			all = append(all, describe(ctx, p, stock, holdBack, settings)...)
		}
	}

	return all, nil
}

func describe(ctx context.Context, p models.Product, stock map[int64]int64, holdBack int64, settings module.Settings) []item {
	s := store.From(ctx)
	items := make([]item, 0, len(p.Variants))

	pictures := []string{}
	for _, image := range images.Of(p) {
		pictures = append(pictures, images.Address(ctx, image))
	}

	for _, v := range catalog.ForShoppers(p.Variants, stock) {
		i := item{
			ID:          strconv.FormatInt(v.ID, 10),
			Title:       cut(p.Title, 150),
			Description: cut(plain(p.Description, p.Title), 5000),
			Link:        absolute(s.SiteURL, strings.ReplaceAll(settings["product_path"], "{handle}", url.PathEscape(p.Handle))),
			InStock:     true,
			Price:       money.Format(v.Price, s.Currency),
			Brand:       cut(cmp.Or(strings.TrimSpace(p.Vendor), settings["brand"]), 70),
			Condition:   catalog.ConditionOf(p, v),
			Type:        p.ProductType,
		}

		if own := images.Showing(p, v); own != nil {
			i.Picture = images.Address(ctx, *own)
		} else if len(pictures) > 0 {
			i.Picture = pictures[0]
		}

		// None of them takes a product without a picture or a price...
		if i.Picture == "" || v.Price == 0 {
			continue
		}

		for _, address := range pictures {
			if address != i.Picture && len(i.Pictures) < mostPictures {
				i.Pictures = append(i.Pictures, address)
			}
		}

		if v.RequiresShipping {
			i.WeightGrams = v.WeightGrams
		}

		if left, tracked := stock[v.ID]; tracked && left <= holdBack {
			i.InStock = false
		}

		if v.CompareAtPrice != nil && *v.CompareAtPrice > v.Price {
			i.Price, i.SalePrice = money.Format(*v.CompareAtPrice, s.Currency), money.Format(v.Price, s.Currency)
		}

		if len(p.Variants) > 1 {
			i.Title = cut(p.Title+" - "+v.Title, 150)
			i.Group = strconv.FormatInt(p.ID, 10)
			i.Link += "?variant=" + i.ID
		}

		for at, o := range p.Options.V {
			if at < len(v.OptionValues.V) && v.OptionValues.V[at] != "" {
				i.Options = append(i.Options, option{o.Name, v.OptionValues.V[at]})
			}
		}

		if isGTIN(v.Barcode) {
			i.GTIN = v.Barcode
		}

		items = append(items, i)
	}

	return items
}

var (
	gtin = regexp.MustCompile(`^(\d{8}|\d{12,14})$`)
	// Shops print the first three themselves, and the others are on coupons.
	notProducts = regexp.MustCompile(`^(2|02|04|98|99)`)
	tag         = regexp.MustCompile(`<[^>]*>`)
	gaps        = regexp.MustCompile(`\s+`)
)

// isGTIN tells a product's worldwide number from other barcodes, because a wrong
// one keeps the product from being listed. The last digit checks the others.
func isGTIN(barcode string) bool {
	if !gtin.MatchString(barcode) {
		return false
	}

	padded := strings.Repeat("0", 14-len(barcode)) + barcode
	if len(barcode) > 8 && notProducts.MatchString(padded[1:]) {
		return false
	}

	sum := 0
	for at, digit := range padded {
		if at%2 == 0 {
			sum += 3 * int(digit-'0')
		} else {
			sum += int(digit - '0')
		}
	}

	return sum%10 == 0
}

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
		return base + address
	}

	return address
}
