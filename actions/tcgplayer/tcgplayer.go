// Package tcgplayer sells singles on TCGplayer with the files of its seller
// portal. Staff export what is on sale there, Slate finds out what sold, and
// makes a file with what has to change.
package tcgplayer

import (
	"context"
	"crypto/rand"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Source is where stock changes say they came from.
const Source = "tcgplayer"

// Problem is something that staff have to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

func LoadSettings(ctx context.Context) (models.TCGplayerSettings, error) {
	settings, err := model.Query[models.TCGplayerSettings]().WhereEq("store_id", store.From(ctx).ID).First(ctx)
	if db.IsNotFound(err) {
		return models.TCGplayerSettings{StoreID: store.From(ctx).ID, Keep: 1, Percent: 100}, nil
	}

	return settings, err
}

// SaveSettings also works out the file that is ready again, unless somebody
// downloaded it already.
func SaveSettings(ctx context.Context, s models.TCGplayerSettings) error {
	switch {
	case s.Keep < 0:
		return &Problem{"keep", "Enter how many copies stay in your shop, or 0."}
	case s.Most < 0:
		return &Problem{"most", "Enter how many copies to list at most, or 0 for no limit."}
	case s.Percent < 1 || s.Percent > 1000:
		return &Problem{"percent", "Enter a percentage between 1 and 1,000."}
	case s.MinimumPrice < 0:
		return &Problem{"minimum_price", "A price can't be negative."}
	}

	return locked(ctx, func(ctx context.Context) error {
		_, _, err := model.UpdateOrCreate[models.TCGplayerSettings](ctx, db.Values{"store_id": store.From(ctx).ID}, db.Values{
			"keep": s.Keep, "most": s.Most, "percent": s.Percent, "minimum_price": s.MinimumPrice,
		})
		if err != nil {
			return err
		}

		file, err := Open(ctx)
		if err != nil || file == nil || file.Status != models.TCGplayerReady || file.DownloadedAt != nil {
			return err
		}

		return plan(ctx)
	})
}

// locked keeps two people from working on the files of a store at once.
func locked(ctx context.Context, do func(ctx context.Context) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtext('slate-tcgplayer'), ?::int)", store.From(ctx).ID); err != nil {
			return err
		}

		return do(ctx)
	})
}

// Open returns the file that staff are working on, or nil.
func Open(ctx context.Context) (*models.TCGplayerFile, error) {
	file, err := model.Query[models.TCGplayerFile]().WhereEq("store_id", store.From(ctx).ID).
		WhereIn("status", []string{models.TCGplayerReview, models.TCGplayerReady}).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &file, err
}

// working finds a file in a certain status, for whoever holds the lock.
func working(ctx context.Context, id int64, status string) (models.TCGplayerFile, error) {
	file, err := model.Query[models.TCGplayerFile]().WhereEq("store_id", store.From(ctx).ID).WhereEq("id", id).WhereEq("status", status).First(ctx)
	if db.IsNotFound(err) {
		return file, &Problem{"file", "Somebody already did this step. Reload the page to see where things are."}
	}

	return file, err
}

// Listings starts a query of the store's listings.
func Listings(ctx context.Context) *model.Builder[models.TCGplayerListing] {
	return model.Query[models.TCGplayerListing]().WhereEq("store_id", store.From(ctx).ID)
}

// Settle takes what sold on TCGplayer off the stock. Sold has how many copies of
// a listing sold, where that isn't all that are missing.
func Settle(ctx context.Context, fileID int64, sold map[int64]int64, userID *int64) error {
	return locked(ctx, func(ctx context.Context) error {
		file, err := working(ctx, fileID, models.TCGplayerReview)
		if err != nil {
			return err
		}

		return settle(ctx, &file, sold, userID)
	})
}

