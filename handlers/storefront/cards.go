package storefront

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type cardFacts struct {
	Game     string `json:"game"`
	GameName string `json:"game_name"`
	SetCode  string `json:"set_code"`
	SetName  string `json:"set_name"`
	Number   string `json:"number"`
	Name     string `json:"name"`
	Rarity   string `json:"rarity"`
	Language string `json:"language"`
}

type cardCopies struct {
	Condition  string `json:"condition"`
	Finish     string `json:"finish"`
	Grader     string `json:"grader"`
	Grade      string `json:"grade"`
	CertNumber string `json:"cert_number"`
}

// CardQuery narrows a list of products to trading cards.
type CardQuery struct {
	Singles   string `json:"singles"`
	Game      string `json:"game"`
	Set       string `json:"set"`
	Condition string `json:"condition"`
	InStock   bool   `json:"in_stock"`
}

// sellable is true for a variant v that a shopper can buy now.
const sellable = `(v.deleted_at is null and (not v.track_inventory or exists (
	select 1 from inventory_levels l join locations o on o.id = l.location_id
	where l.variant_id = v.id and o.sells_online and o.deleted_at is null and l.on_hand > l.committed)))`

func (q CardQuery) narrow(query *model.Builder[models.Product]) *model.Builder[models.Product] {
	switch q.Singles {
	case "only":
		query = query.WhereRaw("exists (select 1 from cards c where c.product_id = products.id)")
	case "none":
		query = query.WhereRaw("not exists (select 1 from cards c where c.product_id = products.id)")
	}

	if q.Game != "" {
		query = query.WhereRaw("exists (select 1 from cards c where c.product_id = products.id and c.game = ?)", q.Game)
	}
	if q.Set != "" {
		query = query.WhereRaw("exists (select 1 from cards c where c.product_id = products.id and c.set_name = ?)", q.Set)
	}

	if q.Condition != "" {
		condition := q.Condition
		if condition == "graded" {
			condition = ""
		}

		query = query.WhereRaw(`exists (select 1 from variants v join card_variants cv on cv.variant_id = v.id
			where v.product_id = products.id and cv.condition = ? and `+sellable+")", condition)
	}
	if q.InStock {
		query = query.WhereRaw("exists (select 1 from variants v where v.product_id = products.id and " + sellable + ")")
	}

	return query
}

func loadCards(ctx context.Context, productIDs []int64) (map[int64]*cardFacts, map[int64]*cardCopies, error) {
	cards, err := model.Query[models.Card]().WhereIn("product_id", productIDs).Get(ctx)
	if err != nil || len(cards) == 0 {
		return nil, nil, err
	}

	facts, ids := map[int64]*cardFacts{}, []int64{}
	for _, c := range cards {
		facts[c.ProductID] = &cardFacts{c.Game, c.GameName, c.SetCode, c.SetName, c.Number, c.Name, c.Rarity, c.Language}
		ids = append(ids, c.ID)
	}

	rows, err := model.Query[models.CardVariant]().WhereIn("card_id", ids).Get(ctx)

	copies := map[int64]*cardCopies{}
	for _, v := range rows {
		copies[v.VariantID] = &cardCopies{v.Condition, v.Finish, v.Grader, v.Grade, v.CertNumber}
	}

	return facts, copies, err
}

type cardGame struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Sets []cardSet `json:"sets"`
}

type cardSet struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// IndexCardGames lists what there is to filter single cards by.
func IndexCardGames(r *web.Request) *web.Response {
	type row struct {
		Game     string
		GameName string
		SetName  string
		Count    int
	}

	id := store.From(r).ID
	rows, err := db.Select[row](r, `
		select c.game, min(c.game_name) over (partition by c.game) as game_name, c.set_name, count(*)::int as count
		from cards c join products p on p.id = c.product_id
		where p.status = ? and p.deleted_at is null and `+models.SoldInSQL("p.id")+` and exists (select 1 from variants v where v.product_id = p.id and `+sellable+`)
		group by c.game, c.game_name, c.set_name
		order by 2, 1, 3`, models.ProductActive, id, id)
	if err != nil {
		return web.Fail(err)
	}

	games := []cardGame{}
	for _, row := range rows {
		if len(games) == 0 || games[len(games)-1].ID != row.Game {
			games = append(games, cardGame{ID: row.Game, Name: row.GameName, Sets: []cardSet{}})
		}

		sets := &games[len(games)-1].Sets
		if last := len(*sets) - 1; last >= 0 && (*sets)[last].Name == row.SetName {
			(*sets)[last].Count += row.Count
		} else {
			*sets = append(*sets, cardSet{row.SetName, row.Count})
		}
	}

	return cached(web.JSON(games))
}
