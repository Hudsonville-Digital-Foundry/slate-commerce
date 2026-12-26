package importer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/woocommerce"
)

// maxVariants is for products whose variations stand for any color and any
// size, which Slate has to list one by one.
const maxVariants = 250

func (w *wooImport) products(ctx context.Context) error {
	location, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").First(ctx)
	if err != nil {
		return err
	}

	var inclusive struct {
		Value string `json:"value"`
	}
	// Only a remark depends on this, and older versions may not answer...
	if _, err := w.client.Do(ctx, http.MethodGet, "/settings/tax/woocommerce_prices_include_tax", nil, nil, &inclusive); err == nil && inclusive.Value == "yes" {
		included, err := store.PricesIncludeTax(ctx)
		if err != nil {
			return err
		}

		if !included {
			w.note("Prices in WooCommerce include tax, but this store adds tax at checkout. Under Settings, then Tax, choose that your prices include it, or your customers pay it twice.", "")
		}
	}

	if err := w.readWeightUnit(ctx); err != nil {
		return err
	}

	collections, err := w.collections(ctx)
	if err != nil {
		return err
	}

	query := url.Values{"orderby": {"id"}, "order": {"asc"}, "status": {"any"}}

	return each(ctx, w, "/products", "Importing products", query, func(ctx context.Context, p woocommerce.Product) error {
		name := cmp.Or(plain(p.Name), fmt.Sprintf("Product %d", p.ID))

		variations := []woocommerce.Product{p}

		switch p.Type {
		case "simple":
		case "variable":
			var err error
			if variations, err = w.client.Variations(ctx, p.ID); err != nil {
				return err
			}
		default:
			w.skip(name, fmt.Sprintf("Slate doesn't have products of the type %q.", p.Type))

			return nil
		}

		err := db.Transaction(ctx, func(ctx context.Context) error {
			return w.product(ctx, name, p, variations, collections, location)
		})
		if problem, ok := errors.AsType[*catalog.Problem](err); ok {
			w.skip(name, problem.Message)

			return nil
		}

		return err
	})
}

func (w *wooImport) readWeightUnit(ctx context.Context) error {
	var unit struct {
		Value string `json:"value"`
	}

	if _, err := w.client.Do(ctx, http.MethodGet, "/settings/products/woocommerce_weight_unit", nil, nil, &unit); err != nil {
		return err
	}

	// WooCommerce has no other units, but a plugin may...
	w.grams = map[string]float64{"g": 1, "kg": 1000, "oz": 28.349523125, "lbs": 453.59237}[unit.Value]

	return nil
}

// collections turns categories into collections. It returns the collections of
// each category: its own and those above it, because WooCommerce shows a
// product there too.
func (w *wooImport) collections(ctx context.Context) (map[int64][]int64, error) {
	categories := map[int64]woocommerce.Category{}
	saved := map[int64]int64{}

	err := each(ctx, w, "/products/categories", "Importing categories", url.Values{"orderby": {"id"}}, func(ctx context.Context, c woocommerce.Category) error {
		// Every WooCommerce has this one, for products without a category...
		if c.Slug == "uncategorized" {
			return nil
		}

		handle := cmp.Or(slugHandle(c.Slug), catalog.Handle(plain(c.Name)))
		if handle == "" {
			return nil
		}

		if slug, err := url.PathUnescape(c.Slug); err == nil && !strings.EqualFold(slug, handle) {
			// This is where WooCommerce has categories unless someone changed it...
			const folder = "/product-category/"
			if err := w.moved(ctx, folder+slug, folder+handle, plain(c.Name)); err != nil {
				return err
			}
		}

		collection, err := catalog.Collection(ctx, handle, plain(c.Name))
		if err == nil {
			err = model.Update(ctx, &collection, db.Values{"title": plain(c.Name), "description": c.Description})
		}

		categories[c.ID], saved[c.ID] = c, collection.ID

		return err
	})

	lines := map[int64][]int64{}
	for id := range categories {
		seen := map[int64]bool{}
		for at := id; saved[at] != 0 && !seen[at]; at = categories[at].Parent {
			seen[at] = true
			lines[id] = append(lines[id], saved[at])
		}
	}

	return lines, err
}

