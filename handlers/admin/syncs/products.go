package syncs

import (
	"context"
	"fmt"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

type filters struct {
	Search string `json:"search"`
	Show   string `json:"show"`
}

// shown are the conditions behind the filter of the product list.
var shown = map[string]string{
	"waiting": `exists (select 1 from sync_records r where r.sync_product_id = sync_products.id and r.waiting <> '[]')
		or exists (select 1 from sync_levels l join sync_records r on r.id = l.sync_record_id where r.sync_product_id = sync_products.id and l.waiting)`,
	"refused": `exists (select 1 from sync_records r where r.sync_product_id = sync_products.id and (r.error <> '' or r.note <> ''))
		or exists (select 1 from sync_levels l join sync_records r on r.id = l.sync_record_id where r.sync_product_id = sync_products.id and l.error <> '')`,
	"alone": `(select count(distinct r.sync_connection_id) from sync_records r
		where r.sync_product_id = sync_products.id and r.external_id is not null and not r.missing) < 2`,
	"missing": `exists (select 1 from sync_records r where r.sync_product_id = sync_products.id and r.missing)`,
	"paused":  `paused`,
}

func IndexProducts(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	type query = *model.Builder[models.SyncProduct]

	condition, filtered := shown[f.Show]

	found, err := model.Query[models.SyncProduct]().
		When(filtered, func(q query) query { return q.WhereRaw(condition) }).
		When(f.Search != "", func(q query) query {
			return q.WhereRaw(`strpos(lower(fields->>'title'), lower(?)) > 0 or exists (
				select 1 from sync_variants v where v.sync_product_id = sync_products.id
					and (lower(v.fields->>'sku') = lower(?) or lower(v.fields->>'barcode') = lower(?)))`, f.Search, f.Search, f.Search)
		}).
		With("variants", "records").OrderByDesc("updated_at").OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	connections, err := model.Query[models.SyncConnection]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Sync/Products", inertia.Props{"products": found, "connections": connections, "filters": f})
}

type candidate struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	SKU         string `json:"sku"`
	Barcode     string `json:"barcode"`
	Connections string `json:"connections"`
}

func ShowProduct(r *web.Request) *web.Response {
	product, err := model.Query[models.SyncProduct]().With("variants", "records").FromRoute(r, "product")
	if err != nil {
		return web.Fail(err)
	}

	connections, err := model.Query[models.SyncConnection]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	variantIDs, recordIDs := make([]int64, len(product.Variants)), make([]int64, len(product.Records))
	for i, v := range product.Variants {
		variantIDs[i] = v.ID
	}
	for i, record := range product.Records {
		recordIDs[i] = record.ID
	}

	stocks, err := model.Query[models.SyncStock]().WhereIn("sync_variant_id", variantIDs).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	levels, err := model.Query[models.SyncLevel]().WhereIn("sync_record_id", recordIDs).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	locations, err := model.Query[models.SyncLocation]().WhereNotNull("sync_place_id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	places, err := model.Query[models.SyncPlace]().OrderBy("name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	changes, err := model.Query[models.SyncChange]().WhereEq("sync_product_id", product.ID).OrderByDesc("id").Limit(50).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	rules, err := model.Query[models.SyncRule]().Get(r)
	if err != nil {
		return web.Fail(err)
	}

	candidates, err := findCandidates(r, product.ID, r.URL.Query().Get("match"))
	if err != nil {
		return web.Fail(err)
	}

	selling, err := syncing.StandingsOf(r, product.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Sync/Product", inertia.Props{
		"selling": selling,
		"product": product, "connections": connections, "stocks": stocks, "levels": levels, "locations": locations,
		"places": places, "changes": changes, "rules": rules, "candidates": candidates,
	})
}

// findCandidates looks for variants of other products that may be the same.
func findCandidates(ctx context.Context, productID int64, text string) ([]candidate, error) {
	if text == "" {
		return []candidate{}, nil
	}

	return db.Select[candidate](ctx, `
		select v.id, coalesce(p.fields->>'title', '') as title, coalesce(v.fields->>'sku', '') as sku, coalesce(v.fields->>'barcode', '') as barcode,
			(select coalesce(string_agg(c.name, ', ' order by c.id), '') from sync_records r join sync_connections c on c.id = r.sync_connection_id
				where r.sync_variant_id = v.id and r.external_id is not null and not r.missing) as connections
		from sync_variants v join sync_products p on p.id = v.sync_product_id
		where v.sync_product_id <> ? and (strpos(lower(p.fields->>'title'), lower(?)) > 0 or lower(v.fields->>'sku') = lower(?) or lower(v.fields->>'barcode') = lower(?))
		order by title, v.id limit 20`, productID, text, text, text)
}

