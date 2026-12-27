package tcgplayer

import (
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// row is a line of TCGplayer's file that is about a card of the store.
type row struct {
	sku      string
	quantity int64
	price    *int64
	values   map[string]string
}

// Read takes in the file that TCGplayer exports from the Pricing tab. Without
// sales to look at, the file for TCGplayer is ready right away. Reading another
// file before the first was downloaded adds to it.
func Read(ctx context.Context, filename string, in io.Reader, userID *int64) (models.TCGplayerFile, error) {
	var file models.TCGplayerFile

	err := locked(ctx, func(ctx context.Context) error {
		open, err := Open(ctx)
		if err != nil {
			return err
		}
		if open != nil && open.DownloadedAt != nil {
			return &Problem{"file", "First say whether the last file you downloaded is live on TCGplayer."}
		}

		found, err := loadMatcher(ctx)
		if err != nil {
			return err
		}

		header, err := read(in, store.From(ctx).Currency, found)
		if err != nil {
			return err
		}

		if err := saveRows(ctx, found); err != nil {
			return err
		}

		if open != nil {
			file = *open
		} else {
			file = models.TCGplayerFile{StoreID: store.From(ctx).ID, Oversold: db.NewJSON([]models.TCGplayerOversold{})}
		}
		file.Status, file.Filename, file.UserID = models.TCGplayerReview, filename, userID
		file.Header, file.Unknown = db.NewJSON(header), found.unknown()

		if err := models.Save(ctx, file.ID, &file); err != nil {
			return err
		}

		sold, err := Listings(ctx).WhereGt("missing", 0).Exists(ctx)
		if err != nil || sold {
			return err
		}

		return settle(ctx, &file, nil, userID)
	})

	return file, err
}

// column makes the name of a column the same however it is written.
func column(name string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, "\ufeff")))
}

func read(in io.Reader, currency string, found *matcher) ([]string, error) {
	reader := csv.NewReader(in)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	header, err := reader.Read()
	if err != nil {
		return nil, &Problem{"file", "This file is empty, or it isn't a CSV file."}
	}
	header[0] = strings.TrimPrefix(header[0], "\ufeff")

	names := make([]string, len(header))
	for i, name := range header {
		names[i] = column(name)
	}

	for _, name := range []string{columnID, "Product Name", "Condition", columnQuantity, columnChange, columnPrice} {
		if !slices.Contains(names, column(name)) {
			return nil, &Problem{"file", fmt.Sprintf("This file has no %q column. Export it from the Pricing tab of TCGplayer's seller portal, and not from Orders.", name)}
		}
	}

	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return header, nil
		}
		if err != nil {
			return nil, &Problem{"file", "This file can't be read: " + err.Error() + "."}
		}

		values := make(map[string]string, len(names))
		for i, value := range record {
			if i < len(names) {
				values[names[i]] = value
			}
		}

		line, _ := reader.FieldPos(0)

		r := row{sku: strings.TrimSpace(values[column(columnID)]), values: values}
		if r.sku == "" {
			continue
		}

		if text := strings.TrimSpace(values[column(columnQuantity)]); text != "" {
			if r.quantity, err = strconv.ParseInt(strings.ReplaceAll(text, ",", ""), 10, 64); err != nil || r.quantity < 0 {
				return nil, &Problem{"file", fmt.Sprintf("Row %d: the total quantity isn't a whole number.", line)}
			}
		}

		if text := strings.ReplaceAll(strings.TrimPrefix(strings.TrimSpace(values[column(columnPrice)]), "$"), ",", ""); text != "" {
			price, err := money.Parse(text, currency)
			if err != nil {
				return nil, &Problem{"file", fmt.Sprintf("Row %d: the marketplace price isn't an amount.", line)}
			}
			if price > 0 {
				r.price = &price
			}
		}

		found.add(r)
	}
}

// matcher finds the card variant that a row is about: by TCGplayer's number when
// Slate knows it, or else by what the card is.
type matcher struct {
	bySKU map[string]int64
	byKey map[string]int64
	// listings are what the store has already, by variant.
	listings map[int64]models.TCGplayerListing

	// live are the variants that weren't deleted.
	live map[int64]bool

	rows map[int64]row
	// guesses are rows that were matched by what the card is. Two for one variant
	// can't both be right, so neither is used.
	guesses map[int64][]row
	seen    map[string]bool
	onSale  int64
}