func (w *wooImport) product(
	ctx context.Context, name string, p woocommerce.Product, variations []woocommerce.Product, collections map[int64][]int64, location models.Location,
) error {
	handle := slugHandle(p.Slug)
	if handle == "" {
		// Drafts have no slug, and two may share a title...
		handle = catalog.Handle(fmt.Sprintf("%s %d", name, p.ID))
	} else if from, to, changed := w.movedAddress(p, handle); changed {
		if err := w.moved(ctx, from, to, name); err != nil {
			return err
		}
	}

	input, err := existing(ctx, handle)
	if err != nil {
		return err
	}

	created := input.ID == 0

	input.Title = name
	input.Description = joinHTML(p.ShortDescription, p.Description)
	input.Tags = plainNames(p.Tags)
	input.Vendor = cmp.Or(append(plainNames(p.Brands), "")...)
	input.ProductType = cmp.Or(append(plainNames(p.Categories), "")...)
	input.Status = models.ProductActive

	if p.Status != "publish" {
		input.Status = models.ProductDraft
	} else if p.CatalogVisibility == "hidden" {
		input.Status = models.ProductDraft
		w.note("Products that are hidden in WooCommerce became drafts, because Slate shows every active product.", name)
	}

	// The SEO plugins fill in templates such as %%title%%, which mean nothing here...
	if title := meta(p.Meta, "_yoast_wpseo_title", "rank_math_title"); title != "" && !strings.Contains(title, "%") {
		input.SEOTitle = title
	}
	if description := meta(p.Meta, "_yoast_wpseo_metadesc", "rank_math_description"); description != "" && !strings.Contains(description, "%") {
		input.SEODescription = description
	}

	pictures := []catalog.Medium{}
	for _, image := range p.Images {
		pictures = append(pictures, catalog.Medium{URL: image.Src, Alt: plain(image.Alt)})
	}
	input.SetPictures(pictures)

	for _, category := range p.Categories {
		for _, id := range collections[category.ID] {
			if !slices.Contains(input.CollectionIDs, id) {
				input.CollectionIDs = append(input.CollectionIDs, id)
			}
		}
	}

	var choices []woocommerce.Attribute
	for _, attribute := range p.Attributes {
		if attribute.Variation && p.Type == "variable" {
			choices = append(choices, attribute)

			continue
		}

		if input.Metafields == nil {
			input.Metafields = map[string]string{}
		}
		if key := catalog.Handle(plain(attribute.Name)); key != "" {
			input.Metafields["attributes."+key] = plain(strings.Join(attribute.Options, ", "))
		}
	}

	stock := w.variants(ctx, &input, name, p, choices, variations)
	if len(input.Variants) == 0 {
		return &catalog.Problem{Field: "variants", Message: "It has nothing with a price to sell."}
	}

	saved, err := catalog.Save(ctx, input)
	if err != nil {
		return err
	}

	if err := w.stock(ctx, saved.ID, stock, location); err != nil {
		return err
	}

	w.count(created)

	return nil
}

// movedAddress returns a product's address in WooCommerce and what it becomes
// there with Slate's handle, which a store's own storefront can redirect on.
func (w *wooImport) movedAddress(p woocommerce.Product, handle string) (from, to string, changed bool) {
	link, err := url.Parse(p.Permalink)
	if err != nil {
		return "", "", false
	}

	// The address of a draft doesn't have its slug...
	folder, slug := path.Split(strings.TrimRight(link.Path, "/"))
	// WordPress can be in a folder of the site, which its redirects leave out...
	_, site, _ := strings.Cut(strings.TrimRight(w.Filename, "/"), "://")
	if _, home, ok := strings.Cut(site, "/"); ok {
		folder = strings.TrimPrefix(folder, "/"+home)
	}
	if own, err := url.PathUnescape(p.Slug); err != nil || slug != own || strings.EqualFold(slug, handle) {
		return "", "", false
	}

	return folder + slug, folder + handle, true
}

func joinHTML(parts ...string) string {
	parts = slices.DeleteFunc(parts, func(part string) bool { return strings.TrimSpace(part) == "" })

	return strings.Join(parts, "\n")
}

// variants describes what can be bought, and returns the count of each.
func (w *wooImport) variants(
	ctx context.Context, input *catalog.Product, name string, p woocommerce.Product, choices []woocommerce.Attribute, variations []woocommerce.Product,
) []*int64 {
	before := input.Variants
	input.Options, input.Variants = nil, nil
	for i, choice := range choices {
		input.Options = append(input.Options, plain(choice.Name))
		choices[i].Options = slices.Clone(choice.Options)
		for n, value := range choices[i].Options {
			choices[i].Options[n] = plain(value)
		}
	}

	var counts []*int64
	taken := map[string]bool{}

	for _, v := range variations {
		if v.RegularPrice == "" && v.SalePrice == "" {
			w.note("WooCommerce doesn't sell products or variations without a price, so those became drafts or were left out.", name)

			if p.Type == "variable" {
				continue
			}

			input.Status = models.ProductDraft
		}

		// A variation that isn't published can't be bought...
		if p.Type == "variable" && v.Status != "" && v.Status != "publish" {
			continue
		}

		variant, count, shared := w.variant(ctx, name, p, v)
		if p.Type == "variable" && v.Image != nil && v.Image.Src != "" {
			variant.ImageURL = v.Image.Src
			if !slices.ContainsFunc(input.Media, func(i catalog.Medium) bool { return i.URL == v.Image.Src }) {
				input.Media = append(input.Media, catalog.Medium{URL: v.Image.Src, Alt: plain(v.Image.Alt)})
			}
		}

		combinations := combine(choices, v.Attributes)

		if count != nil && (shared || len(combinations) > 1) {
			w.note("Some variants share one stock count in WooCommerce. In Slate each has its own, which starts at the shared count, so check them.", name)
		}

		for i, values := range combinations {
			title := catalog.VariantTitle(values)
			if taken[title] {
				continue
			}

			if len(input.Variants) == maxVariants {
				w.note(fmt.Sprintf("Slate only took the first %d variants.", maxVariants), name)

				return counts
			}

			taken[title] = true
			variant.OptionValues = values
			if i > 0 {
				variant.SKU, variant.Barcode = "", ""
			}

			variant.Downloads = w.files(name, v, before, title)

			input.Variants = append(input.Variants, variant)
			counts = append(counts, count)
		}
	}

	return counts
}

