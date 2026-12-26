package syncing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// shortestBarcode is how many digits a barcode has at least without the zeros
// it starts with.
const shortestBarcode = 8

// wanted is a variant of a connection whose counterpart is looked for.
type wanted struct {
	connectionID int64
	// variantID and productID are zero for a variant that isn't synced yet.
	variantID, productID int64
	title                string
	variant              connector.Variant
}

// doubt says why a variant couldn't be matched. The field is set when a person
// can choose from several.
type doubt struct{ message, field string }

type match struct {
	ID            int64
	SyncProductID int64
	Title         string
	OptionValues  db.JSON[[]string]
	Price         string
	// Holder is the title of what the connection has matched with it already.
	Holder string
	// Free is false when a connection has both, or staff said that they aren't
	// the same.
	Free bool
}

// sharing finds the variants that have the same code as a wanted one.
func sharing(ctx context.Context, w wanted, field connector.Field) ([]match, error) {
	code := strings.TrimSpace(w.variant.Fields[field])
	compares := "lower(%s)"

	// Some systems drop the zeros that a barcode starts with, or add one.
	// Short codes are often made up by the store, where 012 isn't 12.
	if field == connector.Barcode && len(strings.TrimLeft(code, "0")) >= shortestBarcode {
		compares = "ltrim(lower(%s), '0')"
	}

	return db.Select[match](ctx, `
		select v.id, v.sync_product_id, coalesce(p.fields->>'title', '') as title, v.option_values, coalesce(v.fields->>'price', '') as price,
			coalesce((
				select t.seen->>'title' from sync_records t
				where t.sync_product_id = v.sync_product_id and t.sync_connection_id = ? and t.sync_variant_id is null and not t.missing limit 1
			), '') as holder,
			not exists (
				select 1 from sync_records r
				where r.sync_variant_id = v.id and r.external_id is not null and not r.missing and (r.sync_connection_id = ? or exists (
					select 1 from sync_records own where own.sync_variant_id = ? and own.sync_connection_id = r.sync_connection_id
						and own.external_id is not null and not own.missing
				))
			) and not exists (
				select 1 from sync_distinct_products d
				where d.sync_product_id = least(v.sync_product_id, ?) and d.other_product_id = greatest(v.sync_product_id, ?)
			) as free
		from sync_variants v join sync_products p on p.id = v.sync_product_id
		where v.id <> ? and `+fmt.Sprintf(compares, "v.fields->>'"+string(field)+"'")+" = "+fmt.Sprintf(compares, "?")+`
		order by free desc, v.id limit 20`,
		w.connectionID, w.connectionID, w.variantID, w.productID, w.productID, w.variantID, code)
}

// match finds the variant that another connection has with the same SKU or
// barcode. When several have it, the title decides, and then the price. When
// those don't either, a person has to choose.
func (e *engine) match(ctx context.Context, w wanted, taken map[int64]bool) (*match, doubt, error) {
	for _, by := range []struct {
		field connector.Field
		name  string
	}{{connector.SKU, "SKU"}, {connector.Barcode, "barcode"}} {
		code := strings.TrimSpace(w.variant.Fields[by.field])
		if code == "" {
			continue
		}

		found, err := sharing(ctx, w, by.field)
		if err != nil {
			return nil, doubt{}, err
		}
		if len(found) == 0 {
			continue
		}

		free := slices.DeleteFunc(slices.Clone(found), func(m match) bool { return !m.Free || taken[m.ID] })
		title := plain(w.title)

		if len(free) == 0 {
			if by.field == connector.SKU {
				return nil, doubt{message: fmt.Sprintf(
					"Several products have the SKU %s, so this one wasn't matched. Give each its own SKU, or match it by hand.", code)}, nil
			}

			// Different products often share a barcode, such as a new and a used
			// copy, or the issues of a comic. That is no problem by itself, unless
			// another one was matched with what looks like this one.
			for _, m := range found {
				if title != "" && plain(m.Title) == title && m.Holder != "" && plain(m.Holder) != title {
					return nil, doubt{message: fmt.Sprintf("“%s” has the same barcode, and was matched with what looks like this product.", m.Holder)}, nil
				}
			}

			return nil, doubt{}, nil
		}

		if len(found) == 1 {
			return &free[0], doubt{}, nil
		}

		options := plain(strings.Join(w.variant.OptionValues, " "))
		same := slices.DeleteFunc(slices.Clone(free), func(m match) bool {
			return title == "" || plain(m.Title) != title || plain(strings.Join(m.OptionValues.V, " ")) != options
		})
		if len(same) > 1 {
			same = slices.DeleteFunc(same, func(m match) bool { return m.Price != w.variant.Fields[connector.Price] })
		}
		if len(same) == 1 {
			return &same[0], doubt{}, nil
		}

		return nil, doubt{
			message: fmt.Sprintf("Several products have the %s %s, and their titles don't say which one this is. Choose it under Matches.", by.name, code),
			field:   string(by.field),
		}, nil
	}

	return nil, doubt{}, nil
}

