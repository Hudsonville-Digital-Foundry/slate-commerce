package importer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func (j *job) products(ctx context.Context, rows []row) error {
	if err := require(rows, "url handle", "handle", "title"); err != nil {
		return err
	}

	location, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").First(ctx)
	if err != nil {
		return err
	}

	last := ""
	handle := func(r row) string {
		// Rows for more variants or images may leave out everything but the handle...
		last = cmp.Or(catalog.Handle(r.get("url handle", "handle")), catalog.Handle(r.get("title")), last)

		return last
	}

	for _, group := range groups(rows, handle) {
		err := db.Transaction(ctx, func(ctx context.Context) error { return j.product(ctx, group, location) })

		if problem, ok := errors.AsType[*rowProblem](err); ok {
			j.Skipped++
			j.problem(problem.row, "%s", problem.message)
		} else if problem, ok := errors.AsType[*catalog.Problem](err); ok {
			j.Skipped++
			j.problem(group[0], "%s", problem.Message)
		} else if err != nil {
			return err
		}
	}

	return nil
}

type rowProblem struct {
	row     row
	message string
}

func (p *rowProblem) Error() string { return p.message }

func (j *job) product(ctx context.Context, rows []row, location models.Location) error {
	first := rows[0]
	handle := cmp.Or(catalog.Handle(first.get("url handle", "handle")), catalog.Handle(first.get("title")))

	input, err := existing(ctx, handle)
	if err != nil {
		return err
	}

	created := input.ID == 0
	describe(&input, first)

	stock, err := variants(ctx, &input, rows, j)
	if err != nil {
		return err
	}

	images(&input, rows)
	variantImages(&input, rows)

	if title := first.get("collection"); title != "" {
		collection, err := catalog.Collection(ctx, catalog.Handle(title), title)
		if err != nil {
			return err
		}

		if !slices.Contains(input.CollectionIDs, collection.ID) {
			input.CollectionIDs = append(input.CollectionIDs, collection.ID)
		}
	}

	saved, err := catalog.Save(ctx, input)
	if err != nil {
		return err
	}

	if err := j.stock(ctx, saved.ID, stock, location); err != nil {
		return err
	}

	j.count(created)

	return nil
}

func (j *job) stock(ctx context.Context, productID int64, counts []*int64, location models.Location) error {
	ids, err := models.Kept[models.Variant]().WhereEq("product_id", productID).OrderBy("position").Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}

	for i, id := range ids {
		if i >= len(counts) || counts[i] == nil {
			continue
		}

		// Shopify counts what is available, which leaves out units promised to orders...
		key := fmt.Sprintf("import:%d:%d", j.ID, id)
		if err := inventory.SetAvailable(ctx, *counts[i], inventory.Movement{
			VariantID: id, LocationID: location.ID, Reason: "imported", Source: "import", Key: key,
		}); err != nil {
			return err
		}
	}

	return nil
}

// existing describes the product as it is now, so that columns the file
// doesn't have stay as they are.
func existing(ctx context.Context, handle string) (catalog.Product, error) {
	product, err := models.Kept[models.Product]().WhereEq("handle", handle).With("media.stored_image", "variants.downloads", "collections").First(ctx)
	if db.IsNotFound(err) {
		return catalog.Product{Handle: handle, Status: models.ProductActive, Metafields: map[string]string{}, CollectionIDs: []int64{}}, nil
	}
	if err != nil {
		return catalog.Product{}, err
	}

	sold, err := models.Kept[models.Product]().WhereEq("id", product.ID).Scope(models.SoldIn(store.From(ctx).ID)).Exists(ctx)
	if err == nil && !sold {
		err = &catalog.Problem{Field: "handle", Message: "Another store has a product with the handle " + handle + ". Give one of them another handle."}
	}

	return catalog.Describe(product), err
}

func describe(input *catalog.Product, r row) {
	set := func(target *string, columns ...string) {
		if value, ok := r.find(columns...); ok {
			*target = value
		}
	}

	set(&input.Title, "title")
	set(&input.Description, "description", "body (html)")
	set(&input.Vendor, "vendor")
	set(&input.ProductType, "type")
	set(&input.SEOTitle, "seo title")
	set(&input.SEODescription, "seo description")

	if condition := strings.ToLower(r.get("condition", "google shopping / condition")); condition != "" {
		input.Condition = &condition
	}

	if tags, ok := r.find("tags"); ok {
		input.Tags = list(tags)
	}

	if status := strings.ToLower(r.get("status")); status != "" {
		input.Status = status
	} else if published, ok := r.find("published on online store", "published"); ok && !yes(published) {
		input.Status = models.ProductDraft
	}

	for column, value := range r.values {
		if match := metafieldColumn.FindStringSubmatch(column); match != nil && value != "" {
			if input.Metafields == nil {
				input.Metafields = map[string]string{}
			}
			input.Metafields[match[1]] = value
		}
	}
}

