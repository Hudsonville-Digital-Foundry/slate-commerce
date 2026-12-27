package singles

import (
	"context"
	"log/slog"
	"slices"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

// mostLookups is how many cards of a search Settle asks the details of.
const mostLookups = 5

// Settle finds a card that a recognizer saw in the store's own catalogs, so that
// it is the same card as when staff look it up. Without a catalog that knows it,
// it stays what the recognizer made of it.
func Settle(ctx context.Context, seen card.Card) (card.Card, error) {
	catalogs, err := module.From(ctx).CardCatalogs(ctx)
	if err != nil {
		return seen, err
	}

	for _, catalog := range catalogs {
		// A price source counts every question, and tells no more than the
		// recognizer does...
		if _, counts := catalog.Provider.(card.Pricer); counts {
			continue
		}

		games, err := catalog.Provider.Games(ctx)
		if err == nil && slices.ContainsFunc(games, func(g card.Game) bool { return g.ID == seen.Game.ID }) {
			var known card.Card
			if known, err = settleWith(ctx, catalog.Provider, seen); err == nil && known.SourceID != "" {
				return known, nil
			}
		}
		if err != nil {
			slog.WarnContext(ctx, "a card catalog could not be reached for a scan", "catalog", catalog.ID, "error", err)
		}
	}

	return seen, nil
}

func settleWith(ctx context.Context, catalog card.Catalog, seen card.Card) (card.Card, error) {
	queries := []card.Query{{Name: seen.Name, Number: seen.Number}, {Name: seen.Name}}
	if seen.SetCode != "" {
		queries = slices.Insert(queries, 0, card.Query{Name: seen.Name, Set: seen.SetCode})
	}

	for _, query := range queries {
		query.Game, query.Language = seen.Game.ID, seen.Language

		cards, err := catalog.Search(ctx, query)
		if err != nil {
			return card.Card{}, err
		}

		cards = slices.DeleteFunc(cards, func(c card.Card) bool { return !card.SameNumber(c.Number, seen.Number) })
		for _, c := range cards[:min(len(cards), mostLookups)] {
			// A search may leave out the set and the finishes...
			if len(c.Finishes) == 0 {
				if c, err = catalog.Find(ctx, c.SourceID, c.Language); err != nil {
					return card.Card{}, err
				}
			}

			if c.SameSet(seen) || seen.Refs.TCGplayer != "" && c.Refs.TCGplayer == seen.Refs.TCGplayer {
				return c, nil
			}
		}
	}

	return card.Card{}, nil
}
