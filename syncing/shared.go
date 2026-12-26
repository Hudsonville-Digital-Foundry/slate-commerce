package syncing

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// SharedCode is a SKU or barcode that so many products have that Slate can't
// tell which ones are the same.
type SharedCode struct {
	Field connector.Field `json:"field"`
	Code  string          `json:"code"`
	Items []SharedItem    `json:"items"`
}

type SharedItem struct {
	Side
	Candidates []Side `json:"candidates"`
	// Likely is the variant whose title is by far the closest, or zero.
	Likely int64 `json:"likely"`
}

const isUnclear = "r.unclear <> '' and r.external_id is not null and not r.missing"

// CountUnclear counts the products that a person has to choose a match for.
func CountUnclear(ctx context.Context) (int, error) {
	return db.SelectOne[int](ctx, "select count(distinct sync_product_id) from sync_records r where "+isUnclear)
}

// SharedCodes lists the codes of products that couldn't be matched because
// several others have the same one. What is in stock comes first, because the
// rest can wait.
func SharedCodes(ctx context.Context, page pagination.Page) (*pagination.Paginator[SharedCode], error) {
	groups, err := db.Select[struct {
		Field     string
		RecordIDs []int64
		Total     int
	}](ctx, `
		select r.unclear as field, array_agg(r.id order by r.id) as record_ids, count(*) over () as total
		from sync_records r join sync_variants v on v.id = r.sync_variant_id
		left join lateral (select sum(l.quantity) as quantity from sync_levels l where l.sync_record_id = r.id) stock on true
		where `+isUnclear+`
		group by r.unclear, ltrim(lower(v.fields->>r.unclear), '0')
		order by bool_or(coalesce(stock.quantity, 0) > 0) desc, min(r.id) limit ? offset ?`, page.Size, page.Offset())
	if err != nil {
		return nil, err
	}

	codes, total := []SharedCode{}, 0

	for _, g := range groups {
		total = g.Total
		code := SharedCode{Field: connector.Field(g.Field), Items: []SharedItem{}}

		records, err := model.Query[models.SyncRecord]().WhereIn("id", g.RecordIDs).OrderBy("id").Get(ctx)
		if err != nil {
			return nil, err
		}

		for _, r := range records {
			item, err := sharedItem(ctx, r)
			if err != nil {
				return nil, err
			}

			code.Code = item.Fields[code.Field]
			code.Items = append(code.Items, item)
		}

		codes = append(codes, code)
	}

	return pagination.New(codes, total, page), nil
}

func sharedItem(ctx context.Context, r models.SyncRecord) (SharedItem, error) {
	field := connector.Field(r.Unclear)

	found, err := sharing(ctx, wanted{
		connectionID: r.SyncConnectionID, variantID: *r.SyncVariantID, productID: r.SyncProductID, variant: connector.Variant{Fields: r.Seen.V},
	}, field)
	if err != nil {
		return SharedItem{}, err
	}

	ids := []int64{*r.SyncVariantID}
	for _, m := range found {
		if m.Free {
			ids = append(ids, m.ID)
		}
	}

	sides, err := sidesOf(ctx, ids)
	if err != nil {
		return SharedItem{}, err
	}

	item := SharedItem{Side: sides[ids[0]], Candidates: []Side{}}
	for _, id := range ids[1:] {
		item.Candidates = append(item.Candidates, sides[id])
	}
	item.Likely = likely(item.Title, item.Candidates)

	return item, nil
}

const (
	// closeEnough is how much of two titles has to be the same for a guess, and
	// clearlyCloser how far the next one has to be behind.
	closeEnough   = 0.6
	clearlyCloser = 0.15
)

func likely(title string, candidates []Side) int64 {
	var id int64
	best, second := 0.0, 0.0

	for _, c := range candidates {
		switch score := alike(title, c.Title); {
		case score > best:
			id, best, second = c.VariantID, score, best
		case score > second:
			second = score
		}
	}

	if best < closeEnough || best-second < clearlyCloser {
		return 0
	}

	return id
}

// alike says which part of their words two titles have in common, from 0 to 1.
func alike(a, b string) float64 {
	ours, theirs := strings.Fields(plain(a)), strings.Fields(plain(b))
	left := map[string]int{}
	for _, word := range ours {
		left[word]++
	}

	common := 0
	for _, word := range theirs {
		if left[word] > 0 {
			left[word]--
			common++
		}
	}

	return 2 * float64(common) / float64(max(1, len(ours)+len(theirs)))
}
