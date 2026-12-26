package syncing

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// family is a product with its variants and every connection's copy of them.
type family struct {
	*engine
	product  models.SyncProduct
	variants []*models.SyncVariant
	records  []*models.SyncRecord
	changes  []models.SyncChange
	// before holds what is stored, to write only what changed.
	before map[any]string
}

func (e *engine) family(ctx context.Context, productID int64) (*family, error) {
	f := &family{engine: e, before: map[any]string{}}

	var err error
	if f.product, err = model.Find[models.SyncProduct](ctx, productID); err != nil {
		return nil, err
	}
	f.product.Fields.V = known(f.product.Fields.V)
	f.before[&f.product] = f.productState()

	variants, err := model.Query[models.SyncVariant]().WhereEq("sync_product_id", productID).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, v := range variants {
		f.addVariant(v)
	}

	records, err := model.Query[models.SyncRecord]().WhereEq("sync_product_id", productID).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range records {
		f.addRecord(r)
	}

	return f, nil
}

func known(fields connector.Fields) connector.Fields {
	if fields == nil {
		return connector.Fields{}
	}

	return fields
}

func (f *family) addVariant(v models.SyncVariant) *models.SyncVariant {
	v.Fields.V = known(v.Fields.V)
	f.variants = append(f.variants, &v)
	f.before[&v] = variantState(&v)

	return &v
}

func (f *family) addRecord(r models.SyncRecord) *models.SyncRecord {
	r.Seen.V, r.Agreed.V = known(r.Seen.V), known(r.Agreed.V)
	f.records = append(f.records, &r)
	f.before[&r] = recordState(&r)

	return &r
}

func (f *family) productState() string {
	return fmt.Sprint(f.product.Fields.V, f.product.Options.V, f.product.Paused, f.product.Reseed.V)
}

func variantState(v *models.SyncVariant) string { return fmt.Sprint(v.Fields.V, v.OptionValues.V) }

func recordState(r *models.SyncRecord) string {
	return fmt.Sprint(value(r.ExternalID), value64(r.SyncVariantID), r.ParentID, r.StockID, r.Tracked, r.Seen.V, r.Agreed.V,
		r.Waiting.V, r.Missing, r.Note, r.Error, r.Attempts, r.RetryAt)
}

// listOf copies a list. An empty one is stored as [], and not as null.
func listOf(values []string) []string { return append([]string{}, values...) }

func value(text *string) string {
	if text == nil {
		return ""
	}

	return *text
}

func (f *family) save(ctx context.Context) error {
	if f.before[&f.product] != f.productState() {
		if err := model.Save(ctx, &f.product); err != nil {
			return err
		}
	}

	for _, v := range f.variants {
		if f.before[v] != variantState(v) {
			if err := model.Save(ctx, v); err != nil {
				return err
			}
		}
	}

	moved := false
	for _, r := range f.records {
		if f.before[r] != recordState(r) {
			moved = true

			if err := model.Save(ctx, r); err != nil {
				return err
			}
		}
	}

	if moved {
		if err := f.settleStock(ctx, f.variantIDs()); err != nil {
			return err
		}
	}

	return model.InsertMany(ctx, f.changes)
}

func (f *family) variantIDs() []int64 {
	ids := make([]int64, len(f.variants))
	for i, v := range f.variants {
		ids[i] = v.ID
	}

	return ids
}

func (f *family) variant(id int64) *models.SyncVariant {
	for _, v := range f.variants {
		if v.ID == id {
			return v
		}
	}

	return nil
}

// productRecords are a connection's own products in this family.
func (f *family) productRecords(connectionID int64) []*models.SyncRecord {
	var found []*models.SyncRecord
	for _, r := range f.records {
		if r.SyncConnectionID == connectionID && r.SyncVariantID == nil && r.ExternalID != nil && !r.Missing {
			found = append(found, r)
		}
	}

	return found
}

