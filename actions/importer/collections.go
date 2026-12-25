package importer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/shopify"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// RunCollections copies the collections of a connected system into the store
// that ctx is about.
func RunCollections(ctx context.Context, connection models.SyncConnection, reader connector.CollectionReader) (models.Import, error) {
	j, err := begin(ctx, Collections, connection.Name)
	if err != nil {
		return j.Import, err
	}

	err = reader.ReadCollections(ctx, func(c connector.Collection) error { return j.collection(ctx, c, connection.ID) })

	return j.finish(ctx, err)
}

// collections reads a file in the format of Matrixify, an app that exports
// what Shopify itself doesn't. Its sheet called Collections has one row for each
// condition. The older Smart Collections and Custom Collections have one for
// each rule or product.
func (j *job) collections(ctx context.Context, rows []row) error {
	if err := require(rows, "title"); err != nil {
		return err
	}

	for _, group := range groups(rows, func(r row) string { return cmp.Or(r.get("handle"), catalog.Handle(r.get("title")), r.get("id")) }) {
		if err := j.collection(ctx, readCollection(ctx, group), 0); err != nil {
			return err
		}
	}

	return nil
}

func readCollection(ctx context.Context, rows []row) connector.Collection {
	// Files that people wrote may only have these in a collection's first row...
	first := func(columns ...string) string {
		for _, r := range rows {
			if value := r.get(columns...); value != "" {
				return value
			}
		}

		return ""
	}

	c := connector.Collection{
		Handle: first("handle"), Title: first("title"), Description: first("body html", "body (html)"), Sort: shopify.Sort(first("sort order")),
		SEOTitle: first("metafield: title_tag"), SEODescription: first("metafield: description_tag"),
		ImageURL: first("image src"), ImageAlt: first("image alt text"),
	}

	old := shopify.Group{Any: anyIsEnough(first("must match"))}
	var sources []string
	bySource := map[string]*shopify.Group{}

	for _, r := range rows {
		if field := r.get("rule: product column"); field != "" {
			condition := shopify.Condition{Field: field, Relation: r.get("rule: relation")}
			if value := r.get("rule: condition"); value != "" {
				condition.Values = []string{value}
			}
			old.Conditions = append(old.Conditions, condition)
		}

		if handle := r.get("product: handle"); handle != "" {
			c.Picks = append(c.Picks, connector.Pick{Handle: handle})
		}

		field := r.get("condition: field")
		if field == "" {
			continue
		}

		name := cmp.Or(r.get("source: id"), r.get("source: title"))
		group := bySource[name]
		if group == nil {
			group = &shopify.Group{}
			sources, bySource[name] = append(sources, name), group
		}

		kind := strings.ToLower(r.get("source: type"))
		values := splitValues(r.get("condition: value"))

		switch {
		case strings.EqualFold(r.get("inclusion: type"), "exclude"):
			group.Refused = "it leaves out some of the products that its conditions find"
		case kind == "collections" || strings.HasPrefix(kind, "app"):
			group.Refused = "it gets products from another collection or an app"
		case strings.EqualFold(field, "manual selection"):
			for _, value := range values {
				// A variant is "handle | Variant title"...
				handle, _, _ := strings.Cut(value, "|")
				c.Picks = append(c.Picks, connector.Pick{Handle: strings.TrimSpace(handle)})
			}
		default:
			group.Any = group.Any || anyIsEnough(r.get("inclusion: match"))
			group.Conditions = append(group.Conditions, shopify.Condition{
				Field: field, Relation: r.get("condition: relation"), Values: values, All: strings.EqualFold(r.get("condition: match"), "and"),
			})
		}
	}

	all := []shopify.Group{old}
	for _, name := range sources {
		all = append(all, *bySource[name])
	}

	c.Rules, c.AnyRule, c.Refused = shopify.Rules(all, store.From(ctx).Currency)

	return c
}

func anyIsEnough(match string) bool { return strings.HasPrefix(strings.ToLower(match), "any") }

// splitValues reads a list with commas between its values, in which \, is a
// comma that belongs to a value.
func splitValues(text string) []string {
	const comma = "\x00"
	values := list(strings.ReplaceAll(text, `\,`, comma))
	for i := range values {
		values[i] = strings.ReplaceAll(values[i], comma, ",")
	}

	return values
}

