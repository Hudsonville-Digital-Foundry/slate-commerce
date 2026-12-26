package syncing

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Which products a connection is given by itself.
const (
	AddsNothing = "nothing"
	AddsNew     = "new"
	AddsAll     = "all"
)

// Adding says which products a connection is given, and how they start there.
type Adding struct {
	Mode    string                  `json:"mode"`
	Rules   []models.CollectionRule `json:"rules"`
	AnyRule bool                    `json:"any_rule"`
	// Live puts them up for sale right away. Otherwise they start as drafts.
	Live     bool     `json:"live"`
	Channels []string `json:"channels"`
}

// AddingTo describes what a connection is given now.
func AddingTo(c models.SyncConnection) Adding {
	a := Adding{Mode: AddsNothing, Rules: slices.Concat([]models.CollectionRule{}, c.AddsRules.V), AnyRule: c.AddsAnyRule, Live: c.AddsLive, Channels: listOf(c.Channels.V)}

	switch {
	case c.Creates:
		a.Mode = AddsAll
	case c.AddsSince != nil:
		a.Mode = AddsNew
	}

	return a
}

// takesProducts reports whether staff can say which products a connection
// gets. Slate gets every product, and marketplaces have listings.
func (e *engine) takesProducts(connectionID int64) bool {
	return e.traits[connectionID].Creates && e.connections[connectionID].Connector != SlateConnector
}

// SetAdding changes which products a connection is given.
func SetAdding(ctx context.Context, c models.SyncConnection, a Adding) error {
	e, err := load(ctx)
	if err != nil {
		return err
	}

	if a.Mode != AddsNothing && !e.traits[c.ID].Creates || a.Mode == AddsNew && c.Connector == SlateConnector {
		return &Problem{"mode", "Slate can't add products to " + c.Name + "."}
	}

	rules, _, _, err := catalog.SyncedRules(a.Rules, a.AnyRule)
	if err != nil {
		return err
	}

	values := db.Values{
		"creates": false, "adds_since": nil, "adds_rules": db.NewJSON(rules), "adds_any_rule": a.AnyRule,
		"adds_live": a.Live, "channels": db.NewJSON(listOf(a.Channels)),
	}

	switch a.Mode {
	case AddsNothing:
	case AddsAll:
		values["creates"] = true
		if !c.Creates {
			values["approved"] = c.Sends
		}
	case AddsNew:
		since := c.AddsSince
		if since == nil {
			// Otherwise something that is only found now would look new...
			for _, other := range e.connections {
				if other.Enabled && other.FirstReadAt == nil {
					return &Problem{"mode", other.Name + " hasn't been read completely yet. Wait for that, so that Slate can tell what's new."}
				}
			}
			since = new(date.Now(ctx))
		}
		values["adds_since"] = *since
	default:
		return &Problem{"mode", "Choose which products to add."}
	}

	return change(ctx, c.ID, values)
}

// Fitting counts products that rules find.
type Fitting struct {
	Fits int `json:"fits"`
	// Absent are those that the connection doesn't have.
	Absent int `json:"absent"`
}

func CountFitting(ctx context.Context, c models.SyncConnection, rules []models.CollectionRule, anyRule bool) (Fitting, error) {
	_, fits, args, err := catalog.SyncedRules(rules, anyRule)
	if err != nil {
		return Fitting{}, err
	}

	return db.SelectOne[Fitting](ctx, `
		select count(*) as fits, count(*) filter (where not `+isThere+`) as absent from sync_products p where `+fits,
		slices.Concat([]any{c.ID}, args)...)
}

// Channels asks a system for its sales channels. It has none when the answer
// is nil.
func Channels(ctx context.Context, c models.SyncConnection) ([]connector.Channel, error) {
	client, err := Open(ctx, c)
	if err != nil {
		return nil, err
	}

	publisher, ok := client.(connector.Publisher)
	if !ok {
		return nil, nil
	}

	found, err := publisher.Channels(ctx)
	if err != nil {
		return nil, &Problem{"channels", explain(err)}
	}

	return slices.Concat([]connector.Channel{}, found), nil
}

