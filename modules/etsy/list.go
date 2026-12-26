package etsy

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"maps"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

const (
	titleLength = 140
	skuLength   = 32
	mostTags    = 13
	tagLength   = 20
	// pictures is how many a listing gets. Etsy takes 20, and while new ones are
	// uploaded the old ones are still there.
	pictures = 10
)

// custom are the properties that Etsy has for options with a name of the
// seller's own.
var custom = []int64{513, 514, 516}

type amount struct {
	Amount   int64  `json:"amount"`
	Divisor  int64  `json:"divisor"`
	Currency string `json:"currency_code"`
}

func (a amount) decimal() string {
	return big.NewRat(a.Amount, max(a.Divisor, 1)).FloatString(2)
}

// List prepares a draft first, which shoppers can't see, and publishes it last.
// A listing that is for sale already is changed in place.
func (c *client) List(ctx context.Context, listing connector.Listing) (connector.Listed, error) {
	l, err := c.known(ctx, listing.Key)
	if err != nil {
		return connector.Listed{}, err
	}

	listed, err := c.list(ctx, &l, listing)
	if err = explain(err); isProblem(err) && l.ID != 0 && (l.State == draft || l.State == ready) {
		// The next attempt starts with the counts of that moment...
		l.State, l.Kept.V.Counts, l.Kept.V.Held = draft, nil, nil
		if stored := remember(ctx, &l); stored != nil {
			return listed, stored
		}
	}

	return listed, err
}

func (c *client) list(ctx context.Context, l *Listing, listing connector.Listing) (connector.Listed, error) {
	var listed connector.Listed

	if err := check(listing); err != nil {
		return listed, err
	}

	if l.State == ended {
		l.State = draft
	}
	fresh := l.State == draft || l.State == ready

	quantities := map[string]int64{}
	for _, v := range listing.Variants {
		quantities[v.SKU] = v.Quantity
	}

	if fresh && l.Kept.V.Counts == nil {
		if sum(quantities) == 0 {
			return listed, &connector.Problem{Message: "None are left to sell."}
		}
		l.Kept.V.Counts, l.Kept.V.Held = quantities, nil
	}

	prices := map[string]string{}
	for _, v := range listing.Variants {
		price, err := c.price(v.Price)
		if err != nil {
			return listed, err
		}
		prices[v.SKU] = price
	}
	l.Kept.V.Prices = prices

	fields, err := c.fields(ctx, listing)
	if err != nil {
		return listed, err
	}

	now, err := c.claim(ctx, l, listing, fields)
	if err != nil {
		return listed, err
	}

	if err := c.depict(ctx, l, connector.Split(listing.Images), fields); err != nil {
		return listed, err
	}

	// Something may have been sold until here...
	existing, err := c.inventory(ctx, l.ListingID)
	if err != nil && !missing(err) {
		return listed, err
	}
	shown := existing.shown()

	// What is no longer in the listing has a last count too.
	last := map[string]int64{}
	counts := l.offered(now.State, shown)

	if fresh && (l.State == draft || now.State != active) {
		counts = map[string]int64{}
		for sku, quantity := range quantities {
			if before, ok := l.Kept.V.Counts[sku]; ok {
				quantity = before
			}
			counts[sku] = quantity
		}
	} else {
		for sku, count := range counts {
			if _, ok := quantities[sku]; !ok {
				last[sku] = count
				delete(counts, sku)
			}
		}
		for sku, quantity := range quantities {
			if _, ok := counts[sku]; !ok {
				counts[sku] = quantity
			}
		}
	}

	structure := c.structure(listing)

	switch {
	case sum(counts) > 0:
		err = c.offer(ctx, l, now.State, structure, counts)
	case now.State == inactive:
		// Etsy wants at least one of something, which nobody can buy now...
		err = c.write(ctx, *l, structure, ones(counts))
	case now.State == active && len(last) > 0:
		return listed, &connector.Problem{Message: "Nothing would be left to sell in this listing. Add stock, or end the listing."}
	case !maps.Equal(ones(counts), ones(shown)):
		return listed, &connector.Problem{Message: "This is sold out on Etsy, which doesn't let Slate change its variants until there is stock again."}
	default:
		err = remember(ctx, l)
	}
	if err != nil {
		return listed, err
	}

	if err := c.illustrate(ctx, *l, listing); err != nil {
		return listed, err
	}
	if err := c.describeFurther(ctx, l, listing.Details); err != nil {
		return listed, err
	}

	product, levels := l.describe(counts)
	_, others := l.describe(last)

	return connector.Listed{
		ID: strconv.FormatInt(l.ListingID, 10), URL: listingURL(l.ListingID), Product: product, Levels: append(levels, others...),
	}, nil
}