func settle(ctx context.Context, file *models.TCGplayerFile, sold map[int64]int64, userID *int64) error {
	missing, err := Listings(ctx).WhereGt("missing", 0).With("variant.product").OrderBy("variant_id").Get(ctx)
	if err != nil {
		return err
	}

	oversold := file.Oversold.V

	for _, l := range missing {
		quantity := l.Missing
		if n, ok := sold[l.ID]; ok {
			quantity = n
		}
		if quantity < 0 || quantity > l.Missing {
			return &Problem{fmt.Sprintf("sold.%d", l.ID), fmt.Sprintf("Enter a number between 0 and %d.", l.Missing)}
		}

		short, err := take(ctx, l.VariantID, quantity, userID)
		if err != nil {
			return err
		}
		if short > 0 {
			oversold = append(oversold, models.TCGplayerOversold{Title: l.Variant.Product.Title + ", " + l.Variant.Title, Quantity: short})
		}
	}

	_, err = db.Exec(ctx, `
		update tcgplayer_listings set quantity = seen, seen = null, missing = 0, updated_at = now()
		where store_id = ? and seen is not null`, file.StoreID)
	if err != nil {
		return err
	}

	if err := model.Update(ctx, file, db.Values{"status": models.TCGplayerReady, "oversold": db.NewJSON(oversold)}); err != nil {
		return err
	}

	return plan(ctx)
}

// take removes copies from the shelf, and returns how many weren't there or were
// promised to someone else.
func take(ctx context.Context, variantID, quantity int64, userID *int64) (int64, error) {
	if quantity == 0 {
		return 0, nil
	}

	levels, err := db.Select[models.InventoryLevel](ctx, `
		select l.* from inventory_levels l join locations o on o.id = l.location_id
		where l.variant_id = ? and o.deleted_at is null
		order by o.sells_online desc, o.position, l.location_id
		for update of l`, variantID)
	if err != nil {
		return 0, err
	}

	movements := []inventory.Movement{}
	for _, l := range levels {
		if n := min(quantity, l.Available()); n > 0 {
			movements = append(movements, inventory.Movement{
				VariantID: variantID, LocationID: l.LocationID, OnHand: -n, Kind: models.MovementSold,
				Reason: "Sold on TCGplayer", Source: Source, Key: "tcgplayer:" + rand.Text(), Cause: inventory.Cause{UserID: userID},
			})
			quantity -= n
		}
	}

	return quantity, inventory.Apply(ctx, movements...)
}

// Finish ends a round. Live says that the file is on TCGplayer now, and
// otherwise nothing changed there.
func Finish(ctx context.Context, fileID int64, live bool) error {
	return locked(ctx, func(ctx context.Context) error {
		file, err := working(ctx, fileID, models.TCGplayerReady)
		if !live && err != nil {
			file, err = working(ctx, fileID, models.TCGplayerReview)
		}
		if err != nil {
			return err
		}
		if live && file.DownloadedAt == nil {
			return &Problem{"file", "Download the file first."}
		}

		status := models.TCGplayerDropped
		if live {
			status = models.TCGplayerLive

			_, err := db.Exec(ctx, `
				update tcgplayer_listings set quantity = quantity + change, price = new_price, updated_at = now()
				where store_id = ? and new_price is not null`, file.StoreID)
			if err != nil {
				return err
			}
		}

		_, err = db.Exec(ctx, `
			update tcgplayer_listings set seen = null, missing = 0, change = 0, new_price = null, updated_at = now()
			where store_id = ? and (seen is not null or new_price is not null)`, file.StoreID)
		if err != nil {
			return err
		}

		return model.Update(ctx, &file, db.Values{"status": status})
	})
}

const (
	columnID       = "TCGplayer Id"
	columnChange   = "Add to Quantity"
	columnPrice    = "TCG Marketplace Price"
	columnQuantity = "Total Quantity"
)

// Write makes the file for TCGplayer. Its other columns go back as TCGplayer
// wrote them, even a name such as +2 Mace, because TCGplayer compares them.
func Write(ctx context.Context, fileID int64, out io.Writer) error {
	return locked(ctx, func(ctx context.Context) error {
		file, err := working(ctx, fileID, models.TCGplayerReady)
		if err != nil {
			return err
		}

		listings, err := Changes(ctx).OrderBy("id").Get(ctx)
		if err != nil {
			return err
		}

		w := csv.NewWriter(out)
		if err := w.Write(file.Header.V); err != nil {
			return err
		}

		for _, l := range listings {
			record := make([]string, len(file.Header.V))
			for i, name := range file.Header.V {
				switch column(name) {
				case column(columnID):
					record[i] = l.SKU
				case column(columnChange):
					record[i] = strconv.FormatInt(l.Change, 10)
				case column(columnPrice):
					record[i] = money.Decimal(*l.NewPrice, store.From(ctx).Currency)
				default:
					record[i] = l.Row.V[column(name)]
				}
			}

			if err := w.Write(record); err != nil {
				return err
			}
		}

		if w.Flush(); w.Error() != nil {
			return w.Error()
		}

		return model.Update(ctx, &file, db.Values{"downloaded_at": date.Now(ctx)})
	})
}