// Conditions about a synced product p and the connection whose ID is the
// argument.
const (
	isThere = `exists (
		select 1 from sync_records r where r.sync_product_id = p.id and r.sync_connection_id = ?
			and r.sync_variant_id is null and r.external_id is not null and not r.missing
	)`
	isWanted    = "exists (select 1 from sync_choices h where h.sync_product_id = p.id and h.sync_connection_id = ? and h.offered)"
	isUnwanted  = "exists (select 1 from sync_choices h where h.sync_product_id = p.id and h.sync_connection_id = ? and not h.offered)"
	isConfirmed = "exists (select 1 from sync_choices h where h.sync_product_id = p.id and h.sync_connection_id = ? and h.offered and h.anyway)"

	// looksThere finds something in the connection that is probably the same
	// product, though nobody said so yet. Adding this one would make a double.
	// Titles of things that a third system has both of say nothing, except in
	// Slate, which has a copy of everything.
	looksThere = `exists (
		select 1 from sync_products o
		where slate_plain_title(o.fields->>'title') = slate_plain_title(p.fields->>'title') and slate_plain_title(p.fields->>'title') <> ''
			and o.id <> p.id
			and exists (
				select 1 from sync_records r where r.sync_product_id = o.id and r.sync_connection_id = ?
					and r.sync_variant_id is null and r.external_id is not null and not r.missing
			)
			and not exists (
				select 1 from sync_records a
				join sync_records b on b.sync_connection_id = a.sync_connection_id and b.sync_product_id = o.id
				join sync_connections c on c.id = a.sync_connection_id and c.connector <> '` + SlateConnector + `'
				where a.sync_product_id = p.id and a.external_id is not null and not a.missing and b.external_id is not null and not b.missing
			)
			and not exists (
				select 1 from sync_distinct_products d where d.sync_product_id = least(p.id, o.id) and d.other_product_id = greatest(p.id, o.id)
			)
			and (
				not exists (select 1 from sync_variants v where v.sync_product_id = p.id and coalesce(v.fields->>'barcode', '') <> '')
				or not exists (select 1 from sync_variants v where v.sync_product_id = o.id and coalesce(v.fields->>'barcode', '') <> '')
				or exists (
					select 1 from sync_variants v join sync_variants w
						on ltrim(lower(w.fields->>'barcode'), '0') = ltrim(lower(v.fields->>'barcode'), '0') and w.sync_product_id = o.id
					where v.sync_product_id = p.id and v.fields->>'barcode' <> ''
				)
			)
	)`

	// isNewSince is for a product that no system had when it was read for the
	// first time, or before a moment.
	isNewSince = `(
		exists (select 1 from sync_records r where r.sync_product_id = p.id and r.sync_variant_id is null and r.external_id is not null)
		and not exists (
			select 1 from sync_records r join sync_connections c on c.id = r.sync_connection_id
			where r.sync_product_id = p.id and r.sync_variant_id is null and r.external_id is not null
				and (c.first_read_at is null or r.created_at <= greatest(c.first_read_at, ?))
		)
	)`

	// hasOwnSKUs is what it takes to add a product. Each needs a SKU that no
	// other product has, because that is how it is found again if the answer to
	// its creation gets lost.
	hasOwnSKUs = `(not exists (
			select 1 from sync_variants v where v.sync_product_id = p.id and (
				coalesce(v.fields->>'sku', '') = ''
				or jsonb_array_length(v.option_values) <> jsonb_array_length(p.options)
				or exists (
					select 1 from sync_variants other where lower(other.fields->>'sku') = lower(v.fields->>'sku') and other.id <> v.id
				)
			)
		)
		and (jsonb_array_length(p.options) > 0 or (select count(*) from sync_variants v where v.sync_product_id = p.id) = 1))`
)