func (f *family) variantRecord(connectionID, variantID int64) *models.SyncRecord {
	for _, r := range f.records {
		if r.SyncConnectionID == connectionID && r.SyncVariantID != nil && *r.SyncVariantID == variantID {
			return r
		}
	}

	return nil
}

// whole returns a connection's copy of the product, unless the connection
// divides the product differently. A point of sale may keep each size as an
// item of its own, whose title must not become the title of the product.
func (f *family) whole(connectionID int64) *models.SyncRecord {
	products := f.productRecords(connectionID)
	if len(products) != 1 {
		return nil
	}

	variants := 0
	for _, r := range f.records {
		if r.SyncConnectionID == connectionID && r.SyncVariantID != nil && r.ExternalID != nil && !r.Missing {
			variants++
		}
	}

	if variants < 2 && len(f.variants) > 1 {
		return nil
	}

	return products[0]
}

func blank(f connector.Field, value string) bool {
	return value == "" || value == "0" && (f == connector.Price || f == connector.CompareAtPrice || f == connector.Cost)
}

// receive decides what a value that a connection has now means for the value
// that everyone should have.
func (f *family) receive(r *models.SyncRecord, field connector.Field, fields connector.Fields, now string) {
	seen, wasSeen := r.Seen.V[field]
	agreed, hasAgreed := r.Agreed.V[field]
	ours, isSet := fields[field]

	r.Seen.V[field] = now

	switch {
	case wasSeen && seen == now:
		return
	case !wasSeen && hasAgreed:
		// This is how the connection keeps what it was sent...
		return
	case isSet && ours == now:
		r.Agreed.V[field] = ours

		return
	}

	first := !wasSeen
	source := f.isSource(field, r.SyncConnectionID)
	takes := false

	switch {
	case !isSet:
		takes = true
	case first:
		// Being connected isn't a change, so nothing gets emptied by it...
		takes = !blank(field, now) && (source || blank(field, ours))

		if f.direction(field, r.SyncConnectionID) == models.SyncNone {
			takes = false
		} else if !f.everyoneCounts(field) && f.reads(field, r.SyncConnectionID) && !f.known(r, field) {
			// Until now only a connection had it whose value doesn't count.
			takes = true
		}
	case f.mode(field) != models.SyncOff && !f.reads(field, r.SyncConnectionID):
		takes = false
	case f.mode(field) == models.SyncTwoWays && f.receives(field, r.SyncConnectionID) && (!hasAgreed || agreed != ours):
		takes = source

		message := "Changed in two places. Kept the value of the source of truth."
		f.log(r, models.SyncConflict, field, now, ours, message)
	default:
		takes = true
	}

	if !takes {
		delete(r.Agreed.V, field)

		return
	}

	if isSet && !first {
		f.log(r, models.SyncReceived, field, ours, now, "")
	}

	fields[field] = now
	r.Agreed.V[field] = now
}

// receives reports whether changes to a field are sent to a connection.
func (f *family) receives(field connector.Field, connectionID int64) bool {
	return f.writes(field, connectionID) && f.connections[connectionID].Sends
}

// known reports whether another connection that takes part in syncing a field
// has shown a value for it.
func (f *family) known(than *models.SyncRecord, field connector.Field) bool {
	return slices.ContainsFunc(f.records, func(r *models.SyncRecord) bool {
		_, ok := r.Seen.V[field]

		return ok && r != than && value64(r.SyncVariantID) == value64(than.SyncVariantID) && f.direction(field, r.SyncConnectionID) != models.SyncNone
	})
}

// onlyApart reports whether a value is only found in connections that don't
// sync the field anymore.
func (f *family) onlyApart(field connector.Field, variantID *int64, value string) bool {
	apart := false

	for _, r := range f.records {
		if now, ok := r.Seen.V[field]; ok && now == value && value64(r.SyncVariantID) == value64(variantID) {
			if f.direction(field, r.SyncConnectionID) != models.SyncNone {
				return false
			}
			apart = true
		}
	}

	return apart
}