func loadMatcher(ctx context.Context) (*matcher, error) {
	m := &matcher{
		bySKU: map[string]int64{}, byKey: map[string]int64{}, listings: map[int64]models.TCGplayerListing{},
		live: map[int64]bool{}, rows: map[int64]row{}, guesses: map[int64][]row{}, seen: map[string]bool{},
	}

	listings, err := Listings(ctx).Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, l := range listings {
		m.listings[l.VariantID], m.bySKU[l.SKU] = l, l.VariantID
	}

	type copies struct {
		VariantID int64
		SKU       string `db:"sku"`
		MatchKey  string
		Condition string
		Finish    string
	}

	known, err := db.Select[copies](ctx, `
		select cv.variant_id, cv.tcgplayer_sku as sku, c.match_key, cv.condition, cv.finish
		from card_variants cv join cards c on c.id = cv.card_id join variants v on v.id = cv.variant_id
		where cv.grader = '' and v.deleted_at is null order by cv.id`)
	if err != nil {
		return nil, err
	}

	for _, c := range known {
		m.live[c.VariantID] = true

		if _, listed := m.listings[c.VariantID]; listed {
			continue
		}

		if c.SKU != "" {
			m.bySKU[c.SKU] = c.VariantID
		} else if c.MatchKey != "" {
			key := copyKey(c.MatchKey, c.Condition, c.Finish)
			if _, twice := m.byKey[key]; twice {
				c.VariantID = 0
			}
			m.byKey[key] = c.VariantID
		}
	}

	return m, nil
}

func copyKey(key, condition, finish string) string {
	return key + "|" + condition + "|" + strings.ToLower(cmp.Or(finish, card.Normal))
}

func (m *matcher) add(r row) {
	if m.seen[r.sku] {
		return
	}
	m.seen[r.sku] = true

	if r.quantity > 0 {
		m.onSale++
	}

	known, ok := m.bySKU[r.sku]
	if ok && m.live[known] {
		m.rows[known] = r

		return
	}

	condition, finish, language := card.SplitCondition(r.values["condition"])
	c := card.Card{
		Game: card.Game{ID: card.GameID(r.values["product line"])}, SetName: r.values["set name"], Name: r.values["product name"],
		Number: strings.TrimPrefix(r.values["number"], "'"), Language: card.LanguageCode(language),
	}

	if key := c.Key(); key != "" && condition != "" {
		if id := m.byKey[copyKey(key, condition, finish)]; id != 0 {
			// A card that was deleted and added again takes over its listing...
			m.guesses[id] = append(m.guesses[id], r)

			return
		}
	}

	if ok {
		m.rows[known] = r
	}
}

// matched settles the guesses.
func (m *matcher) matched() map[int64]row {
	for id, rows := range m.guesses {
		if len(rows) == 1 {
			m.rows[id] = rows[0]
		}
	}

	return m.rows
}

func (m *matcher) unknown() int64 {
	unknown := m.onSale
	for _, r := range m.matched() {
		if r.quantity > 0 {
			unknown--
		}
	}

	return unknown
}

func saveRows(ctx context.Context, found *matcher) error {
	added, storeID := []models.TCGplayerListing{}, store.From(ctx).ID
	bySKU := map[string]models.TCGplayerListing{}
	for _, l := range found.listings {
		bySKU[l.SKU] = l
	}

	var (
		ids, variants, seen []int64
		prices              []*int64
		rows                []string
	)

	for variantID, r := range found.matched() {
		l, known := bySKU[r.sku]
		if !known {
			added = append(added, models.TCGplayerListing{
				StoreID: storeID, VariantID: variantID, SKU: r.sku, Quantity: r.quantity, Price: r.price, Seen: &r.quantity, Row: db.NewJSON(r.values),
			})

			continue
		}

		text, err := json.Marshal(r.values)
		if err != nil {
			return err
		}

		ids, variants, seen = append(ids, l.ID), append(variants, variantID), append(seen, r.quantity)
		prices, rows = append(prices, r.price), append(rows, string(text))
	}

	if len(ids) > 0 {
		_, err := db.Exec(ctx, `
			update tcgplayer_listings l set variant_id = x.variant_id, seen = x.seen, missing = greatest(l.quantity - x.seen, 0),
				price = x.price, row = x.row::jsonb, updated_at = now()
			from unnest(?::bigint[], ?::bigint[], ?::bigint[], ?::bigint[], ?::text[]) x(id, variant_id, seen, price, row)
			where l.id = x.id`, ids, variants, seen, prices, rows)
		if err != nil {
			return err
		}
	}

	if len(added) == 0 {
		return nil
	}

	slices.SortFunc(added, func(a, b models.TCGplayerListing) int { return cmp.Compare(a.VariantID, b.VariantID) })

	return model.InsertMany(ctx, added)
}

func compareSets(a, b Unlisted) int {
	return cmp.Or(cmp.Compare(b.Cards, a.Cards), cmp.Compare(a.Game, b.Game), cmp.Compare(a.Set, b.Set))
}