// addsTo says which products a connection should be given: those that staff
// chose, and unless only is set, those that its settings ask for.
func addsTo(c models.SyncConnection, only bool) (string, []any, error) {
	if c.Connector == SlateConnector {
		if c.Creates && !only {
			return "true", nil, nil
		}

		return "false", nil, nil
	}

	// A person said yes to this one, but maybe before something turned up that
	// looks the same...
	const offered = "select h.sync_product_id from sync_choices h where h.sync_connection_id = ? and h.offered"
	chosen := "(p.id in (" + offered + ") and (" + isConfirmed + " or not " + looksThere + "))"
	args := []any{c.ID, c.ID, c.ID}

	switch {
	case only || c.SendsChosen || !c.Creates && c.AddsSince == nil:
		return chosen, args, nil
	case c.Creates:
		return "not " + isUnwanted, []any{c.ID}, nil
	}

	_, fits, more, err := catalog.SyncedRules(c.AddsRules.V, c.AddsAnyRule)

	// Few products are new or chosen. Finding those first spares the database
	// from going through all the others every few seconds...
	few := "p.id in (" + offered + " union all select r.sync_product_id from sync_records r where r.sync_variant_id is null and r.created_at > ?)"

	return few + " and (" + chosen + " or not " + isUnwanted + " and " + isNewSince + " and " + fits + " and not " + looksThere + ")",
		slices.Concat([]any{c.ID, *c.AddsSince}, args, []any{c.ID, *c.AddsSince}, more, []any{c.ID}), err
}

// onlyChosen keeps a connection that is being tried out to the products that
// staff chose. The product's ID is in a column of r.
const onlyChosen = `(not ? or exists (
	select 1 from sync_choices h where h.sync_product_id = r.sync_product_id and h.sync_connection_id = r.sync_connection_id and h.offered
))`

// What staff can say about a product and a system.
const (
	SellThere     = "on"
	DontSellThere = "off"
	// LeaveToRules forgets an earlier choice.
	LeaveToRules = "rules"
)

// The filters for where a product is.
const (
	ShowAbsent   = "absent"
	ShowThere    = "there"
	ShowFitting  = "fits"
	ShowWanted   = "wanted"
	ShowUnwanted = "unwanted"
)

// Selection finds products by what they are and where they are for sale.
type Selection struct {
	Search      string `json:"search"`
	ProductType string `json:"type"`
	Vendor      string `json:"vendor"`
	Tag         string `json:"tag"`
	InStock     bool   `json:"in_stock"`
	// ConnectionID is the system that Show is about.
	ConnectionID int64  `json:"connection"`
	Show         string `json:"show"`
}

func (s Selection) where(ctx context.Context) (string, []any, error) {
	conditions, args := []string{"true"}, []any{}
	add := func(sql string, values ...any) {
		conditions, args = append(conditions, sql), append(args, values...)
	}

	if s.Search != "" {
		add(`(strpos(lower(p.fields->>'title'), lower(?)) > 0 or exists (
			select 1 from sync_variants v where v.sync_product_id = p.id
				and (lower(v.fields->>'sku') = lower(?) or lower(v.fields->>'barcode') = lower(?))))`, s.Search, s.Search, s.Search)
	}

	var rules []models.CollectionRule
	for field, value := range map[string]string{models.RuleProductType: s.ProductType, models.RuleVendor: s.Vendor, models.RuleTag: s.Tag} {
		if value != "" {
			rules = append(rules, models.CollectionRule{Field: field, Operator: models.RuleIs, Values: []string{value}})
		}
	}
	if s.InStock {
		rules = append(rules, models.CollectionRule{Field: models.RuleStock, Operator: models.RuleMoreThan, Values: []string{"0"}})
	}

	_, fits, more, err := catalog.SyncedRules(rules, false)
	if err != nil {
		return "", nil, err
	}
	add(fits, more...)

	if s.ConnectionID != 0 {
		switch s.Show {
		case ShowAbsent:
			add("not "+isThere, s.ConnectionID)
		case ShowThere:
			add(isThere, s.ConnectionID)
		case ShowWanted:
			add(isWanted, s.ConnectionID)
		case ShowUnwanted:
			add(isUnwanted, s.ConnectionID)
		case ShowFitting:
			c, err := model.Find[models.SyncConnection](ctx, s.ConnectionID)
			if err != nil {
				return "", nil, err
			}

			_, fits, more, err := catalog.SyncedRules(c.AddsRules.V, c.AddsAnyRule)
			if err != nil {
				return "", nil, err
			}
			add("not "+isThere, s.ConnectionID)
			add(fits, more...)
		}
	}

	return strings.Join(conditions, " and "), args, nil
}