// counts returns what the connections have whose changes to a field count.
func (f *family) counts(field connector.Field, variantID *int64) []string {
	var values []string
	for _, r := range f.records {
		if now, ok := r.Seen.V[field]; ok && value64(r.SyncVariantID) == value64(variantID) && f.reads(field, r.SyncConnectionID) {
			values = append(values, now)
		}
	}

	return values
}

func (f *family) log(r *models.SyncRecord, kind string, field connector.Field, before, after, message string) {
	f.changes = append(f.changes, models.SyncChange{
		SyncJobID: f.jobID, SyncConnectionID: r.SyncConnectionID, SyncProductID: f.product.ID, SyncVariantID: r.SyncVariantID,
		Kind: kind, Field: field, Before: before, After: after, Message: message,
	})
}

// settle works out what each connection still has to be sent.
func (f *family) settle() {
	for _, r := range f.records {
		waiting := []connector.Field{}

		if !f.product.Paused && !r.Missing && r.ExternalID != nil {
			fields, ours := connector.VariantFields, connector.Fields(nil)

			if r.SyncVariantID != nil {
				if v := f.variant(*r.SyncVariantID); v != nil {
					ours = v.Fields.V
				}
			} else if fields = nil; f.whole(r.SyncConnectionID) == r {
				fields, ours = connector.ProductFields, f.product.Fields.V
			}

			for _, field := range fields {
				wanted, isSet := ours[field]
				agreed, hasAgreed := r.Agreed.V[field]

				if isSet && (!hasAgreed || agreed != wanted) && f.sendable(r, field) {
					waiting = append(waiting, field)
				}
			}
		}

		if r.ExternalID != nil && !slices.Equal(waiting, r.Waiting.V) {
			r.Error, r.Attempts, r.RetryAt = "", 0, nil
		}

		r.Waiting = db.NewJSON(waiting)
	}
}

func (f *family) sendable(r *models.SyncRecord, field connector.Field) bool {
	if !f.writes(field, r.SyncConnectionID) {
		return false
	}

	// Without the source, there is no truth to send. The same goes for a value
	// that only came from a connection whose changes don't count...
	if f.mode(field) == models.SyncOneWay {
		source := f.sourceRecord(field, r.SyncVariantID)
		if source == nil {
			return false
		}
		_, ok := source.Seen.V[field]

		return ok
	}

	return f.everyoneCounts(field) || len(f.counts(field, r.SyncVariantID)) > 0
}

func (f *family) sourceRecord(field connector.Field, variantID *int64) *models.SyncRecord {
	id := f.rules[field].SyncConnectionID
	if id == nil {
		return nil
	}

	if variantID == nil {
		return f.whole(*id)
	}

	if r := f.variantRecord(*id, *variantID); r != nil && r.ExternalID != nil && !r.Missing {
		return r
	}

	return nil
}

// takeFromSources starts over with the value of each field's source.
func (f *family) takeFromSources(fields []connector.Field) {
	take := func(ours connector.Fields, field connector.Field, variantID *int64) {
		if counts := f.counts(field, variantID); len(counts) > 0 && f.onlyApart(field, variantID, ours[field]) {
			ours[field] = counts[0]
		}

		if source := f.sourceRecord(field, variantID); source != nil {
			if now, ok := source.Seen.V[field]; ok && !blank(field, now) {
				ours[field] = now
			}
		}

		for _, r := range f.records {
			if value64(r.SyncVariantID) != value64(variantID) {
				continue
			}

			if seen, ok := r.Seen.V[field]; ok && seen == ours[field] {
				r.Agreed.V[field] = seen
			}
		}
	}

	for _, field := range fields {
		if slices.Contains(connector.ProductFields, field) {
			take(f.product.Fields.V, field, nil)

			continue
		}

		for _, v := range f.variants {
			take(v.Fields.V, field, &v.ID)
		}
	}
}

func value64(id *int64) int64 {
	if id == nil {
		return 0
	}

	return *id
}

// delivery is what was just written to a connection.
type delivery struct {
	// productID is set when the product, or some of its variants, were added.
	productID int64
	// variants are the added ones, by external ID.
	variants map[string]int64
	// fields are the values sent, by the external ID of a variant, or "" for
	// the product itself.
	fields map[string]connector.Fields
}

