// Package lots handles many single cards that are bought or sold together.
package lots

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Problem is something that whoever changes a lot has to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Open finds a lot that isn't sold.
func Open(ctx context.Context, id int64) (models.Lot, error) {
	lot, err := model.Query[models.Lot]().WhereEq("id", id).WhereEq("status", models.LotOpen).First(ctx)
	if db.IsNotFound(err) {
		return lot, &Problem{"lot", "This lot is sold or was deleted."}
	}

	return lot, err
}

// Save creates a lot, or changes one that isn't sold.
func Save(ctx context.Context, lot *models.Lot) error {
	lot.Name = strings.TrimSpace(lot.Name)

	switch {
	case lot.Name == "":
		return &Problem{"name", "Enter a name, such as who it is for."}
	case lot.Cost < 0:
		return &Problem{"cost", "What you paid can't be negative."}
	case lot.Percent < 1 || lot.Percent > 1000:
		return &Problem{"percent", "Enter a percentage between 1 and 1,000."}
	case lot.Price != nil && *lot.Price < 0:
		return &Problem{"price", "A price can't be negative."}
	}

	if lot.ID == 0 {
		lot.Status = models.LotOpen

		return model.Create(ctx, lot)
	}

	return change(ctx, lot.ID, func(ctx context.Context, current models.Lot) error {
		return model.Update(ctx, &current, db.Values{
			"name": lot.Name, "buyer": lot.Buyer, "note": lot.Note, "cost": lot.Cost, "percent": lot.Percent, "price": lot.Price,
		})
	})
}

// change locks an open lot, so that its cards and its sale can't cross.
func change(ctx context.Context, id int64, do func(ctx context.Context, lot models.Lot) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		lot, err := model.Query[models.Lot]().WhereEq("id", id).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if lot.Status != models.LotOpen {
			return &Problem{"lot", "This lot is sold. Undo the sale to change it."}
		}

		return do(ctx, lot)
	})
}

// Delete puts the cards of a lot back on sale.
func Delete(ctx context.Context, id int64, userID *int64) error {
	return change(ctx, id, func(ctx context.Context, lot models.Lot) error {
		cards, err := cardsOf(ctx, id)
		if err != nil {
			return err
		}

		if err := inventory.Apply(ctx, moves(cards, lot, models.MovementReleased, 0, -1, userID)...); err != nil {
			return err
		}

		return model.Delete(ctx, &lot)
	})
}

func cardsOf(ctx context.Context, lotID int64) ([]models.LotCard, error) {
	return model.Query[models.LotCard]().WhereEq("lot_id", lotID).OrderBy("id").Get(ctx)
}

// moves changes the stock by onHand and committed for each unit in the lot.
func moves(cards []models.LotCard, lot models.Lot, kind string, onHand, committed int64, userID *int64) []inventory.Movement {
	movements := []inventory.Movement{}
	for _, c := range cards {
		if c.Quantity > 0 {
			movements = append(movements, movement(c, lot, kind, onHand*c.Quantity, committed*c.Quantity, userID))
		}
	}

	return movements
}

func movement(c models.LotCard, lot models.Lot, kind string, onHand, committed int64, userID *int64) inventory.Movement {
	return inventory.Movement{
		VariantID: c.VariantID, LocationID: c.LocationID, OnHand: onHand, Committed: committed, Kind: kind,
		Reason: "Lot " + lot.Name, Key: "lot:" + rand.Text(), Cause: inventory.Cause{UserID: userID},
	}
}

// Wanted asks for copies of a card.
type Wanted struct {
	VariantID int64
	Quantity  int64
}

// Short is what the store doesn't have enough of.
type Short struct {
	VariantID int64
	Missing   int64
}

// Put moves cards from the store's stock to a lot. It takes what there is and
// returns what is missing.
func Put(ctx context.Context, lotID int64, wanted []Wanted, userID *int64) ([]Short, error) {
	var short []Short

	err := change(ctx, lotID, func(ctx context.Context, lot models.Lot) error {
		var err error
		short, err = put(ctx, lot, wanted, userID)

		return err
	})

	return short, err
}

func put(ctx context.Context, lot models.Lot, wanted []Wanted, userID *int64) ([]Short, error) {
	ids := make([]int64, len(wanted))
	for i, w := range wanted {
		ids[i] = w.VariantID
	}

	levels, err := db.Select[models.InventoryLevel](ctx, `
		select l.* from inventory_levels l join locations o on o.id = l.location_id
		where l.variant_id = any(?) and o.deleted_at is null
		order by l.variant_id, o.position, l.location_id
		for update of l`, ids)
	if err != nil {
		return nil, err
	}

	short := []Short{}

	for _, w := range wanted {
		for i := range levels {
			take := min(w.Quantity, levels[i].Available())
			if levels[i].VariantID != w.VariantID || take <= 0 {
				continue
			}

			c := models.LotCard{VariantID: w.VariantID, LocationID: levels[i].LocationID, Quantity: take}
			if err := add(ctx, lot, c, movement(c, lot, models.MovementReserved, 0, take, userID)); err != nil {
				return nil, err
			}

			levels[i].Committed += take
			w.Quantity -= take
		}

		if w.Quantity > 0 {
			short = append(short, Short{w.VariantID, w.Quantity})
		}
	}

	return short, nil
}