// The standing of a product in a system.
const (
	StandingThere    = "there"
	StandingOffline  = "offline"
	StandingDeleted  = "deleted"
	StandingWaiting  = "waiting"
	StandingNoSKU    = "no_sku"
	StandingAlike    = "alike"
	StandingUnwanted = "unwanted"
	StandingAbsent   = "absent"
	StandingRefused  = "refused"
)

// Sold is a product, and where it is for sale.
type Sold struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	ProductType string `json:"type"`
	Vendor      string `json:"vendor"`
	Price       int64  `json:"price"`
	// Stock is nil when no system counts it.
	Stock *int64 `json:"stock"`
	Total int    `json:"-"`
	// Standings are by connection.
	Standings map[int64]string `json:"standings"`
}

// Selling lists products with where they are for sale, the newest first.
func Selling(ctx context.Context, s Selection, page pagination.Page) (*pagination.Paginator[Sold], error) {
	where, args, err := s.where(ctx)
	if err != nil {
		return nil, err
	}

	found, err := db.Select[Sold](ctx, `
		select p.id, coalesce(nullif(p.fields->>'title', ''), 'Untitled') as title, coalesce(p.fields->>'product_type', '') as product_type,
			coalesce(p.fields->>'vendor', '') as vendor, p.total,
			coalesce((select min(nullif(v.fields->>'price', '')::bigint) from sync_variants v where v.sync_product_id = p.id), 0) as price,
			(select sum(s.quantity) from sync_stocks s join sync_variants v on v.id = s.sync_variant_id where v.sync_product_id = p.id)::bigint as stock
		from (select p.*, count(*) over () as total from sync_products p where `+where+` order by p.id desc limit ? offset ?) p
		order by p.id desc`, append(args, page.Size, page.Offset())...)
	if err != nil {
		return nil, err
	}

	total := 0
	if len(found) > 0 {
		total = found[0].Total
	}

	return pagination.New(found, total, page), addStandings(ctx, found)
}

// Standing is where a product is with one connection.
type Standing struct {
	ConnectionID int64  `json:"connection_id"`
	Standing     string `json:"standing"`
	// Choice is what staff said, or LeaveToRules.
	Choice string `json:"choice"`
	// GoesOffline is whether Slate can take the product offline there.
	GoesOffline bool `json:"goes_offline"`
}

// StandingsOf says where a product is for sale.
func StandingsOf(ctx context.Context, productID int64) ([]Standing, error) {
	product := []Sold{{ID: productID}}
	if err := addStandings(ctx, product); err != nil {
		return nil, err
	}

	e, err := load(ctx)
	if err != nil {
		return nil, err
	}

	choices, err := model.Query[models.SyncChoice]().WhereEq("sync_product_id", productID).Get(ctx)
	if err != nil {
		return nil, err
	}

	standings := []Standing{}
	for _, connectionID := range slices.Sorted(maps.Keys(product[0].Standings)) {
		s := Standing{
			ConnectionID: connectionID, Standing: product[0].Standings[connectionID], Choice: LeaveToRules,
			GoesOffline: e.traits[connectionID].CanWrite(connector.Status),
		}
		if i := slices.IndexFunc(choices, func(c models.SyncChoice) bool { return c.SyncConnectionID == connectionID }); i >= 0 {
			s.Choice = DontSellThere
			if choices[i].Offered {
				s.Choice = SellThere
			}
		}
		standings = append(standings, s)
	}

	return standings, nil
}