// absorb takes in a product as a connection has it.
func (e *engine) absorb(ctx context.Context, connectionID int64, theirs connector.Product, written delivery) (received int, err error) {
	f, regrouped, err := e.gather(ctx, connectionID, theirs, written)
	if err != nil {
		return 0, err
	}

	f.take(connectionID, theirs, written.fields)

	if written.fields != nil {
		for _, r := range f.records {
			if r.SyncConnectionID == connectionID {
				r.Error, r.Attempts, r.RetryAt = "", 0, nil
			}
		}
	}

	if regrouped {
		f.regroup(connectionID, theirs)
	}

	f.settle()

	for _, change := range f.changes {
		if change.Kind == models.SyncReceived {
			received++
		}
	}

	return received, f.save(ctx)
}

func (f *family) take(connectionID int64, theirs connector.Product, written map[string]connector.Fields) {
	listed := map[string]bool{}

	for _, v := range theirs.Variants {
		listed[v.ID] = true

		for _, r := range f.records {
			if r.SyncConnectionID == connectionID && r.SyncVariantID != nil && value(r.ExternalID) == v.ID {
				r.ParentID, r.StockID, r.Tracked, r.Missing = theirs.ID, v.StockID, !v.Untracked, false

				f.acknowledge(r, v.Fields, written[v.ID])

				ours := f.variant(*r.SyncVariantID)
				for _, field := range connector.VariantFields {
					if now, ok := v.Fields[field]; ok {
						f.receive(r, field, ours.Fields.V, now)
					}
				}
			}
		}
	}

	for _, r := range f.records {
		if r.SyncConnectionID == connectionID && r.SyncVariantID != nil && r.ParentID == theirs.ID && !theirs.Partial && !listed[value(r.ExternalID)] {
			r.Missing = r.ExternalID != nil
		}
	}

	for _, r := range f.records {
		if r.SyncConnectionID != connectionID || r.SyncVariantID != nil || value(r.ExternalID) != theirs.ID {
			continue
		}

		r.Missing = false
		f.acknowledge(r, theirs.Fields, written[""])
		whole := f.whole(connectionID) == r

		for _, field := range connector.ProductFields {
			now, ok := theirs.Fields[field]
			if !ok {
				continue
			}

			if _, isSet := f.product.Fields.V[field]; whole || !isSet {
				f.receive(r, field, f.product.Fields.V, now)
			} else {
				r.Seen.V[field] = now
				delete(r.Agreed.V, field)
			}
		}

		if whole && (len(theirs.Options) > len(f.product.Options.V) || f.isSource(connector.Title, connectionID)) {
			f.takeOptions(connectionID, theirs)
		}
	}
}

func (f *family) takeOptions(connectionID int64, theirs connector.Product) {
	f.product.Options = db.NewJSON(listOf(theirs.Options))

	for _, v := range theirs.Variants {
		for _, r := range f.records {
			if r.SyncConnectionID == connectionID && r.SyncVariantID != nil && value(r.ExternalID) == v.ID {
				f.variant(*r.SyncVariantID).OptionValues = db.NewJSON(listOf(v.OptionValues))
			}
		}
	}
}

// acknowledge notes that a connection now has what it was sent, whichever way
// it keeps it.
func (f *family) acknowledge(r *models.SyncRecord, now, written connector.Fields) {
	for _, field := range slices.Sorted(maps.Keys(written)) {
		f.log(r, models.SyncSent, field, r.Seen.V[field], written[field], "")
		r.Agreed.V[field] = written[field]

		if value, ok := now[field]; ok {
			r.Seen.V[field] = value
		} else {
			delete(r.Seen.V, field)
		}
	}
}

