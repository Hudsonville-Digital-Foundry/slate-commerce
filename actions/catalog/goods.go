package catalog

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const mostGoods = 100

// CheckGoods tidies what staff chose for the store that ctx is about.
func CheckGoods(ctx context.Context, chosen []models.Goods) ([]models.Goods, error) {
	tidied := []models.Goods{}

	for _, g := range chosen {
		switch g.Kind {
		case models.GoodsTag:
			g.ID, g.Tag = 0, strings.TrimSpace(g.Tag)
			if g.Tag == "" {
				return nil, &Problem{"applies_to", "Enter a tag."}
			}
		case models.GoodsProduct, models.GoodsCollection:
			g.Tag = ""
		default:
			return nil, &Problem{"applies_to", "Choose a product, a tag, or a collection."}
		}

		g.Name = ""
		if !slices.Contains(tidied, g) {
			tidied = append(tidied, g)
		}
	}

	if len(tidied) > mostGoods {
		return nil, &Problem{"applies_to", "Choose up to 100. A tag or a collection can stand for many products."}
	}

	named := slices.Clone(tidied)
	if err := NameGoods(ctx, named); err != nil {
		return nil, err
	}
	if slices.ContainsFunc(named, func(g models.Goods) bool { return g.Name == "" }) {
		return nil, &Problem{"applies_to", "One of these products or collections isn't there anymore. Take it out, and save again."}
	}

	return tidied, nil
}

// NameGoods looks up what the products and collections are called. Those that
// are gone stay without a name.
func NameGoods(ctx context.Context, lists ...[]models.Goods) error {
	ids := map[string][]int64{}
	for _, list := range lists {
		for _, g := range list {
			ids[g.Kind] = append(ids[g.Kind], g.ID)
		}
	}

	names := map[models.Goods]string{}

	if wanted := ids[models.GoodsProduct]; len(wanted) > 0 {
		found, err := models.Kept[models.Product]().WhereIn("id", wanted).Get(ctx)
		if err != nil {
			return err
		}
		for _, p := range found {
			names[models.Goods{Kind: models.GoodsProduct, ID: p.ID}] = p.Title
		}
	}

	if wanted := ids[models.GoodsCollection]; len(wanted) > 0 {
		found, err := model.Query[models.Collection]().WhereEq("store_id", store.From(ctx).ID).WhereIn("id", wanted).Get(ctx)
		if err != nil {
			return err
		}
		for _, c := range found {
			names[models.Goods{Kind: models.GoodsCollection, ID: c.ID}] = c.Title
		}
	}

	for _, list := range lists {
		for i, g := range list {
			list[i].Name = g.Tag
			if g.Kind != models.GoodsTag {
				list[i].Name = names[models.Goods{Kind: g.Kind, ID: g.ID}]
			}
		}
	}

	return nil
}

// Among narrows a list of products to those that were chosen, which is all of
// them when nothing was.
func Among(ctx context.Context, query *model.Builder[models.Product], chosen []models.Goods) (*model.Builder[models.Product], error) {
	if len(chosen) == 0 {
		return query, nil
	}

	var collectionIDs []int64
	parts := []condition{}

	for _, g := range chosen {
		switch g.Kind {
		case models.GoodsProduct:
			parts = append(parts, condition{"products.id = ?", []any{g.ID}})
		case models.GoodsTag:
			parts = append(parts, condition{"slate_tag_keys(products.tags) && array[slate_tag_key(?)]", []any{g.Tag}})
		case models.GoodsCollection:
			collectionIDs = append(collectionIDs, g.ID)
		}
	}

	if len(collectionIDs) > 0 {
		collections, err := model.Query[models.Collection]().WhereIn("id", collectionIDs).Get(ctx)
		if err != nil {
			return nil, err
		}

		for _, c := range collections {
			inside, err := members(c)
			if err != nil {
				return nil, err
			}
			parts = append(parts, condition{"products.id in (" + inside.sql + ")", inside.args})
		}
	}

	if len(parts) == 0 {
		return query.WhereRaw("false"), nil
	}

	fits := join(parts, "or")

	return query.WhereRaw(fits.sql, fits.args...), nil
}