func addStandings(ctx context.Context, products []Sold) error {
	e, err := load(ctx)
	if err != nil {
		return err
	}

	ids := make([]int64, len(products))
	for i := range products {
		ids[i], products[i].Standings = products[i].ID, map[int64]string{}
	}

	for _, connectionID := range slices.Sorted(maps.Keys(e.connections)) {
		if !e.takesProducts(connectionID) {
			continue
		}

		standings, err := db.Select[struct {
			ID       int64
			Standing string
		}](ctx, `
			select p.id, case
				when `+isThere+` then case when `+isUnwanted+` and exists (
					select 1 from sync_records r where r.sync_product_id = p.id and r.sync_connection_id = ?
						and r.sync_variant_id is null and r.seen->>'status' = 'draft'
				) then 'offline' else 'there' end
				when `+isUnwanted+` then 'unwanted'
				when exists (
					select 1 from sync_records r where r.sync_product_id = p.id and r.sync_connection_id = ? and r.missing
				) then 'deleted'
				when `+looksThere+` and not `+isConfirmed+` then 'alike'
				when not `+hasOwnSKUs+` then 'no_sku'
				when exists (
					select 1 from sync_records r where r.sync_product_id = p.id and r.sync_connection_id = ? and r.error <> ''
				) then 'refused'
				when `+isWanted+` then 'waiting'
				else 'absent' end as standing
			from sync_products p where p.id = any(?)`,
			connectionID, connectionID, connectionID, connectionID, connectionID, connectionID, connectionID, connectionID, connectionID, ids)
		if err != nil {
			return err
		}

		for _, s := range standings {
			products[slices.Index(ids, s.ID)].Standings[connectionID] = s.Standing
		}
	}

	return nil
}

// Offered says how a choice worked out for a system.
type Offered struct {
	// Products were chosen. Alike were left out, because the system has
	// something that looks the same.
	Products int
	Alike    int
	// NoSKU are among the chosen products, but can't be added yet.
	NoSKU int
	// Staying are for sale in a system where Slate can't take them offline.
	Staying int
}

// Offer stores in which systems staff want products to be for sale. It is
// about the products with these IDs, or without any about the whole selection.
// The choices are by connection.
func Offer(ctx context.Context, s Selection, ids []int64, choices map[int64]string, anyway bool) (map[int64]Offered, error) {
	results := map[int64]Offered{}

	err := changing(ctx, nil, func(ctx context.Context, e *engine) error {
		where, args := "p.id = any(?)", []any{ids}
		if len(ids) == 0 {
			var err error
			if where, args, err = s.where(ctx); err != nil {
				return err
			}
		}

		// The first choice can change what the selection finds for the next...
		products, err := db.Select[int64](ctx, "select p.id from sync_products p where "+where, args...)
		if err != nil {
			return err
		}

		for _, connectionID := range slices.Sorted(maps.Keys(choices)) {
			if !e.takesProducts(connectionID) {
				return &Problem{"choices", "Choose a system that Slate can add products to."}
			}

			offered, err := offer(ctx, connectionID, products, choices[connectionID], anyway)
			if err != nil {
				return err
			}
			if choices[connectionID] == DontSellThere && !e.traits[connectionID].CanWrite(connector.Status) {
				if offered.Staying, err = db.SelectOne[int](ctx, "select count(*) from sync_products p where p.id = any(?) and "+isThere, products, connectionID); err != nil {
					return err
				}
			}
			results[connectionID] = offered
		}

		return nil
	})

	return results, err
}