var metafieldColumn = regexp.MustCompile(`\(product\.metafields\.([^)]+)\)$`)

func variants(ctx context.Context, input *catalog.Product, rows []row, j *job) ([]*int64, error) {
	first := rows[0]

	if _, ok := first.find("price", "variant price"); !ok && input.ID != 0 {
		return nil, nil
	}

	input.Options = nil
	for n := 1; n <= 3; n++ {
		name := first.get(fmt.Sprintf("option%d name", n))
		value := first.get(fmt.Sprintf("option%d value", n))

		if name != "" && value != "" && !strings.EqualFold(value, "Default Title") {
			input.Options = append(input.Options, name)
		}
	}

	before := input.Variants
	input.Variants = nil

	var counts []*int64

	for i, r := range rows {
		values := []string{}
		for n := range input.Options {
			values = append(values, r.get(fmt.Sprintf("option%d value", n+1)))
		}

		// The other rows of a product may only add an image...
		if i > 0 && (len(values) == 0 || values[0] == "") {
			continue
		}

		variant := catalog.Variant{RequiresShipping: true, Taxable: true}
		if at := slices.IndexFunc(before, func(v catalog.Variant) bool { return slices.Equal(v.OptionValues, values) }); at >= 0 {
			variant = before[at]
		}

		variant.OptionValues = values

		count, err := variantRow(ctx, &variant, r, j)
		if err != nil {
			return nil, err
		}

		input.Variants = append(input.Variants, variant)
		counts = append(counts, count)
	}

	return counts, nil
}

func variantRow(ctx context.Context, v *catalog.Variant, r row, j *job) (count *int64, err error) {
	currency := store.From(ctx).Currency

	if v.Price, err = money.Parse(cmp.Or(r.get("price", "variant price"), "0"), currency); err != nil {
		return nil, &rowProblem{r, "price: " + err.Error() + "."}
	}

	if text, ok := r.find("compare-at price", "variant compare at price"); ok {
		v.CompareAtPrice = nil

		if text != "" {
			amount, err := money.Parse(text, currency)
			if err != nil {
				return nil, &rowProblem{r, "compare-at price: " + err.Error() + "."}
			}

			v.CompareAtPrice = &amount
		}
	}

	if text, ok := r.find("cost per item"); ok {
		v.Cost = catalog.Cost{Set: true}

		if text != "" {
			amount, err := money.Parse(text, currency)
			if err != nil {
				return nil, &rowProblem{r, "cost per item: " + err.Error() + "."}
			}

			v.Cost.Amount = &amount
		}
	}

	if sku, ok := r.find("sku", "variant sku"); ok {
		v.SKU = strings.TrimPrefix(sku, "'")
	}

	if text := r.get("weight value (grams)", "variant grams"); text != "" {
		grams, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return nil, &rowProblem{r, fmt.Sprintf("the weight %q isn't a number.", text)}
		}

		v.WeightGrams = int64(math.Round(grams))
	}

	if barcode, ok := r.find("barcodes", "barcode", "variant barcode"); ok {
		v.Barcode = firstBarcode(barcode)
	}

	if text := r.get("requires shipping", "variant requires shipping"); text != "" {
		v.RequiresShipping = yes(text)
	}

	if text := r.get("charge tax", "variant taxable"); text != "" {
		v.Taxable = yes(text)
	}

	if tracker, ok := r.find("inventory tracker", "variant inventory tracker"); ok {
		v.TrackInventory = tracker != ""
	}

	if v.TrackInventory && strings.EqualFold(r.get("continue selling when out of stock", "variant inventory policy"), "continue") {
		v.TrackInventory = false
		j.problem(r, "%s keeps selling when it runs out, so Slate won't count its stock.", cmp.Or(v.SKU, r.get("title"), "This variant"))
	}

	if text := r.get("inventory quantity", "variant inventory qty"); text != "" && v.TrackInventory {
		quantity, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, &rowProblem{r, fmt.Sprintf("the inventory quantity %q isn't a whole number.", text)}
		}

		return &quantity, nil
	}

	return nil, nil
}