// collection saves one collection. The connection says whose IDs its picks
// have, if any.
func (j *job) collection(ctx context.Context, c connector.Collection, connectionID int64) error {
	c.Handle = catalog.Handle(cmp.Or(c.Handle, c.Title))
	c.Title = cmp.Or(c.Title, c.Handle)
	if c.Handle == "" {
		return nil
	}

	note := func(format string, args ...any) {
		if len(j.Problems.V) < maxProblems {
			j.Problems.V = append(j.Problems.V, c.Title+": "+fmt.Sprintf(format, args...))
		}
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		known, err := model.Query[models.Collection]().WhereEq("store_id", store.From(ctx).ID).WhereEq("handle", c.Handle).Exists(ctx)
		if err != nil {
			return err
		}

		collection, err := catalog.Collection(ctx, c.Handle, c.Title)
		if err != nil {
			return err
		}

		collection.Title, collection.Description = c.Title, c.Description
		collection.SEOTitle, collection.SEODescription = c.SEOTitle, c.SEODescription
		collection.ImageURL, collection.ImageAlt = c.ImageURL, c.ImageAlt
		if c.Sort != "" {
			collection.Sort = c.Sort
		}

		if c.Refused == "" {
			rules := make([]models.CollectionRule, len(c.Rules))
			for i, r := range c.Rules {
				rules[i] = models.CollectionRule{Field: r.Field, Operator: r.Operator, Values: r.Values}
			}
			collection.Rules, collection.AnyRule = db.NewJSON(rules), c.AnyRule
		}

		if collection, err = catalog.SaveCollection(ctx, collection); err != nil {
			return err
		}

		ids, missing, err := findPicks(ctx, c.Picks, connectionID)
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			if err := catalog.Pick(ctx, collection, ids...); err != nil {
				return err
			}
		}

		j.count(!known)

		if collection.Handle != c.Handle {
			note("another store already uses the address %q, so this one is at %q.", c.Handle, collection.Handle)
		}
		if c.Refused != "" {
			note("its rules weren't copied, because %s. Open the collection and choose rules that come close.", c.Refused)
		}
		if missing > 0 {
			note("%d of the products that were picked by hand aren't in Slate. Import the products first, and then the collections again.", missing)
		}

		return nil
	})

	if problem, ok := errors.AsType[*catalog.Problem](err); ok {
		j.Skipped++
		note("%s", problem.Message)

		return nil
	}

	return err
}

// findPicks looks up products by what the connection calls them, or else by
// their handles.
func findPicks(ctx context.Context, picks []connector.Pick, connectionID int64) (ids []int64, missing int, err error) {
	type match struct {
		Name string
		ID   int64
	}

	for batch := range slices.Chunk(picks, 500) {
		var external, handles []string
		for _, pick := range batch {
			external, handles = append(external, pick.ID), append(handles, catalog.Handle(pick.Handle))
		}

		known := map[string]int64{}
		if connectionID != 0 {
			found, err := db.Select[match](ctx, `
				select theirs.external_id as name, ours.external_id::bigint as id
				from sync_records theirs
				join sync_records ours on ours.sync_product_id = theirs.sync_product_id and ours.sync_variant_id is null and ours.external_id is not null
				join sync_connections slate on slate.id = ours.sync_connection_id and slate.connector = 'slate'
				where theirs.sync_connection_id = ? and theirs.sync_variant_id is null and theirs.external_id = any(?)`, connectionID, external)
			if err != nil {
				return nil, 0, err
			}
			for _, m := range found {
				known[m.Name] = m.ID
			}
		}

		found, err := models.Kept[models.Product]().WhereIn("handle", handles).Get(ctx)
		if err != nil {
			return nil, 0, err
		}
		byHandle := map[string]int64{}
		for _, p := range found {
			byHandle[p.Handle] = p.ID
		}

		for i, pick := range batch {
			if id := cmp.Or(known[pick.ID], byHandle[handles[i]]); id != 0 {
				ids = append(ids, id)
			} else {
				missing++
			}
		}
	}

	return ids, missing, nil
}