type productForm struct {
	Paused bool `json:"paused"`
}

func UpdateProduct(r *web.Request) *web.Response {
	product, err := model.FromRoute[models.SyncProduct](r, "product")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[productForm]()
	if err != nil {
		return web.Fail(err)
	}

	message := "This product syncs again."
	if f.Paused {
		message = "Slate leaves this product alone in every connection."
	}

	return respond.Saved(r, syncing.PauseProduct(r, product.ID, f.Paused), message)
}

// StoreRetry sends what failed again.
func StoreRetry(r *web.Request) *web.Response {
	product, err := model.FromRoute[models.SyncProduct](r, "product")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, syncing.Retry(r, product.ID), "Slate will try again in a moment.")
}

type matchForm struct {
	VariantID int64 `json:"variant_id"`
	OtherID   int64 `json:"other_id"`
}

// IndexMatches lists products that are probably the same.
func IndexMatches(r *web.Request) *web.Response {
	suggestions, err := syncing.Suggestions(r, r.Page(pairsAtOnce))
	if err != nil {
		return web.Fail(err)
	}

	unclear, err := syncing.CountUnclear(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Sync/Matches", inertia.Props{"suggestions": suggestions, "unclear": unclear})
}

const pairsAtOnce = 50

type pairsForm struct {
	Pairs []syncing.Pair `json:"pairs"`
}

func (f *pairsForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Pairs, rule.Required.Message("Choose at least one pair."), rule.Max(2*pairsAtOnce)))
}

// StoreSuggested says that the products of each pair are the same.
func StoreSuggested(r *web.Request) *web.Response {
	f, err := r.Validate[pairsForm]()
	if err != nil {
		return web.Fail(err)
	}

	matched, err := syncing.MatchAll(r, f.Pairs)

	message := "Matched. From now on these are the same."
	if left := len(f.Pairs) - matched; left > 0 {
		message = fmt.Sprintf("%d of %d matched. The others changed since you opened this page, so look at them again.", matched, len(f.Pairs))
	}

	return respond.Moved(r, err, "/admin/sync/matches", message)
}

// StoreDistinct says that the products of each pair aren't the same.
func StoreDistinct(r *web.Request) *web.Response {
	f, err := r.Validate[pairsForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, syncing.KeepApart(r, f.Pairs), "/admin/sync/matches", "Slate won't suggest these again.")
}

// StoreMatch says that two variants are the same.
func StoreMatch(r *web.Request) *web.Response {
	f, err := r.JSON[matchForm]()
	if err != nil {
		return web.Fail(err)
	}

	id, err := syncing.Match(r, f.VariantID, f.OtherID)

	return respond.Moved(r, err, "/admin/sync/products/"+strconv.FormatInt(id, 10), "Matched. From now on these are the same.")
}

// IndexShared lists products that share a code with several others.
func IndexShared(r *web.Request) *web.Response {
	codes, err := syncing.SharedCodes(r, r.Page(codesAtOnce))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Sync/Shared", inertia.Props{"codes": codes})
}

const codesAtOnce = 25

type sharedForm struct {
	Same      []syncing.Pair `json:"same"`
	Different []syncing.Pair `json:"different"`
}

func (f *sharedForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Same, rule.Max(1000)), rule.Field(&f.Different, rule.Max(5000)))
}

// StoreShared takes in which of the products that share a code are the same.
func StoreShared(r *web.Request) *web.Response {
	f, err := r.Validate[sharedForm]()
	if err != nil {
		return web.Fail(err)
	}

	matched, err := syncing.Choose(r, f.Same, f.Different)

	message := "Saved."
	if left := len(f.Same) - matched; left > 0 {
		message = fmt.Sprintf("%d of %d matched. The others changed since you opened this page, so look at them again.", matched, len(f.Same))
	}

	return respond.Moved(r, err, "/admin/sync/matches/shared", message)
}

type separateForm struct {
	ProductID    int64  `json:"product_id"`
	ConnectionID int64  `json:"connection_id"`
	ExternalID   string `json:"external_id"`
}

// StoreSeparate undoes a match.
func StoreSeparate(r *web.Request) *web.Response {
	f, err := r.JSON[separateForm]()
	if err != nil {
		return web.Fail(err)
	}

	id, err := syncing.Separate(r, f.ProductID, f.ConnectionID, f.ExternalID)

	return respond.Moved(r, err, "/admin/sync/products/"+strconv.FormatInt(id, 10), "These are two products again.")
}