func add(ctx context.Context, lot models.Lot, c models.LotCard, m inventory.Movement) error {
	_, err := db.Exec(ctx, `
		insert into lot_cards (lot_id, variant_id, location_id, quantity, bought, created_at, updated_at)
		values (?, ?, ?, ?, ?, now(), now())
		on conflict (lot_id, variant_id, location_id) do update
		set quantity = lot_cards.quantity + excluded.quantity, bought = lot_cards.bought + excluded.bought, updated_at = now()`,
		lot.ID, c.VariantID, c.LocationID, c.Quantity, c.Bought)
	if err != nil {
		return err
	}

	return inventory.Apply(ctx, m)
}

// Receive puts cards in a lot that just came in with it. Repeating it with the
// same key does nothing.
func Receive(ctx context.Context, lotID, locationID int64, key string, cards []Wanted, userID *int64) error {
	return change(ctx, lotID, func(ctx context.Context, lot models.Lot) error {
		for i, w := range cards {
			if w.Quantity <= 0 {
				continue
			}

			c := models.LotCard{VariantID: w.VariantID, LocationID: locationID, Quantity: w.Quantity, Bought: w.Quantity}
			m := movement(c, lot, models.MovementReserved, 0, c.Quantity, userID)
			m.Key = fmt.Sprintf("lot:%d:%s:%d", lotID, key, i)

			done, err := model.Query[models.InventoryMovement]().WhereEq("key", m.Key).Exists(ctx)
			if err != nil {
				return err
			}
			if done {
				continue
			}

			if err := add(ctx, lot, c, m); err != nil {
				return err
			}
		}

		return nil
	})
}

// Rule picks cards from the store's stock.
type Rule struct {
	singles.Filter
	// Keep is how many copies stay in the store, and Most how many go in the lot.
	Keep int64 `json:"keep"`
	Most int64 `json:"most"`
	// MaximumPrice leaves out cards that the store asks more for.
	MaximumPrice *int64 `json:"maximum_price"`
}

// PutMatching puts all cards in a lot that a rule picks, and returns how many.
func PutMatching(ctx context.Context, lotID int64, rule Rule, userID *int64) (int64, error) {
	if rule.Keep < 0 || rule.Most < 0 {
		return 0, &Problem{"keep", "Enter numbers that aren't negative."}
	}

	total := int64(0)

	err := change(ctx, lotID, func(ctx context.Context, lot models.Lot) error {
		rule.Show = ""

		query := rule.Query()
		if rule.MaximumPrice != nil {
			query = query.WhereRaw("variant_id in (select id from variants where price <= ?)", *rule.MaximumPrice)
		}

		ids, err := query.OrderBy("id").Pluck[int64](ctx, "variant_id")
		if err != nil {
			return err
		}

		type stock struct {
			VariantID int64
			Available int64
			InLot     int64
		}

		stocks, err := db.Select[stock](ctx, `
			select l.variant_id, sum(greatest(l.on_hand - l.committed, 0))::bigint as available,
				coalesce((select sum(c.quantity) from lot_cards c where c.lot_id = ? and c.variant_id = l.variant_id), 0)::bigint as in_lot
			from inventory_levels l join locations o on o.id = l.location_id
			where l.variant_id = any(?) and o.deleted_at is null
			group by l.variant_id order by l.variant_id`, lot.ID, ids)
		if err != nil {
			return err
		}

		wanted := []Wanted{}
		for _, s := range stocks {
			quantity := s.Available - rule.Keep
			if rule.Most > 0 {
				quantity = min(quantity, rule.Most-s.InLot)
			}
			if quantity > 0 {
				wanted = append(wanted, Wanted{s.VariantID, quantity})
				total += quantity
			}
		}

		short, err := put(ctx, lot, wanted, userID)
		// Someone may have bought a few just now...
		for _, s := range short {
			total -= s.Missing
		}

		return err
	})

	return total, err
}