func ones(counts map[string]int64) map[string]int64 {
	same := map[string]int64{}
	for sku := range counts {
		same[sku] = 1
	}

	return same
}

func listingURL(id int64) string {
	return "https://www.etsy.com/listing/" + strconv.FormatInt(id, 10)
}

func problem(format string, a ...any) error {
	return &connector.Problem{Message: fmt.Sprintf(format, a...)}
}

func check(listing connector.Listing) error {
	title := listing.Details.Title

	switch {
	case listing.Images == "":
		return problem("Etsy needs at least one picture.")
	case len([]rune(title)) > titleLength:
		return problem("The title has more than %d characters.", titleLength)
	case len(listing.Options) > len(custom):
		return problem("Etsy takes up to %d options, such as size and color. List the variants one by one.", len(custom))
	}

	for _, sign := range "%:&+" {
		if strings.Count(title, string(sign)) > 1 {
			return problem("Etsy allows %q only once in a title.", string(sign))
		}
	}
	for _, letter := range title {
		if !unicode.In(letter, unicode.L, unicode.M, unicode.Nd, unicode.P, unicode.Sm, unicode.Zs) && !strings.ContainsRune("™©®", letter) {
			return problem("Etsy doesn't allow %q in a title.", string(letter))
		}
	}

	most := 400
	if len(listing.Options) == 1 {
		most = 70
	}
	if len(listing.Variants) > most {
		return problem("Etsy takes up to %d variants with these options. List them one by one, or split the product.", most)
	}

	combinations := map[string]bool{}
	for _, v := range listing.Variants {
		if len(v.SKU) > skuLength {
			return problem("The SKU %s has more than %d characters, which is all that Etsy takes.", v.SKU, skuLength)
		}

		combination := []string{}
		if len(listing.Options) > 0 {
			for _, value := range v.OptionValues {
				combination = append(combination, strings.ToLower(unbracketed(value)))
			}
		}
		if key := strings.Join(combination, "\n"); combinations[key] {
			return problem("Etsy doesn't take parentheses, and without them two variants would have the same name. Rename %s.", strings.Join(v.OptionValues, " / "))
		} else {
			combinations[key] = true
		}
	}

	return nil
}

