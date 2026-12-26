package syncing

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Side is one of two products that may be the same.
type Side struct {
	ProductID   int64            `json:"product_id"`
	VariantID   int64            `json:"variant_id"`
	Title       string           `json:"title"`
	Fields      connector.Fields `json:"fields"`
	Connections string           `json:"connections"`
	// Stock is nil when none of the connections counts it.
	Stock *int64 `json:"stock"`
}

// Suggestion is a pair of products that are probably the same.
type Suggestion struct {
	One   Side `json:"one"`
	Other Side `json:"other"`
}

// sameTitles finds two products with the same title in different systems. A
// title that three products have says too little, and so do titles of products
// whose barcodes differ.
const sameTitles = `
	with variants as (
		select sync_product_id, count(*) as variants, min(id) as id, min(fields->>'price') as price,
			min(nullif(ltrim(lower(fields->>'barcode'), '0'), '')) as barcode
		from sync_variants group by sync_product_id
	), products as (
		select p.id, btrim(regexp_replace(regexp_replace(lower(p.fields->>'title'), '[''’]', '', 'g'), '[^[:alnum:]]+', ' ', 'g')) as title,
			v.id as variant_id, v.variants, v.price, v.barcode
		from sync_products p join variants v on v.sync_product_id = p.id
	), pairs as (
		select title, min(id) as one, max(id) as other, (array_agg(variant_id order by id))[1] as one_variant,
			(array_agg(variant_id order by id))[2] as other_variant, coalesce(min(price) = max(price) and count(price) = 2, false) as same_price
		from products where title <> ''
		group by title having count(*) = 2 and max(variants) = 1 and count(distinct barcode) < 2
	), linked as not materialized (
		select sync_product_id, sync_connection_id from sync_records
		where sync_variant_id is not null and external_id is not null and not missing
	), suggested as (
		select * from pairs
		where exists (select 1 from linked where sync_product_id = one) and exists (select 1 from linked where sync_product_id = other)
			and not exists (
				select 1 from linked a join linked b on b.sync_connection_id = a.sync_connection_id
				where a.sync_product_id = one and b.sync_product_id = other
			)
			and not exists (select 1 from sync_distinct_products d where d.sync_product_id = one and d.other_product_id = other)
	)`

// Suggestions lists products that are in different systems and have the same
// title, but nothing else that says they are the same. A person decides.
func Suggestions(ctx context.Context, page pagination.Page) (*pagination.Paginator[Suggestion], error) {
	pairs, err := db.Select[struct {
		OneVariant   int64
		OtherVariant int64
		Total        int
	}](ctx, sameTitles+`
		select one_variant, other_variant, count(*) over () as total from suggested
		order by same_price desc, title, one limit ? offset ?`, page.Size, page.Offset())
	if err != nil {
		return nil, err
	}

	total, ids := 0, make([]int64, 0, 2*len(pairs))
	for _, p := range pairs {
		total, ids = p.Total, append(ids, p.OneVariant, p.OtherVariant)
	}

	sides, err := sidesOf(ctx, ids)
	if err != nil {
		return nil, err
	}

	suggestions := make([]Suggestion, len(pairs))
	for i, p := range pairs {
		suggestions[i] = Suggestion{One: sides[p.OneVariant], Other: sides[p.OtherVariant]}
	}

	return pagination.New(suggestions, total, page), nil
}