func offer(ctx context.Context, connectionID int64, products []int64, choice string, anyway bool) (Offered, error) {
	result := Offered{Products: len(products)}

	switch choice {
	case LeaveToRules:
		if _, err := model.Query[models.SyncChoice]().WhereEq("sync_connection_id", connectionID).WhereRaw("sync_product_id = any(?)", products).
			Delete(ctx); err != nil {
			return result, err
		}
	case SellThere, DontSellThere:
		if choice == SellThere && !anyway {
			clear, err := db.Select[int64](ctx, `
				select p.id from sync_products p where p.id = any(?) and (`+isThere+" or "+isConfirmed+" or not "+looksThere+")",
				products, connectionID, connectionID, connectionID)
			if err != nil {
				return result, err
			}
			result.Alike, products = len(products)-len(clear), clear
			result.Products = len(clear)
		}

		now := date.Now(ctx)
		if _, err := db.Exec(ctx, `
			insert into sync_choices as h (sync_connection_id, sync_product_id, offered, anyway, pending, created_at, updated_at)
			select ?::bigint, id, ?::boolean, ?::boolean, true, ?::timestamptz, ?::timestamptz from unnest(?::bigint[]) id
			on conflict (sync_product_id, sync_connection_id)
				do update set offered = excluded.offered, anyway = excluded.anyway or h.anyway and excluded.offered, pending = true, updated_at = excluded.updated_at`,
			connectionID, choice == SellThere, anyway && choice == SellThere, now, now, products); err != nil {
			return result, err
		}

		if choice == SellThere {
			var err error
			if result.NoSKU, err = db.SelectOne[int](ctx, `
				select count(*) from sync_products p where p.id = any(?) and not `+isThere+" and not "+hasOwnSKUs, products, connectionID); err != nil {
				return result, err
			}
		}
	default:
		return result, &Problem{"choices", "Choose what to do."}
	}

	// What this changes for products that are there already is worked out in
	// the background, because there can be thousands...
	_, err := db.Exec(ctx, `
		update sync_products p set reseed = reseed || '["choice"]'::jsonb where p.id = any(?) and `+isThere, products, connectionID)

	return result, err
}

// declined reports whether staff don't want the product in a connection.
func (f *family) declined(connectionID int64) bool {
	choice := f.choices[connectionID]

	return choice != nil && !choice.Offered
}

// apart reports whether a value says nothing about the product elsewhere: it is
// only a draft there because staff took it offline in that system.
func (f *family) apart(field connector.Field, connectionID int64) bool {
	return field == connector.Status && f.declined(connectionID)
}

// live is the status of a product that is for sale in a connection. When the
// status is synced, that decides.
func (f *family) live(connectionID int64) string {
	if ours := f.product.Fields.V[connector.Status]; ours != "" && f.writes(connector.Status, connectionID) {
		return ours
	}

	return connector.Active
}

// chosenStatus is what a choice of staff wants the status to be in a
// connection.
func (f *family) chosenStatus(connectionID int64) (status string, channels []string) {
	if f.declined(connectionID) {
		return connector.Draft, nil
	}

	if status = f.live(connectionID); status == connector.Active {
		channels = f.connections[connectionID].Channels.V
	}

	return status, channels
}

// settleChoice works out whether a choice of staff has to be sent. A choice is
// sent once. What people do in the other system afterwards stands.
func (f *family) settleChoice(r *models.SyncRecord, waiting []connector.Field) []connector.Field {
	choice := f.choices[r.SyncConnectionID]
	if choice == nil || !f.traits[r.SyncConnectionID].CanWrite(connector.Status) {
		if choice != nil {
			choice.Pending = false
		}

		return waiting
	}

	if !choice.Offered || choice.Pending {
		waiting = slices.DeleteFunc(waiting, func(field connector.Field) bool { return field == connector.Status })
	}

	now := r.Seen.V[connector.Status]
	if !choice.Offered && (now == connector.Draft || now == connector.Archived) {
		choice.Pending = false
	}

	if choice.Pending {
		waiting = append(waiting, connector.Status)
	}

	return waiting
}

func (f *family) loadChoices(ctx context.Context) error {
	choices, err := model.Query[models.SyncChoice]().WhereEq("sync_product_id", f.product.ID).Get(ctx)
	if err != nil {
		return err
	}

	f.choices = map[int64]*models.SyncChoice{}
	for _, c := range choices {
		f.choices[c.SyncConnectionID] = &c
		f.before[&c] = choiceState(&c)
	}

	return nil
}

func choiceState(c *models.SyncChoice) string {
	state := ""
	if c.Offered {
		state = "offered"
	}
	if c.Pending {
		state += " pending"
	}

	return state
}

func (f *family) saveChoices(ctx context.Context) error {
	for _, c := range f.choices {
		if f.before[c] != choiceState(c) {
			if err := model.Save(ctx, c); err != nil {
				return err
			}
		}
	}

	return nil
}