// SetQuantity changes how many copies of a card are in a lot. The others go
// back on sale.
func SetQuantity(ctx context.Context, lotID, cardID, quantity int64, userID *int64) error {
	if quantity < 0 {
		return &Problem{"quantity", "A quantity can't be negative."}
	}

	return change(ctx, lotID, func(ctx context.Context, lot models.Lot) error {
		c, err := model.Query[models.LotCard]().WhereEq("lot_id", lotID).WhereEq("id", cardID).First(ctx)
		if err != nil {
			return err
		}

		more := quantity - c.Quantity
		if more > 0 {
			level, err := model.Query[models.InventoryLevel]().
				WhereEq("variant_id", c.VariantID).WhereEq("location_id", c.LocationID).LockForUpdate().First(ctx)
			if err != nil {
				return err
			}
			if level.Available() < more {
				return &Problem{"quantity", fmt.Sprintf("The store has only %d more.", max(level.Available(), 0))}
			}
		}

		kind := models.MovementReserved
		if more < 0 {
			kind = models.MovementReleased
		}
		if err := inventory.Apply(ctx, movement(c, lot, kind, 0, more, userID)); err != nil {
			return err
		}

		if quantity == 0 && c.Bought == 0 {
			return model.Delete(ctx, &c)
		}

		return model.Update(ctx, &c, db.Values{"quantity": quantity})
	})
}

// Sale is what a lot is sold for.
type Sale struct {
	Buyer string `json:"buyer"`
	Price int64  `json:"price"`
}

// Sell takes the cards of a lot off the shelf.
func Sell(ctx context.Context, lotID int64, sale Sale, userID *int64) error {
	if sale.Price < 0 {
		return &Problem{"price", "A price can't be negative."}
	}

	return change(ctx, lotID, func(ctx context.Context, lot models.Lot) error {
		cards, err := cardsOf(ctx, lotID)
		if err != nil {
			return err
		}

		movements := moves(cards, lot, models.MovementSold, -1, -1, userID)
		if len(movements) == 0 {
			return &Problem{"lot", "Put cards in the lot before you sell it."}
		}

		if err := inventory.Apply(ctx, movements...); err != nil {
			return err
		}

		if err := keepWorth(ctx, lotID); err != nil {
			return err
		}

		return model.Update(ctx, &lot, db.Values{
			"status": models.LotSold, "sold_at": date.Now(ctx), "price": sale.Price, "buyer": strings.TrimSpace(sale.Buyer),
		})
	})
}

// keepWorth remembers what the cards are worth. That changes every day, but not
// for a lot that was sold.
func keepWorth(ctx context.Context, lotID int64) error {
	_, err := db.Exec(ctx, `
		update lot_cards c set value = `+worth+`, updated_at = now()
		from variants v left join card_variants cv on cv.variant_id = v.id
		where v.id = c.variant_id and c.lot_id = ?`, lotID)

	return err
}

// Unsell undoes a sale: the cards are on the shelf and in the lot again. It
// returns how many of a canceled order were sold since.
func Unsell(ctx context.Context, lotID int64, userID *int64) (int64, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		lot, err := model.Query[models.Lot]().WhereEq("id", lotID).LockForUpdate().First(ctx)
		if err != nil {
			return 0, err
		}
		if lot.Status != models.LotSold {
			return 0, &Problem{"lot", "This lot isn't sold."}
		}

		missing := int64(0)
		if lot.OrderID != nil {
			missing, err = undoOrder(ctx, lot, userID)
		} else {
			err = putBack(ctx, lot, userID)
		}
		if err != nil {
			return 0, err
		}

		if _, err := model.Query[models.LotCard]().WhereEq("lot_id", lotID).Update(ctx, db.Values{"value": nil}); err != nil {
			return 0, err
		}

		return missing, model.Update(ctx, &lot, db.Values{"status": models.LotOpen, "sold_at": nil, "order_id": nil})
	})
}

func putBack(ctx context.Context, lot models.Lot, userID *int64) error {
	cards, err := cardsOf(ctx, lot.ID)
	if err != nil {
		return err
	}

	return inventory.Apply(ctx, moves(cards, lot, models.MovementReturned, 1, 1, userID)...)
}

// Copy starts a lot with the same cards, from what the store has now, and
// returns what is missing.
func Copy(ctx context.Context, lotID int64, name string, userID *int64) (models.Lot, []Short, error) {
	var made models.Lot
	var short []Short

	err := db.Transaction(ctx, func(ctx context.Context) error {
		from, err := model.Query[models.Lot]().WhereEq("id", lotID).First(ctx)
		if err != nil {
			return err
		}

		made = models.Lot{StoreID: from.StoreID, Name: cmp.Or(strings.TrimSpace(name), from.Name), Buyer: from.Buyer, Note: from.Note, Percent: from.Percent}
		if err := Save(ctx, &made); err != nil {
			return err
		}

		cards, err := cardsOf(ctx, lotID)
		if err != nil {
			return err
		}

		short, err = Put(ctx, made.ID, wantedOf(cards), userID)

		return err
	})

	return made, short, err
}

// wantedOf adds up the cards of a lot from all locations.
func wantedOf(cards []models.LotCard) []Wanted {
	wanted := []Wanted{}
	for _, c := range cards {
		at := slices.IndexFunc(wanted, func(w Wanted) bool { return w.VariantID == c.VariantID })
		switch {
		case c.Quantity == 0:
		case at >= 0:
			wanted[at].Quantity += c.Quantity
		default:
			wanted = append(wanted, Wanted{c.VariantID, c.Quantity})
		}
	}

	return wanted
}
