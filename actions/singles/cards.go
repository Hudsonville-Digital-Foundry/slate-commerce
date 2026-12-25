package singles

import (
	"context"
	"slices"

	"go.laravel.com/db"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

// CatalogGames lists the games that staff can search for cards of. When a
// catalog can't be reached, problem says so and the others still count.
func CatalogGames(ctx context.Context) (games []card.Game, problem string, err error) {
	catalogs, err := module.From(ctx).CardCatalogs(ctx)
	if err != nil {
		return nil, "", err
	}

	games = []card.Game{}
	for _, catalog := range catalogs {
		found, err := catalog.Provider.Games(ctx)
		if err != nil {
			problem = catalog.Name + " can't be reached now, so its games are missing."
		}

		for _, g := range found {
			if !slices.ContainsFunc(games, func(other card.Game) bool { return other.ID == g.ID }) {
				games = append(games, g)
			}
		}
	}

	return games, problem, nil
}

// Search asks the first catalog that has the game.
func Search(ctx context.Context, query card.Query) ([]card.Card, error) {
	catalogs, err := module.From(ctx).CardCatalogs(ctx)
	if err != nil {
		return nil, err
	}

	for _, catalog := range catalogs {
		games, err := catalog.Provider.Games(ctx)
		if err != nil {
			return nil, err
		}

		if slices.ContainsFunc(games, func(g card.Game) bool { return g.ID == query.Game }) {
			return catalog.Provider.Search(ctx, query)
		}
	}

	return []card.Card{}, nil
}

func Find(ctx context.Context, source, sourceID, language string) (card.Card, error) {
	catalogs, err := module.From(ctx).CardCatalogs(ctx)
	if err != nil {
		return card.Card{}, err
	}

	for _, catalog := range catalogs {
		if catalog.ID == source {
			return catalog.Provider.Find(ctx, sourceID, language)
		}
	}

	return card.Card{}, card.ErrNotFound
}

// Have is what the store has of a card in one state.
type Have struct {
	Condition string `json:"condition"`
	Finish    string `json:"finish"`
	Grader    string `json:"grader"`
	Grade     string `json:"grade"`
	Price     int64  `json:"price"`
	OnHand    int64  `json:"on_hand"`
}

// HaveOf lists the copies of a card that the store has had.
func HaveOf(ctx context.Context, c card.Card) ([]Have, error) {
	known, err := findCard(ctx, c)
	if err != nil || known.ID == 0 {
		return []Have{}, err
	}

	have, err := db.Select[Have](ctx, `
		select cv.condition, cv.finish, cv.grader, cv.grade, v.price, coalesce(sum(l.on_hand) filter (where o.deleted_at is null), 0)::bigint as on_hand
		from card_variants cv
		join variants v on v.id = cv.variant_id and v.deleted_at is null
		left join inventory_levels l on l.variant_id = v.id
		left join locations o on o.id = l.location_id
		where cv.card_id = ?
		group by cv.id, v.id order by v.position`, known.ID)
	if have == nil {
		have = []Have{}
	}

	return have, err
}

// OwnedGame is a game that the store has cards of.
type OwnedGame struct {
	Game     string `json:"id"`
	GameName string `json:"name"`
}

func Games(ctx context.Context) ([]OwnedGame, error) {
	games, err := db.Select[OwnedGame](ctx, "select game, min(game_name) as game_name from cards group by game order by 2")
	if games == nil {
		games = []OwnedGame{}
	}

	return games, err
}
