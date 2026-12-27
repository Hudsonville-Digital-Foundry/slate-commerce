package catalog

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func members(c models.Collection) (condition, error) {
	picked := condition{"select cp.product_id from collection_product cp where cp.collection_id = ?", []any{c.ID}}
	if len(c.Rules.V) == 0 {
		return picked, nil
	}

	found, err := ours.fits(c.Rules.V, c.AnyRule)

	return condition{picked.sql + " union all select p.id from products p where " + found.sql, append(picked.args, found.args...)}, err
}

// In narrows a list of products to those of a collection.
func In(query *model.Builder[models.Product], c models.Collection) (*model.Builder[models.Product], error) {
	inside, err := members(c)

	return query.WhereRaw("products.id in ("+inside.sql+")", inside.args...), err
}

// Tagged narrows a list of products to those with a tag, however it is written.
func Tagged(query *model.Builder[models.Product], tag string) *model.Builder[models.Product] {
	return query.WhereRaw("slate_tag_keys(products.tags) && array[slate_tag_key(?)]", tag)
}

// Order sorts products. The price is an SQL expression for a variant v.
func Order(query *model.Builder[models.Product], sort, price string) *model.Builder[models.Product] {
	// One-of-a-kind copies that sold don't count, unless there is nothing else...
	lowest := "(select coalesce(min(" + price + ") filter (where not v.one_of_a_kind or " + inventory.BuyableSQL + "), min(" + price + ")) from variants v " +
		"where v.product_id = products.id and v.deleted_at is null)"

	switch sort {
	case models.SortOldest:
		return query.OrderBy("created_at").OrderBy("id")
	case models.SortTitle:
		query = query.OrderBy("title")
	case models.SortTitleDown:
		query = query.OrderByDesc("title")
	case models.SortPrice:
		query = query.OrderByRaw(lowest)
	case models.SortPriceDown:
		query = query.OrderByRaw(lowest + " desc")
	default:
		query = query.OrderByDesc("created_at")
	}

	return query.OrderByDesc("id")
}

// Counts says how many products each collection has, by its ID. Drafts only
// count when they are asked for.
func Counts(ctx context.Context, collections []models.Collection, drafts bool) (map[int64]int, error) {
	counts := make(map[int64]int, len(collections))

	for _, c := range collections {
		query := models.OnSale(c.StoreID)
		if drafts {
			query = models.Kept[models.Product]().Scope(models.SoldIn(c.StoreID))
		}

		query, err := In(query, c)
		if err != nil {
			return nil, err
		}

		count, err := query.Count(ctx)
		if err != nil {
			return nil, err
		}
		counts[c.ID] = int(count)
	}

	return counts, nil
}

// SaveCollection creates a collection, or replaces the one with the same ID. The
// products that staff picked stay in it.
func SaveCollection(ctx context.Context, c models.Collection) (models.Collection, error) {
	c.Title = strings.TrimSpace(c.Title)
	c.Handle = Handle(cmp.Or(c.Handle, c.Title))
	c.Sort = cmp.Or(c.Sort, models.SortNewest)
	c.StoreID = cmp.Or(c.StoreID, store.From(ctx).ID)

	switch {
	case c.Title == "":
		return c, &Problem{"title", "Give the collection a title."}
	case c.Handle == "":
		return c, &Problem{"handle", "Give the collection a handle made of letters and numbers."}
	case !slices.Contains(models.Sorts, c.Sort):
		return c, &Problem{"sort", "Choose one of the orders."}
	}

	rules, err := ours.tidy(c.Rules.V)
	if err != nil {
		return c, err
	}
	c.Rules = db.NewJSON(rules)

	c.Description = images.ShortIn(ctx, c.Description)
	c.ImageURL, c.StoredImageID, c.StoredImage = store.Relative(ctx, strings.TrimSpace(c.ImageURL)), nil, nil
	stored, err := images.Find(ctx, c.ImageURL)
	if err != nil {
		return c, err
	}
	if stored != nil {
		c.ImageURL, c.StoredImageID = images.URL(*stored), &stored.ID
	}

	topic := outbox.CollectionUpdated
	if c.ID == 0 {
		topic = outbox.CollectionCreated
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := models.Save(ctx, c.ID, &c); err != nil {
			return err
		}

		return announce(ctx, topic, c)
	})
	if db.IsUniqueViolation(err) {
		return c, &Problem{"handle", "Another collection already has this handle. Stores can't share one."}
	}

	return c, err
}

func announce(ctx context.Context, topic string, c models.Collection) error {
	return outbox.Publish(ctx, topic, map[string]any{"collection_id": c.ID, "store_id": c.StoreID, "handle": c.Handle})
}

func DeleteCollection(ctx context.Context, c models.Collection) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Delete(ctx, &c); err != nil {
			return err
		}

		return announce(ctx, outbox.CollectionDeleted, c)
	})
}

// Pick puts products in a collection by hand.
func Pick(ctx context.Context, c models.Collection, productIDs ...int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		for batch := range slices.Chunk(productIDs, 500) {
			args := []any{c.ID}
			for _, id := range batch {
				args = append(args, id)
			}

			_, err := db.Exec(ctx, `insert into collection_product (collection_id, product_id)
				select ?, id from products where deleted_at is null and id in (?`+strings.Repeat(", ?", len(batch)-1)+`)
				on conflict do nothing`, args...)
			if err != nil {
				return err
			}
		}

		return announce(ctx, outbox.CollectionUpdated, c)
	})
}

// Unpick undoes Pick. A product that the rules find stays.
func Unpick(ctx context.Context, c models.Collection, productID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "delete from collection_product where collection_id = ? and product_id = ?", c.ID, productID); err != nil {
			return err
		}

		return announce(ctx, outbox.CollectionUpdated, c)
	})
}

// Collection finds a collection of the store that ctx is about by its handle,
// and creates it when there is none. When another store has the handle, it
// gets one with a number.
func Collection(ctx context.Context, handle, title string) (models.Collection, error) {
	for n := 1; ; n++ {
		attempt := handle
		if n > 1 {
			attempt += "-" + strconv.Itoa(n)
		}

		collection, created, err := model.FirstOrCreate[models.Collection](ctx,
			db.Values{"handle": attempt}, db.Values{"store_id": store.From(ctx).ID, "title": title, "description": ""})
		if err == nil && created {
			err = announce(ctx, outbox.CollectionCreated, collection)
		}
		if err != nil || collection.StoreID == store.From(ctx).ID {
			return collection, err
		}
	}
}