// firstBarcode reads "gtin:0123;0456", of which Slate keeps one.
func firstBarcode(text string) string {
	barcode, _, _ := strings.Cut(strings.TrimPrefix(text, "'"), ";")
	if _, value, typed := strings.Cut(barcode, ":"); typed {
		barcode = value
	}

	return strings.TrimSpace(barcode)
}

func images(input *catalog.Product, rows []row) {
	if _, ok := rows[0].find("product image url", "image src"); !ok {
		return
	}

	type placed struct {
		catalog.Medium
		position int
	}

	var found []placed
	for _, r := range rows {
		url := r.get("product image url", "image src")
		if url == "" || slices.ContainsFunc(found, func(p placed) bool { return p.URL == url }) {
			continue
		}

		position, err := strconv.Atoi(r.get("image position"))
		if err != nil {
			position = len(found) + 1
		}

		found = append(found, placed{catalog.Medium{URL: url, Alt: r.get("image alt text")}, position})
	}

	slices.SortStableFunc(found, func(a, b placed) int { return cmp.Compare(a.position, b.position) })

	pictures := []catalog.Medium{}
	for _, p := range found {
		pictures = append(pictures, p.Medium)
	}
	input.SetPictures(pictures)
}

// variantImages gives variants the images that the file names for them, and
// adds those to the product's own when they are missing there.
func variantImages(input *catalog.Product, rows []row) {
	for _, r := range rows {
		url, ok := r.find("variant image url", "variant image")
		if !ok {
			break
		}

		values := []string{}
		for n := range input.Options {
			values = append(values, r.get(fmt.Sprintf("option%d value", n+1)))
		}

		at := slices.IndexFunc(input.Variants, func(v catalog.Variant) bool { return slices.Equal(v.OptionValues, values) })
		// The other rows of a product without options only add images...
		if at < 0 || len(values) == 0 && r.line != rows[0].line {
			continue
		}

		input.Variants[at].ImageURL = url
		if url != "" && !slices.ContainsFunc(input.Media, func(i catalog.Medium) bool { return i.URL == url }) {
			input.Media = append(input.Media, catalog.Medium{URL: url})
		}
	}

	input.KeepImages()
}

func (j *job) inventory(ctx context.Context, rows []row) error {
	if err := require(rows, "location"); err != nil {
		return err
	}

	locations := map[string]int64{}

	for _, r := range rows {
		name := r.get("location")
		text := cmp.Or(r.get("on hand (new)"), r.get("on hand (current)"), r.get("on hand"))

		if text == "" || strings.EqualFold(text, "not stocked") {
			continue
		}

		count, err := strconv.ParseInt(text, 10, 64)
		if err != nil || name == "" {
			j.Skipped++
			j.problem(r, "it needs a location and a whole number on hand.")

			continue
		}

		variantID, err := findVariant(ctx, r)
		if err != nil {
			return err
		}

		if variantID == 0 {
			j.Skipped++
			j.problem(r, "there is no variant like %s in Slate. Import the products first.", cmp.Or(r.get("sku"), r.get("handle"), r.get("title")))

			continue
		}

		if locations[name] == 0 {
			location, err := models.Kept[models.Location]().WhereEq("name", name).First(ctx)
			if db.IsNotFound(err) {
				location = models.Location{Name: name, SellsOnline: true, Position: len(locations)}
				err = model.Create(ctx, &location)
			}
			if err != nil {
				return err
			}
			locations[name] = location.ID
		}

		key := fmt.Sprintf("import:%d:%d:%d", j.ID, variantID, locations[name])
		if err := inventory.SetOnHand(ctx, count, inventory.Movement{
			VariantID: variantID, LocationID: locations[name], Reason: "imported", Source: "import", Key: key,
		}); err != nil {
			return err
		}

		j.Updated++
	}

	return nil
}

func findVariant(ctx context.Context, r row) (int64, error) {
	var values []string
	for n := 1; n <= 3; n++ {
		value := r.get(fmt.Sprintf("option %d value", n), fmt.Sprintf("option%d value", n))
		if value != "" && !strings.EqualFold(value, "Default Title") {
			values = append(values, value)
		}
	}

	query := models.Kept[models.Variant]()
	if handle := catalog.Handle(r.get("handle", "url handle")); handle != "" {
		query = query.WhereRelationEq("product", "handle", handle).WhereEq("title", catalog.VariantTitle(values))
	} else {
		query = query.WhereEq("sku", r.get("sku")).WhereNe("sku", "")
	}

	ids, err := query.Limit(2).Pluck[int64](ctx, "id")
	if err != nil || len(ids) != 1 {
		return 0, err
	}

	return ids[0], nil
}