func sidesOf(ctx context.Context, variantIDs []int64) (map[int64]Side, error) {
	found, err := db.Select[struct {
		ID          int64
		ProductID   int64
		Title       string
		Fields      db.JSON[connector.Fields]
		Connections string
		Stock       *int64
	}](ctx, `
		select v.id, p.id as product_id, coalesce(p.fields->>'title', '') as title, v.fields,
			(select coalesce(string_agg(c.name, ', ' order by c.id), '') from sync_records r join sync_connections c on c.id = r.sync_connection_id
				where r.sync_variant_id = v.id and r.external_id is not null and not r.missing) as connections,
			coalesce(
				(select sum(s.quantity) from sync_stocks s where s.sync_variant_id = v.id),
				(select sum(l.quantity) from sync_levels l join sync_records r on r.id = l.sync_record_id where r.sync_variant_id = v.id)
			)::bigint as stock
		from sync_variants v join sync_products p on p.id = v.sync_product_id
		where v.id = any(?)`, variantIDs)
	if err != nil {
		return nil, err
	}

	sides := make(map[int64]Side, len(found))
	for _, f := range found {
		sides[f.ID] = Side{
			ProductID: f.ProductID, VariantID: f.ID, Title: f.Title, Fields: known(f.Fields.V), Connections: f.Connections, Stock: f.Stock,
		}
	}

	return sides, nil
}

// Pair names two variants.
type Pair struct {
	VariantID int64 `json:"variant_id"`
	OtherID   int64 `json:"other_id"`
}

// MatchAll matches many pairs and returns how many it could. A pair may have
// changed since someone looked at it, so one that doesn't fit is left out.
func MatchAll(ctx context.Context, pairs []Pair) (int, error) {
	matched := 0

	for _, p := range pairs {
		_, err := Match(ctx, p.VariantID, p.OtherID)
		_, refused := errors.AsType[*Problem](err)

		switch {
		case refused || db.IsNotFound(err):
		case err != nil:
			return matched, err
		default:
			matched++
		}
	}

	return matched, nil
}

// KeepApart notes that the products of these pairs aren't the same, so that
// they aren't suggested again.
func KeepApart(ctx context.Context, pairs []Pair) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, p := range pairs {
			_, err := db.Exec(ctx, `
				insert into sync_distinct_products (sync_product_id, other_product_id, created_at, updated_at)
				select min(sync_product_id), max(sync_product_id), now(), now() from sync_variants where id = any(?)
				having count(distinct sync_product_id) = 2
				on conflict do nothing`, []int64{p.VariantID, p.OtherID})
			if err != nil {
				return err
			}
		}

		return nil
	})
}

// takeLevels takes the last known counts away from records that move to
// another variant, so that they can be counted again for that one. When it
// isn't clear what a connection has at the moment, it has to be read again.
func takeLevels(ctx context.Context, records []*models.SyncRecord) (counts map[int64][]connector.Level, unclear []int64, err error) {
	counts, unclear = map[int64][]connector.Level{}, []int64{}

	for _, r := range records {
		levels, err := db.Select[struct {
			ExternalID string
			Quantity   *int64
			Sending    *int64
			SentAt     *time.Time
		}](ctx, `
			select o.external_id, l.quantity, l.sending, l.sent_at
			from sync_levels l join sync_locations o on o.id = l.sync_location_id where l.sync_record_id = ?`, r.ID)
		if err != nil {
			return nil, nil, err
		}

		if _, err := model.Query[models.SyncLevel]().WhereEq("sync_record_id", r.ID).Delete(ctx); err != nil {
			return nil, nil, err
		}

		known, isClear := []connector.Level{}, true
		for _, l := range levels {
			if l.Sending != nil || l.SentAt != nil && date.Now(ctx).Sub(*l.SentAt) < settling {
				isClear = false
			}

			if l.Quantity != nil {
				known = append(known, connector.Level{VariantID: value(r.ExternalID), LocationID: l.ExternalID, Quantity: *l.Quantity})
			}
		}

		if isClear {
			counts[r.SyncConnectionID] = known
		} else {
			unclear = append(unclear, r.SyncConnectionID)
		}
	}

	return counts, unclear, nil
}

// countAgain counts records that moved to another variant.
func (e *engine) countAgain(ctx context.Context, counts map[int64][]connector.Level, unclear []int64) error {
	for connectionID, levels := range counts {
		if _, err := e.count(ctx, connectionID, levels); err != nil {
			return err
		}
	}

	_, err := model.Query[models.SyncConnection]().WhereIn("id", unclear).Update(ctx, afresh(db.Values{"due_at": date.Now(ctx)}))

	return err
}