// regroup describes a product anew after separate ones turned out to be its
// variants.
func (f *family) regroup(connectionID int64, theirs connector.Product) {
	r := f.whole(connectionID)
	if r == nil {
		return
	}

	for _, field := range connector.ProductFields {
		if now, ok := theirs.Fields[field]; ok {
			f.product.Fields.V[field] = now
			r.Agreed.V[field] = now
		}
	}

	f.takeOptions(connectionID, theirs)
	f.takeFromSources(connector.ProductFields)
}

// gather finds the family that a connection's product belongs to. Products
// that are linked already stay linked. Others are matched by SKU, then by
// barcode.
func (e *engine) gather(ctx context.Context, connectionID int64, theirs connector.Product, written delivery) (*family, bool, error) {
	ids := make([]string, len(theirs.Variants))
	for i, v := range theirs.Variants {
		ids[i] = v.ID
	}

	linked, err := model.Query[models.SyncRecord]().WhereEq("sync_connection_id", connectionID).
		WhereGroup(func(q *model.Builder[models.SyncRecord]) *model.Builder[models.SyncRecord] {
			return q.WhereGroup(func(q *model.Builder[models.SyncRecord]) *model.Builder[models.SyncRecord] {
				return q.WhereEq("external_id", theirs.ID).WhereNull("sync_variant_id")
			}).OrWhereGroup(func(q *model.Builder[models.SyncRecord]) *model.Builder[models.SyncRecord] {
				return q.WhereIn("external_id", ids).WhereNotNull("sync_variant_id")
			})
		}).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, false, err
	}

	var productIDs []int64
	hasProduct := false
	variantOf := map[string]int64{}
	taken := map[int64]bool{}

	for _, r := range linked {
		productIDs = append(productIDs, r.SyncProductID)

		if r.SyncVariantID == nil {
			hasProduct = true
		} else {
			variantOf[*r.ExternalID] = *r.SyncVariantID
			taken[*r.SyncVariantID] = true
		}
	}

	if written.productID != 0 {
		productIDs = append(productIDs, written.productID)
	}

	notes := map[string]string{}

	for _, v := range theirs.Variants {
		if variantOf[v.ID] != 0 {
			continue
		}

		if added := written.variants[v.ID]; added != 0 {
			variantOf[v.ID] = added
			taken[added] = true

			continue
		}

		match, note, err := e.match(ctx, connectionID, v, taken)
		if err != nil {
			return nil, false, err
		}

		if notes[v.ID] = note; match != nil {
			variantOf[v.ID] = match.ID
			taken[match.ID] = true
			productIDs = append(productIDs, match.SyncProductID)
		}
	}

	slices.Sort(productIDs)
	productIDs = slices.Compact(productIDs)

	if len(productIDs) == 0 {
		product := models.SyncProduct{Fields: db.NewJSON(connector.Fields{}), Options: db.NewJSON([]string{}), Reseed: db.NewJSON([]connector.Field{})}
		if err := model.Create(ctx, &product); err != nil {
			return nil, false, err
		}

		productIDs = append(productIDs, product.ID)
	}

	if err := unite(ctx, productIDs); err != nil {
		return nil, false, err
	}

	f, err := e.family(ctx, productIDs[0])
	if err != nil {
		return nil, false, err
	}

	if !hasProduct {
		if err := f.link(ctx, connectionID, theirs.ID, nil, ""); err != nil {
			return nil, false, err
		}
	}

	existing := map[string]bool{}
	for _, r := range linked {
		if r.SyncVariantID != nil {
			existing[*r.ExternalID] = true
		}
	}

	for _, v := range theirs.Variants {
		if existing[v.ID] {
			continue
		}
		existing[v.ID] = true

		if variantOf[v.ID] == 0 {
			variant := models.SyncVariant{SyncProductID: f.product.ID, Fields: db.NewJSON(connector.Fields{}), OptionValues: db.NewJSON(listOf(v.OptionValues))}
			if err := model.Create(ctx, &variant); err != nil {
				return nil, false, err
			}

			variantOf[v.ID] = f.addVariant(variant).ID
		}

		if err := f.link(ctx, connectionID, v.ID, new(variantOf[v.ID]), notes[v.ID]); err != nil {
			return nil, false, err
		}
	}

	return f, len(productIDs) > 1, nil
}