// plain leaves out what people write differently in the same title.
func plain(title string) string {
	title = strings.NewReplacer("'", "", "’", "").Replace(strings.ToLower(title))

	return strings.Join(strings.FieldsFunc(title, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
}

// retry looks again for the counterparts of records that couldn't be matched
// before, or whose SKU or barcode is another one now. It stops at the first
// one it finds, and reports that, because the other records may belong to
// another product then.
func (e *engine) retry(ctx context.Context, records []models.SyncRecord, theirs connector.Product) (bool, error) {
	for _, v := range theirs.Variants {
		at := slices.IndexFunc(records, func(r models.SyncRecord) bool { return r.SyncVariantID != nil && value(r.ExternalID) == v.ID })
		if at < 0 {
			continue
		}

		r := records[at]
		if r.Note == "" && !isNew(r, v, connector.SKU) && !isNew(r, v, connector.Barcode) {
			continue
		}

		// Slate has a copy of everything, so that says nothing...
		matched, err := db.SelectOne[bool](ctx, `
			select exists (
				select 1 from sync_records r join sync_connections c on c.id = r.sync_connection_id
				where r.sync_variant_id = ? and r.sync_connection_id <> ? and r.external_id is not null and not r.missing and c.connector <> ?
			)`, *r.SyncVariantID, r.SyncConnectionID, SlateConnector)
		if err != nil {
			return false, err
		}

		var found *match
		var why doubt

		if !matched {
			found, why, err = e.match(ctx, wanted{r.SyncConnectionID, *r.SyncVariantID, r.SyncProductID, theirs.Fields[connector.Title], v}, nil)
			if err != nil {
				return false, err
			}
		}

		if found != nil {
			if _, err := e.join(ctx, found.ID, *r.SyncVariantID); err != nil {
				return false, err
			}

			return true, nil
		}

		if why.message != r.Note || why.field != r.Unclear {
			if _, err := model.Query[models.SyncRecord]().WhereEq("id", r.ID).
				Update(ctx, db.Values{"note": why.message, "unclear": why.field}); err != nil {
				return false, err
			}
		}
	}

	return false, nil
}

func isNew(r models.SyncRecord, v connector.Variant, field connector.Field) bool {
	now, ok := v.Fields[field]

	return ok && now != "" && now != r.Seen.V[field]
}

// reconsider looks again at the unclear variants that share a code with any
// of these, because a choice for one can settle another.
func (e *engine) reconsider(ctx context.Context, variantIDs []int64) error {
	// Each field has its own index, so the field can't be a parameter...
	records, err := model.Query[models.SyncRecord]().WhereNe("unclear", "").WhereRaw(`sync_variant_id in (
		select v.id from sync_variants v join sync_variants chosen
			on ltrim(lower(v.fields->>'barcode'), '0') = ltrim(lower(chosen.fields->>'barcode'), '0') and chosen.fields->>'barcode' <> ''
		where chosen.id = any(?)
		union select v.id from sync_variants v join sync_variants chosen
			on lower(v.fields->>'sku') = lower(chosen.fields->>'sku') and chosen.fields->>'sku' <> ''
		where chosen.id = any(?)
	)`, variantIDs, variantIDs).OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	for _, r := range records {
		// One that was looked at before may have taken this one along.
		current, err := model.Find[models.SyncRecord](ctx, r.ID)
		if db.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}

		title, err := db.Select[string](ctx, `
			select coalesce(seen->>'title', '') from sync_records
			where sync_product_id = ? and sync_connection_id = ? and sync_variant_id is null order by missing, id limit 1`,
			current.SyncProductID, current.SyncConnectionID)
		if err != nil {
			return err
		}

		variant, err := model.Find[models.SyncVariant](ctx, *current.SyncVariantID)
		if err != nil {
			return err
		}

		theirs := connector.Product{Fields: connector.Fields{connector.Title: strings.Join(title, "")}, Variants: []connector.Variant{
			{ID: value(current.ExternalID), Fields: known(current.Seen.V), OptionValues: variant.OptionValues.V},
		}}
		if _, err := e.retry(ctx, []models.SyncRecord{current}, theirs); err != nil {
			return err
		}
	}

	return nil
}

// Choose stores what staff said about products that share a code.
func Choose(ctx context.Context, same, different []Pair) (matched int, err error) {
	touched := []int64{}
	for _, p := range slices.Concat(same, different) {
		touched = append(touched, p.OtherID)
	}

	if matched, err = MatchAll(ctx, same); err != nil {
		return matched, err
	}

	if err := KeepApart(ctx, different); err != nil {
		return matched, err
	}

	return matched, changing(ctx, nil, func(ctx context.Context, e *engine) error { return e.reconsider(ctx, touched) })
}

// Separate undoes a match. A connection's product gets its own place again,
// with the values it has there now.
func Separate(ctx context.Context, productID, connectionID int64, externalID string) (separated int64, err error) {
	err = changing(ctx, nil, func(ctx context.Context, e *engine) error {
		f, err := e.family(ctx, productID)
		if err != nil {
			return err
		}

		if e.traits[connectionID].Lists {
			return &Problem{"connection_id", "This one is up to its listing. End that instead."}
		}
		if e.connections[connectionID].Connector == SlateConnector {
			return &Problem{"connection_id", "Choose the product in the other system instead."}
		}

		var whole *models.SyncRecord
		var moved []*models.SyncRecord
		stays := false

		for _, r := range f.records {
			switch {
			case r.ExternalID == nil || r.Missing:
			case r.SyncConnectionID == connectionID && r.SyncVariantID == nil && *r.ExternalID == externalID:
				whole = r
			case r.SyncConnectionID == connectionID && r.SyncVariantID != nil && r.ParentID == externalID:
				moved = append(moved, r)
			case r.SyncVariantID == nil:
				stays = true
			}
		}

		if whole == nil || !stays {
			return &Problem{"connection_id", "This product isn't matched with another one."}
		}

		product := models.SyncProduct{
			Fields: db.NewJSON(copyOf(whole.Seen.V)), Options: db.NewJSON(listOf(f.product.Options.V)), Paused: f.product.Paused,
			Reseed: db.NewJSON([]connector.Field{}),
		}
		if err := model.Create(ctx, &product); err != nil {
			return err
		}
		separated = product.ID

		counts, unclear, err := takeLevels(ctx, moved)
		if err != nil {
			return err
		}

		apart := map[int64]int64{}
		for _, r := range moved {
			before := f.variant(*r.SyncVariantID)

			if apart[before.ID] == 0 {
				variant := models.SyncVariant{
					SyncProductID: product.ID, Fields: db.NewJSON(copyOf(r.Seen.V)), OptionValues: db.NewJSON(listOf(before.OptionValues.V)),
				}
				if err := model.Create(ctx, &variant); err != nil {
					return err
				}
				apart[before.ID] = variant.ID
			}

			r.SyncVariantID = new(apart[before.ID])
		}

		for _, r := range append(moved, whole) {
			r.SyncProductID, r.Agreed.V, r.Waiting.V = product.ID, copyOf(r.Seen.V), []connector.Field{}
			r.Note, r.Unclear, r.Error, r.Attempts, r.RetryAt = "", "", "", 0, nil

			if err := model.Save(ctx, r); err != nil {
				return err
			}
		}

		// Nothing else has a variant that only this connection had...
		if _, err := db.Exec(ctx, `
			delete from sync_variants v where v.sync_product_id = ? and not exists (
				select 1 from sync_records r where r.sync_variant_id = v.id and r.external_id is not null
			)`, productID); err != nil {
			return err
		}

		if _, err := db.Exec(ctx, `
			insert into sync_distinct_products (sync_product_id, other_product_id, created_at, updated_at) values (?, ?, now(), now())
			on conflict do nothing`, min(productID, product.ID), max(productID, product.ID)); err != nil {
			return err
		}

		for _, id := range []int64{productID, product.ID} {
			f, err := e.family(ctx, id)
			if err != nil {
				return err
			}

			f.settle()

			if err := errors.Join(f.save(ctx), e.settleStock(ctx, f.variantIDs())); err != nil {
				return err
			}
		}

		return e.countAgain(ctx, counts, unclear)
	})

	return separated, err
}

func copyOf(fields connector.Fields) connector.Fields {
	copied := connector.Fields{}
	for field, value := range fields {
		copied[field] = value
	}

	return copied
}