// uniteChoices keeps the choices of the first product, and those of the others
// about connections that it has none for.
func uniteChoices(ctx context.Context, productIDs []int64) error {
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`delete from sync_choices h using sync_choices other
			where h.sync_product_id = any(?) and other.sync_product_id = any(?) and other.sync_connection_id = h.sync_connection_id
				and h.sync_product_id <> ? and (other.sync_product_id = ? or other.id < h.id)`, []any{productIDs, productIDs, productIDs[0], productIDs[0]}},
		{"update sync_choices set sync_product_id = ? where sync_product_id = any(?)", []any{productIDs[0], productIDs}},
	} {
		if _, err := db.Exec(ctx, statement.sql, statement.args...); err != nil {
			return err
		}
	}

	return nil
}

// Kinds lists the product types, vendors, and tags that products have, the
// most common first.
type Kinds struct {
	Types   []string `json:"types"`
	Vendors []string `json:"vendors"`
	Tags    []string `json:"tags"`
}

const kindsShown = 300

func KindsOf(ctx context.Context) (Kinds, error) {
	var kinds Kinds

	for _, list := range []struct {
		into *[]string
		from string
	}{
		{&kinds.Types, "(select fields->>'product_type' as name from sync_products) k"},
		{&kinds.Vendors, "(select fields->>'vendor' as name from sync_products) k"},
		{&kinds.Tags, "(select unnest(string_to_array(fields->>'tags', E'\\n')) as name from sync_products) k"},
	} {
		found, err := db.Select[string](ctx, "select name from "+list.from+" where name <> '' group by name order by count(*) desc, name limit ?", kindsShown)
		if err != nil {
			return kinds, err
		}
		*list.into = slices.Concat([]string{}, found)
	}

	return kinds, nil
}

// additionsTo finds products, and new variants of products, that a connection
// doesn't have and should.
//
// A connection only gets what its own store sells, so that one store's
// products don't end up in another's register. Until Slate has a product, it
// belongs to the stores of the connections that do.
func additionsTo(c models.SyncConnection, wanted string, wantedArgs []any, retries bool, now time.Time) (string, []any) {
	return `
	select p.id as product_id, coalesce(o.external_id, '') as external_id, true as adds
	from sync_products p
	left join lateral (
		select min(external_id) as external_id, count(*) as copies from sync_records
		where sync_product_id = p.id and sync_connection_id = ? and sync_variant_id is null and external_id is not null
	) o on true
	where not p.paused and p.reseed = '[]' and coalesce(p.fields->>'title', '') <> '' and coalesce(p.fields->>'status', '') <> 'archived'
		and o.copies < 2
		and not exists (select 1 from sync_records r where r.sync_product_id = p.id and r.unclear <> '' and not r.missing)
		and not exists (
			select 1 from sync_records r where r.sync_product_id = p.id and r.sync_connection_id = ?
				and (r.missing or ? and r.retry_at > ?)
		)
		and exists (
			select 1 from sync_variants v where v.sync_product_id = p.id and not exists (
				select 1 from sync_records r where r.sync_variant_id = v.id and r.sync_connection_id = ? and r.external_id is not null
			)
		)
		and ` + hasOwnSKUs + `
		and (? or case
			when exists (` + inSlate + `) then exists (` + inSlate + ` and ` + models.SoldInSQL("g.id") + `)
			else exists (
				select 1 from sync_records r join sync_connections c on c.id = r.sync_connection_id
				where r.sync_product_id = p.id and r.sync_variant_id is null and r.external_id is not null and c.store_id = ?
			)
		end)
		and ` + wanted, slices.Concat([]any{c.ID, c.ID, retries, now, c.ID, c.Connector == SlateConnector, c.StoreID, c.StoreID, c.StoreID}, wantedArgs)
}

// inSlate finds a synced product p in Slate's own catalog, as g.
const inSlate = `
	select 1 from sync_records r join sync_connections c on c.id = r.sync_connection_id and c.connector = '` + SlateConnector + `'
	join products g on g.id::text = r.external_id
	where r.sync_product_id = p.id and r.sync_variant_id is null`