// unite makes one product of several. The first one stays.
func unite(ctx context.Context, productIDs []int64) error {
	if len(productIDs) < 2 {
		return nil
	}

	into, others := productIDs[0], productIDs[1:]

	for _, table := range []string{"sync_variants", "sync_records", "sync_changes"} {
		if _, err := db.Table(table).WhereIn("sync_product_id", others).Update(ctx, db.Values{"sync_product_id": into}); err != nil {
			return err
		}
	}

	_, err := model.Query[models.SyncProduct]().WhereIn("id", others).Delete(ctx)

	return err
}

// link ties an external record to the family. A record that is waiting to be
// added, or whose counterpart disappeared, is used again.
func (f *family) link(ctx context.Context, connectionID int64, externalID string, variantID *int64, note string) error {
	for _, r := range f.records {
		if r.SyncConnectionID != connectionID || value64(r.SyncVariantID) != value64(variantID) || r.ExternalID != nil && !r.Missing {
			continue
		}

		if r.ExternalID != nil {
			if _, err := model.Query[models.SyncLevel]().WhereEq("sync_record_id", r.ID).Delete(ctx); err != nil {
				return err
			}
		}

		r.ExternalID, r.Missing, r.Note, r.Error, r.Attempts, r.RetryAt = &externalID, false, note, "", 0, nil
		r.Seen.V, r.Agreed.V = connector.Fields{}, connector.Fields{}

		return nil
	}

	record := models.SyncRecord{
		SyncConnectionID: connectionID, SyncProductID: f.product.ID, SyncVariantID: variantID, ExternalID: &externalID, Note: note, Tracked: true,
		Seen: db.NewJSON(connector.Fields{}), Agreed: db.NewJSON(connector.Fields{}), Waiting: db.NewJSON([]connector.Field{}),
	}
	if err := model.Create(ctx, &record); err != nil {
		return err
	}

	f.addRecord(record)

	return nil
}

// shortestBarcode is how many digits a barcode has at least without the zeros
// it starts with.
const shortestBarcode = 8

type match struct {
	ID            int64
	SyncProductID int64
	Free          bool
}

// match finds the variant that another connection has with the same SKU or
// barcode. When there are several, a person has to choose.
func (e *engine) match(ctx context.Context, connectionID int64, v connector.Variant, taken map[int64]bool) (*match, string, error) {
	for _, by := range []struct {
		field    connector.Field
		name     string
		compares string
	}{{connector.SKU, "SKU", "lower(%s)"}, {connector.Barcode, "barcode", "lower(%s)"}} {
		code := strings.TrimSpace(v.Fields[by.field])
		if code == "" {
			continue
		}

		// Some systems drop the zeros that a barcode starts with, or add one.
		// Short codes are often made up by the store, where 012 isn't 12.
		if by.field == connector.Barcode && len(strings.TrimLeft(code, "0")) >= shortestBarcode {
			by.compares = "ltrim(lower(%s), '0')"
		}

		found, err := db.Select[match](ctx, `
			select v.id, v.sync_product_id, not exists (
				select 1 from sync_records r
				where r.sync_variant_id = v.id and r.sync_connection_id = ? and r.external_id is not null and not r.missing
			) as free
			from sync_variants v where `+fmt.Sprintf(by.compares, "v.fields->>'"+string(by.field)+"'")+" = "+fmt.Sprintf(by.compares, "?")+`
			order by v.id limit 20`, connectionID, code)
		if err != nil {
			return nil, "", err
		}

		free := slices.DeleteFunc(slices.Clone(found), func(m match) bool { return !m.Free || taken[m.ID] })

		switch {
		case len(found) == 1 && len(free) == 1:
			return &free[0], "", nil
		case len(found) > 0:
			return nil, fmt.Sprintf("Several products have the %s %s, so this one wasn't matched. Give each its own %s, or match it by hand.", by.name, code, by.name), nil
		}
	}

	return nil, "", nil
}