// files lists what a variant's customers download: the files in WooCommerce,
// and those that staff added in Slate.
func (w *wooImport) files(name string, v woocommerce.Product, before []catalog.Variant, title string) []catalog.Download {
	if !v.Downloadable {
		return nil
	}

	files := []catalog.Download{}

	for _, file := range v.Downloads {
		// Some plugins keep files elsewhere, behind a code instead of an address...
		if !strings.HasPrefix(file.URL, "http://") && !strings.HasPrefix(file.URL, "https://") {
			w.note("Some files that customers download aren't at a web address. Open the product in Slate and upload them.", name)

			continue
		}

		if slices.ContainsFunc(files, func(d catalog.Download) bool { return d.Source == file.URL }) {
			continue
		}

		files = append(files, catalog.Download{Name: cut(plain(file.Name), 200), Source: file.URL})
	}

	if v.DownloadLimit > 0 || v.DownloadExpiry > 0 {
		w.note("These limit how often or how long customers can download files. Slate doesn't, so they can for as long as the store is there.", name)
	}

	for _, old := range before {
		if catalog.VariantTitle(old.OptionValues) != title {
			continue
		}

		for _, file := range old.Downloads {
			if file.Source == "" {
				files = append(files, file)
			}
		}
	}

	return files
}

func cut(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}

	return text
}

// variant describes a simple product or a variation. Shared says that its
// count is that of the whole product.
func (w *wooImport) variant(ctx context.Context, name string, p, v woocommerce.Product) (variant catalog.Variant, count *int64, shared bool) {
	currency := store.From(ctx).Currency

	variant = catalog.Variant{
		SKU: v.SKU, Barcode: v.GlobalUniqueID, Price: amount(v.RegularPrice, currency), OptionValues: []string{},
		RequiresShipping: !v.Virtual, Taxable: cmp.Or(v.TaxStatus, p.TaxStatus) == "taxable",
	}

	if weight, err := strconv.ParseFloat(cmp.Or(v.Weight, p.Weight), 64); err == nil && weight > 0 {
		variant.WeightGrams = int64(math.Round(weight * w.grams))

		if w.grams == 0 {
			w.note("Slate doesn't know the unit of the weights in WooCommerce, so it left them out.", "")
		}
	}

	// A variation without its own SKU answers with the product's...
	if p.Type == "variable" && v.SKU == p.SKU {
		variant.SKU = ""
	}

	if v.OnSale && v.SalePrice != "" {
		before := variant.Price
		variant.Price, variant.CompareAtPrice = amount(v.SalePrice, currency), &before

		if ends := wooTime(v.DateOnSaleToGMT); ends != nil && ends.After(date.Now(ctx)) {
			w.note("These sales have an end date in WooCommerce. In Slate they last until you change the price.", name)
		}
	}

	if class := v.TaxClass; class != "" && class != "standard" && class != "parent" {
		w.note("Slate has no tax classes, so these are taxed like everything else.", name)
	}

	counted := v
	if shared = !bool(v.ManageStock) && bool(p.ManageStock); shared {
		counted = p
	}

	switch {
	case bool(counted.ManageStock) && (counted.Backorders == "" || counted.Backorders == "no"):
		variant.TrackInventory, count = true, new(int64)
		if counted.StockQuantity != nil {
			*count = int64(*counted.StockQuantity)
		}
	case bool(counted.ManageStock):
		w.note("These can be bought when they are out of stock, so Slate won't count their stock.", name)
	case v.StockStatus == "outofstock":
		variant.TrackInventory, count = true, new(int64)
	}

	return variant, count, shared
}

// combine lists the options that a variation stands for. WooCommerce leaves
// out the value of an attribute when any will do.
func combine(choices, chosen []woocommerce.Attribute) [][]string {
	combinations := [][]string{{}}

	for _, choice := range choices {
		values := choice.Options

		at := slices.IndexFunc(chosen, func(a woocommerce.Attribute) bool { return strings.EqualFold(a.Name, choice.Name) })
		if at >= 0 && chosen[at].Option != "" {
			value := plain(chosen[at].Option)
			if same := slices.IndexFunc(values, func(v string) bool { return strings.EqualFold(v, value) }); same >= 0 {
				value = values[same]
			}
			values = []string{value}
		}

		var longer [][]string
		for _, start := range combinations {
			for _, value := range values {
				if len(longer) <= maxVariants {
					longer = append(longer, append(slices.Clone(start), value))
				}
			}
		}
		combinations = longer
	}

	return combinations
}