// Changes finds the listings that are in the file for TCGplayer.
func Changes(ctx context.Context) *model.Builder[models.TCGplayerListing] {
	return Listings(ctx).WhereNotNull("new_price")
}

// single is a card variant with what the store has of it.
type single struct {
	VariantID int64
	Price     int64
	Available int64
	Game      string
	SetName   string
}

// wanted is how many copies should be on TCGplayer, and for how much each.
func (s single) wanted(rules models.TCGplayerSettings) (quantity, price int64) {
	price = max(money.MulDiv(s.Price, rules.Percent, 100), 1)
	quantity = max(s.Available-rules.Keep, 0)

	if rules.Most > 0 {
		quantity = min(quantity, rules.Most)
	}
	if s.Price == 0 || price < rules.MinimumPrice {
		quantity = 0
	}

	return quantity, price
}

// singles are the ungraded cards that the store sells and has in stock.
func singles(ctx context.Context) ([]single, error) {
	id := store.From(ctx).ID

	return db.Select[single](ctx, `
		select v.id as variant_id, v.price, sum(l.on_hand - l.committed)::bigint as available, c.game_name as game, c.set_name
		from card_variants cv
		join cards c on c.id = cv.card_id
		join variants v on v.id = cv.variant_id
		join products p on p.id = v.product_id
		join inventory_levels l on l.variant_id = v.id
		join locations o on o.id = l.location_id
		where cv.grader = '' and v.deleted_at is null and p.deleted_at is null and p.status = 'active' and `+models.SoldInSQL("p.id")+`
			and o.sells_online and o.deleted_at is null and l.on_hand > l.committed
		group by v.id, c.id`, id, id)
}

// plan works out what has to change on TCGplayer.
func plan(ctx context.Context) error {
	rules, err := LoadSettings(ctx)
	if err != nil {
		return err
	}

	stock, err := singles(ctx)
	if err != nil {
		return err
	}

	have := make(map[int64]single, len(stock))
	for _, s := range stock {
		have[s.VariantID] = s
	}

	listings, err := Listings(ctx).Get(ctx)
	if err != nil {
		return err
	}

	ids, changes, prices := []int64{}, []int64{}, []int64{}

	for _, l := range listings {
		quantity, price := have[l.VariantID].wanted(rules)
		if quantity == 0 && l.Price != nil {
			price = *l.Price
		}

		if quantity != l.Quantity || quantity > 0 && (l.Price == nil || price != *l.Price) {
			ids, changes, prices = append(ids, l.ID), append(changes, quantity-l.Quantity), append(prices, price)
		}
	}

	_, err = db.Exec(ctx, `
		update tcgplayer_listings set change = 0, new_price = null, updated_at = now()
		where store_id = ? and new_price is not null`, store.From(ctx).ID)
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, `
		update tcgplayer_listings l set change = x.change, new_price = x.price, updated_at = now()
		from unnest(?::bigint[], ?::bigint[], ?::bigint[]) x(id, change, price) where l.id = x.id`, ids, changes, prices)

	return err
}

// Unlisted are cards of one set that could be on TCGplayer, but that no file had
// a row for.
type Unlisted struct {
	Game  string `json:"game"`
	Set   string `json:"set"`
	Cards int64  `json:"cards"`
}

// UnlistedOf puts the sets with the most cards first.
func UnlistedOf(ctx context.Context) ([]Unlisted, error) {
	rules, err := LoadSettings(ctx)
	if err != nil {
		return nil, err
	}

	stock, err := singles(ctx)
	if err != nil {
		return nil, err
	}

	listed, err := Listings(ctx).Pluck[int64](ctx, "variant_id")
	if err != nil {
		return nil, err
	}

	known := make(map[int64]bool, len(listed))
	for _, id := range listed {
		known[id] = true
	}

	counts := map[Unlisted]int64{}
	for _, s := range stock {
		if quantity, _ := s.wanted(rules); quantity > 0 && !known[s.VariantID] {
			counts[Unlisted{Game: s.Game, Set: s.SetName}]++
		}
	}

	sets := make([]Unlisted, 0, len(counts))
	for set, cards := range counts {
		set.Cards = cards
		sets = append(sets, set)
	}
	slices.SortFunc(sets, compareSets)

	return sets, nil
}
