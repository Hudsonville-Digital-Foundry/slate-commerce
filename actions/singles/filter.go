package singles

import (
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Filter narrows the card variants down.
type Filter struct {
	Search    string `json:"search"`
	Game      string `json:"game"`
	Condition string `json:"condition"`
	// Show is empty for what is in stock, or all, or waiting for the prices that
	// staff have to look at.
	Show string `json:"show"`
	// ID finds one of them, or everything when it is 0.
	ID int64 `json:"id,omitzero"`
}

const (
	graded  = "graded"
	inStock = `variant_id in (select l.variant_id from inventory_levels l join locations o on o.id = l.location_id
		where l.on_hand > 0 and o.deleted_at is null)`
)

func (f Filter) Query() *model.Builder[models.CardVariant] {
	q := Kept()

	if f.Search != "" {
		// All words have to be somewhere, so "bolt m10" finds one printing...
		q = q.WhereRaw(`not exists (select 1 from regexp_split_to_table(lower(trim(?)), '\s+') word where position(word in (
			select lower(concat_ws(' ', c.name, c.set_name, c.set_code, c.number, card_variants.cert_number, v.sku))
			from cards c, variants v where c.id = card_variants.card_id and v.id = card_variants.variant_id)) = 0)`, f.Search)
	}
	if f.Game != "" {
		q = q.WhereRaw("card_id in (select id from cards where game = ?)", f.Game)
	}
	if f.Condition == graded {
		q = q.WhereNe("grader", "")
	} else if f.Condition != "" {
		q = q.WhereEq("condition", f.Condition)
	}

	if f.ID != 0 {
		q = q.WhereEq("id", f.ID)
	}

	switch f.Show {
	case "":
		q = q.WhereRaw(inStock)
	case "waiting":
		q = q.WhereNotNull("proposed_price")
	}

	return q
}
