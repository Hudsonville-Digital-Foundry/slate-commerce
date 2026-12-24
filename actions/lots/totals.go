package lots

import (
	"context"

	"go.laravel.com/db"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// worth is what one copy of a card is worth: its market price, or what the
// store asks when the market has none.
const worth = "coalesce(cv.market_price, v.price)"

// Totals add up the cards of a lot.
type Totals struct {
	LotID int64 `json:"-"`
	Cards int64 `json:"cards"`
	Value int64 `json:"value"`
	// Added is the value of what came from the store's stock, and Removed of what
	// came in with the lot and went to the store.
	AddedCards   int64 `json:"added_cards"`
	Added        int64 `json:"added"`
	RemovedCards int64 `json:"removed_cards"`
	Removed      int64 `json:"removed"`
	// Price is what the lot costs its buyer, and Margin what the store earns.
	Price  int64 `json:"price" db:"-"`
	Margin int64 `json:"margin" db:"-"`
}

// TotalsOf adds up lots, by their ID.
func TotalsOf(ctx context.Context, lots []models.Lot) (map[int64]Totals, error) {
	ids := make([]int64, len(lots))
	for i, lot := range lots {
		ids[i] = lot.ID
	}

	rows, err := db.Select[Totals](ctx, `
		select lot_id, sum(quantity)::bigint as cards, sum(quantity * worth)::bigint as value,
			sum(greatest(quantity - bought, 0))::bigint as added_cards, sum(greatest(quantity - bought, 0) * worth)::bigint as added,
			sum(greatest(bought - quantity, 0))::bigint as removed_cards, sum(greatest(bought - quantity, 0) * worth)::bigint as removed
		from (
			select c.lot_id, c.quantity, c.bought, coalesce(c.value, `+worth+`) as worth
			from lot_cards c join variants v on v.id = c.variant_id left join card_variants cv on cv.variant_id = v.id
			where c.lot_id = any(?)
		) cards group by lot_id`, ids)
	if err != nil {
		return nil, err
	}

	totals := map[int64]Totals{}
	for _, t := range rows {
		totals[t.LotID] = t
	}

	for _, lot := range lots {
		t := totals[lot.ID]
		if t.Price = (t.Value*lot.Percent + 50) / 100; lot.Price != nil {
			t.Price = *lot.Price
		}
		t.Margin = t.Price - lot.Cost - t.Added + t.Removed
		totals[lot.ID] = t
	}

	return totals, nil
}