var (
	brackets = strings.NewReplacer("(", "", ")", "")
	lineEnds = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|h[1-6]|li|ul|ol|tr|blockquote)>`)
	bullets  = regexp.MustCompile(`(?i)<li[^>]*>`)
	tag      = regexp.MustCompile(`<[^>]*>`)
	spaces   = regexp.MustCompile(`[^\S\n]+`)
	blanks   = regexp.MustCompile(`\n\s*\n\s*`)
)

func unbracketed(text string) string {
	return strings.Join(strings.Fields(brackets.Replace(text)), " ")
}

// plain makes text of a description, because Etsy shows tags as they are.
func plain(description, fallback string) string {
	text := spaces.ReplaceAllString(strings.ReplaceAll(description, "\n", " "), " ")
	text = lineEnds.ReplaceAllStringFunc(text, func(end string) string {
		if lower := strings.ToLower(end); strings.HasPrefix(lower, "<br") || lower == "</li>" || lower == "</tr>" {
			return "\n"
		}

		return "\n\n"
	})
	text = html.UnescapeString(tag.ReplaceAllString(bullets.ReplaceAllString(text, "- "), ""))

	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(spaces.ReplaceAllString(line, " "))
	}

	return cmp.Or(strings.TrimSpace(blanks.ReplaceAllString(strings.Join(lines, "\n"), "\n\n")), fallback)
}

// fields puts what staff filled in the way that Etsy wants it.
func (c *client) fields(ctx context.Context, listing connector.Listing) (url.Values, error) {
	details := listing.Details

	fields := url.Values{
		"title": {details.Title}, "description": {plain(listing.Description, details.Title)}, "taxonomy_id": {details.CategoryID},
		"is_supply": {strconv.FormatBool(details.Specifics[supplySpecific] == yes)}, "type": {"physical"},
	}

	for _, required := range []struct{ field, value, missing string }{
		{"who_made", details.Specifics[whoSpecific], "Say who made it."},
		{"when_made", etsyPeriod(ctx, details.Specifics[whenSpecific]), "Say when it was made."},
		{"is_supply", details.Specifics[supplySpecific], "Say whether it's a finished product or a supply."},
		{"shipping_profile_id", details.Terms[shippingTerm], "Choose a shipping profile."},
		{"return_policy_id", details.Terms[returnTerm], "Choose a return policy."},
		{"readiness_state_id", details.Terms[processingTerm], "Choose a processing profile."},
	} {
		if required.value == "" {
			return nil, problem("%s", required.missing)
		}
		if required.field != "is_supply" {
			fields.Set(required.field, required.value)
		}
	}
	fields.Set("should_auto_renew", strconv.FormatBool(details.Terms[renewTerm] == yes))

	tags := several(details.Specifics[tagsSpecific])
	if len(tags) > mostTags {
		return nil, problem("Etsy takes up to %d tags.", mostTags)
	}
	for _, tag := range tags {
		if len([]rune(tag)) > tagLength {
			return nil, problem("The tag %q has more than %d characters.", tag, tagLength)
		}
	}
	fields.Set("tags", strings.Join(tags, ","))
	fields.Set("materials", strings.Join(several(details.Specifics[materialsSpecific]), ","))

	weight := int64(0)
	for _, v := range listing.Variants {
		weight = max(weight, v.Weight)
	}
	if weight > 0 {
		fields.Set("item_weight", strconv.FormatInt(weight, 10))
		fields.Set("item_weight_unit", "g")
	}

	return fields, nil
}

func several(text string) []string {
	found := []string{}
	for value := range strings.SplitSeq(text, ";") {
		// A comma would make two of it...
		if value = strings.TrimSpace(strings.ReplaceAll(value, ",", " ")); value != "" && !slices.Contains(found, value) {
			found = append(found, value)
		}
	}

	return found
}

// claim finds the listing at Etsy that belongs to what is listed: the one from
// before, one that staff hand over, or a new draft.
func (c *client) claim(ctx context.Context, l *Listing, listing connector.Listing, fields url.Values) (theirs, error) {
	asked := listing.Details.Specifics[existingSpecific]
	id, err := listingID(asked)
	if err != nil {
		return theirs{}, err
	}

	shop, err := c.shop(ctx)
	if err != nil {
		return theirs{}, err
	}

	if id != 0 && id != l.ListingID {
		if l.State != draft && l.State != ready {
			return theirs{}, problem("This is for sale in another Etsy listing already. End that one first.")
		}

		others, err := c.listings().WhereEq("listing_id", id).WhereNe("state", ended).Exists(ctx)
		if err != nil {
			return theirs{}, err
		}
		if others {
			return theirs{}, problem("Slate looks after that Etsy listing for another product already.")
		}

		l.ListingID, l.Kept.V.Images, l.Kept.V.Attributes = id, nil, nil
	}

	if l.ListingID != 0 {
		found, deleted, err := c.listing(ctx, l.ListingID)

		switch {
		case err != nil:
			return found, err
		case !deleted && strconv.FormatInt(found.ShopID, 10) != c.shopID:
			return found, problem("That Etsy listing belongs to another shop.")
		case !deleted:
			return found, remember(ctx, l)
		case id == l.ListingID:
			return found, problem("Etsy doesn't have the listing %d.", id)
		case l.State != draft && l.State != ready:
			return found, problem("This listing was deleted on Etsy. End it here first, and then list the product again.")
		}

		l.Kept.V.Images, l.Kept.V.Attributes = nil, nil
	}

	form := maps.Clone(fields)
	form.Set("quantity", "1")
	form.Set("price", l.Kept.V.Prices[listing.Variants[0].SKU])

	var created theirs
	if err := c.do(ctx, call{method: http.MethodPost, path: shop + "/listings", form: form}, &created); err != nil {
		return created, err
	}
	l.ListingID, created.State = created.ID, cmp.Or(created.State, draft)

	return created, remember(ctx, l)
}

var inAddress = regexp.MustCompile(`(?:^|/listing/|listings?/|/edit/)(\d+)`)

// listingID reads the address or the number of a listing.
func listingID(text string) (int64, error) {
	if text = strings.TrimSpace(text); text == "" {
		return 0, nil
	}

	if found := inAddress.FindStringSubmatch(text); found != nil {
		if id, err := strconv.ParseInt(found[1], 10, 64); err == nil && id > 0 {
			return id, nil
		}
	}

	return 0, problem("Enter the address of an Etsy listing, such as https://www.etsy.com/listing/123456789, or leave it empty.")
}

// depict uploads the pictures that Etsy doesn't have yet, and writes the fields
// together with the order of the pictures.
func (c *client) depict(ctx context.Context, l *Listing, addresses []string, fields url.Values) error {
	shop, err := c.shop(ctx)
	if err != nil {
		return err
	}

	addresses = addresses[:min(len(addresses), pictures)]
	fields = maps.Clone(fields)

	for {
		had, ids := maps.Clone(l.Kept.V.Images), map[string]int64{}
		order, reused := []int64{}, false

		for _, address := range addresses {
			id, ok := had[address]
			if reused = reused || ok; !ok {
				if id, err = c.upload(ctx, shop+l.path()+"/images", address); err != nil {
					return err
				}

				if l.Kept.V.Images == nil {
					l.Kept.V.Images = map[string]int64{}
				}
				l.Kept.V.Images[address] = id
				if err := remember(ctx, l); err != nil {
					return err
				}
			}

			if ids[address] = id; !slices.Contains(order, id) {
				order = append(order, id)
			}
		}

		if len(order) > 0 {
			fields.Set("image_ids", joined(order))
		}

		err := c.change(ctx, *l, fields)
		if err == nil {
			if len(order) > 0 {
				l.Kept.V.Images = ids
			}

			return remember(ctx, l)
		}

		// The seller may have deleted a picture at Etsy...
		if !reused || !isProblem(err) || !strings.Contains(strings.ToLower(err.Error()), "image") {
			return err
		}
		l.Kept.V.Images = nil
	}
}

func (c *client) upload(ctx context.Context, path, address string) (int64, error) {
	stored, err := images.Find(ctx, address)
	if err != nil {
		return 0, err
	}

	if stored == nil {
		fetched, err := catalog.FetchImage(ctx, address)
		if err != nil {
			return 0, problem("Slate couldn't get the picture at %s: %s", address, err)
		}
		stored = &fetched
	}

	photo, err := images.PhotoOf(ctx, *stored, 0, 0)
	if errors.Is(err, images.ErrUnreadable) {
		return 0, problem("One of the pictures is of a kind that Etsy doesn't take. Use a JPEG or PNG file.")
	}
	if err != nil {
		return 0, err
	}

	var uploaded struct {
		ID int64 `json:"listing_image_id"`
	}
	err = c.do(ctx, call{method: http.MethodPost, path: path, picture: photo.Contents}, &uploaded)

	return uploaded.ID, err
}

// structure is what shoppers can choose from, without the counts.
func (c *client) structure(listing connector.Listing) inventory {
	varies := custom[:len(listing.Options)]
	now := inventory{PriceOnProperty: varies, QuantityOnProperty: varies, SKUOnProperty: varies}

	readiness, _ := strconv.ParseInt(listing.Details.Terms[processingTerm], 10, 64)

	for _, v := range listing.Variants {
		p := product{SKU: v.SKU, Offerings: []offering{{Readiness: &readiness}}}
		for i, option := range listing.Options {
			p.Properties = append(p.Properties, property{
				ID: custom[i], Name: unbracketed(option), ValueIDs: []int64{}, Values: []string{unbracketed(v.OptionValues[i])},
			})
		}

		now.Products = append(now.Products, p)
	}

	return now
}

// illustrate connects the variants with their pictures.
func (c *client) illustrate(ctx context.Context, l Listing, listing connector.Listing) error {
	at := listing.Pictured()
	if at < 0 {
		return nil
	}

	now, err := c.inventory(ctx, l.ListingID)
	if err != nil {
		return err
	}

	shows := []values{}
	seen := map[int64]bool{}

	for _, v := range listing.Variants {
		imageID, ok := l.Kept.V.Images[v.Image]
		index := slices.IndexFunc(now.Products, func(p product) bool { return p.SKU == v.SKU && !p.Deleted })
		if !ok || index < 0 {
			continue
		}

		for _, p := range now.Products[index].Properties {
			if p.ID == custom[at] && len(p.ValueIDs) > 0 && !seen[p.ValueIDs[0]] {
				seen[p.ValueIDs[0]] = true
				shows = append(shows, values{"property_id": p.ID, "value_id": p.ValueIDs[0], "image_id": imageID})
			}
		}
	}

	shop, err := c.shop(ctx)
	if err != nil || len(shows) == 0 {
		return err
	}

	return c.do(ctx, call{method: http.MethodPost, path: shop + l.path() + "/variation-images", body: values{"variation_images": shows}}, nil)
}

// describeFurther writes the attributes of the category.
func (c *client) describeFurther(ctx context.Context, l *Listing, details connector.ListingDetails) error {
	chosen := map[string]string{}
	for id, value := range details.Specifics {
		if _, err := strconv.ParseInt(id, 10, 64); err == nil && value != "" {
			chosen[id] = value
		}
	}
	if len(chosen) == 0 && len(l.Kept.V.Attributes) == 0 {
		return nil
	}

	shop, err := c.shop(ctx)
	if err != nil {
		return err
	}
	path := shop + l.path() + "/properties/"

	attributes, err := c.attributes(ctx, details.CategoryID)
	if err != nil {
		return err
	}

	written := []string{}
	for _, attribute := range attributes {
		id := strconv.FormatInt(attribute.ID, 10)
		at := slices.IndexFunc(attribute.Values, func(v attributeValue) bool { return strconv.FormatInt(v.ID, 10) == chosen[id] })
		if at < 0 {
			continue
		}

		form := url.Values{"value_ids": {chosen[id]}, "values": {attribute.Values[at].Name}}
		if scale := attribute.Values[at].ScaleID; scale != nil {
			form.Set("scale_id", strconv.FormatInt(*scale, 10))
		}

		if err := c.do(ctx, call{method: http.MethodPut, path: path + id, form: form}, nil); err != nil {
			return err
		}
		written = append(written, id)
	}

	for _, id := range l.Kept.V.Attributes {
		if !slices.Contains(written, id) {
			if err := c.do(ctx, call{method: http.MethodDelete, path: path + id}, nil); err != nil && !missing(err) {
				return err
			}
		}
	}
	l.Kept.V.Attributes = written

	return remember(ctx, l)
}

// Unlist takes a listing off sale. It stays at Etsy as an inactive one, so that
// listing the product again keeps its address and favorites. What was sold until
// then still has to be counted.
func (c *client) Unlist(ctx context.Context, key string) ([]connector.Level, error) {
	l, err := c.known(ctx, key)
	if err != nil || l.ID == 0 || l.State == ended {
		return nil, err
	}

	levels, err := c.unlist(ctx, &l)

	return levels, explain(err)
}

func (c *client) unlist(ctx context.Context, l *Listing) ([]connector.Level, error) {
	now, deleted, err := c.listing(ctx, l.ListingID)
	if err != nil {
		return nil, err
	}

	var levels []connector.Level

	if !deleted {
		if now.State == active {
			if err := c.change(ctx, *l, url.Values{"state": {inactive}}); err != nil {
				return nil, err
			}
		}

		if l.State == live || l.State == ready && now.State == active || l.State == paused {
			last, err := c.inventory(ctx, l.ListingID)
			if err != nil {
				return nil, err
			}

			_, levels = l.describe(l.offered(now.State, last.shown()))
		}
	}

	l.State, l.Kept.V.Counts, l.Kept.V.Held = ended, nil, nil

	return levels, remember(ctx, l)
}

// Save writes prices, and the description and pictures of a listing. Everything
// else about it was chosen for Etsy, and only changes there when staff change
// it.
func (c *client) Save(ctx context.Context, change connector.ProductChange) (connector.Product, error) {
	saved, err := c.save(ctx, change)

	return saved, explain(err)
}

func (c *client) save(ctx context.Context, change connector.ProductChange) (connector.Product, error) {
	l, err := c.known(ctx, change.ID)
	if err != nil {
		return connector.Product{}, err
	}
	if l.State != live && l.State != paused {
		return connector.Product{}, problem(gone)
	}

	fields := url.Values{}
	if description, ok := change.Fields[connector.Description]; ok {
		fields.Set("description", plain(description, "-"))
	}

	shown, depicts := change.Fields[connector.Images]
	if depicts && shown == "" {
		return connector.Product{}, problem("Etsy needs at least one picture.")
	}

	if depicts || len(fields) > 0 {
		if err := c.depict(ctx, &l, connector.Split(shown), fields); err != nil {
			return connector.Product{}, err
		}
	}

	prices := maps.Clone(l.Kept.V.Prices)
	for _, v := range change.Variants {
		if ours, ok := v.Fields[connector.Price]; ok && prices[v.ID] != "" {
			if prices[v.ID], err = c.price(ours); err != nil {
				return connector.Product{}, err
			}
		}
	}

	if !maps.Equal(prices, l.Kept.V.Prices) {
		l.Kept.V.Prices = prices

		now, err := c.inventory(ctx, l.ListingID)
		if err != nil {
			return connector.Product{}, err
		}

		// Without any stock it can't be changed, and gets its price with the next
		// delivery...
		if counts := now.shown(); sum(counts) > 0 {
			if err := c.write(ctx, l, now, counts); err != nil {
				return connector.Product{}, err
			}
		}

		if err := remember(ctx, &l); err != nil {
			return connector.Product{}, err
		}
	}

	described, _ := l.describe(skusOf(prices))

	return described, nil
}

func skusOf(prices map[string]string) map[string]int64 {
	skus := map[string]int64{}
	for sku := range prices {
		skus[sku] = 0
	}

	return skus
}
