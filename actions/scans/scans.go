// Package scans keeps the cards that staff scan until they have checked them.
package scans

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/tradeins"
	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	// Most is how many scans may wait in a pile.
	Most = 1000
	// mostAtOnce keeps a request short. Whoever adds a big pile asks again.
	mostAtOnce = 25
	thumbnail  = "data:image/jpeg;base64,"
	// The largest small photo that is kept, as text.
	mostThumbnail = 40_000
)

// Pile is what one person scans for a store, or for a lot of that store.
type Pile struct {
	UserID int64
	LotID  *int64
}

// Query finds the scans of a pile in the store that ctx is about.
func (p Pile) Query(ctx context.Context) *model.Builder[models.CardScan] {
	query := p.Own().WhereEq("store_id", store.From(ctx).ID)
	if p.LotID == nil {
		return query.WhereNull("lot_id")
	}

	return query.WhereEq("lot_id", *p.LotID)
}

// Own finds everything that the person scanned, in any store or lot.
func (p Pile) Own() *model.Builder[models.CardScan] {
	return model.Query[models.CardScan]().WhereEq("user_id", p.UserID)
}

// Photo is a card in front of a camera.
type Photo struct {
	// Key makes sending it again harmless.
	Key  string
	Data []byte
	// Small is a copy to show, as a data URL.
	Small string
	// Game is empty when it could be any.
	Game string
	// Condition, Foil and Language are what staff said about the whole pile.
	Condition string
	Foil      bool
	Language  string
}

// Read recognizes a card and puts it on the pile.
func Read(ctx context.Context, pile Pile, photo Photo) (models.CardScan, error) {
	if again, err := pile.Query(ctx).WhereEq("key", photo.Key).First(ctx); !db.IsNotFound(err) {
		return again, err
	}

	if waiting, err := pile.Query(ctx).Count(ctx); err != nil {
		return models.CardScan{}, err
	} else if waiting >= Most {
		return models.CardScan{}, &singles.Problem{Field: "photo", Message: "This pile has 1,000 scans. Add them first, then go on."}
	}

	recognizer, err := module.From(ctx).CardRecognizer(ctx)
	if err != nil {
		return models.CardScan{}, err
	}
	if recognizer == nil {
		return models.CardScan{}, &card.Refused{Message: "The card scanner is switched off. Switch it on under Modules."}
	}

	seen, err := recognizer.Recognize(ctx, photo.Data, photo.Game)
	if err != nil {
		return models.CardScan{}, err
	}

	scan := models.CardScan{
		StoreID: store.From(ctx).ID, UserID: pile.UserID, LotID: pile.LotID, Key: photo.Key, Photo: small(photo.Small),
		Condition: cmp.Or(card.ConditionCode(photo.Condition), card.NearMint), Quantity: 1, Note: seen.Problem,
		Others: db.NewJSON(append([]card.Card{}, seen.Others...)),
	}
	if seen.Slab != nil {
		scan.Condition, scan.Grade, scan.CertNumber = "", seen.Slab.Grade, seen.Slab.CertNumber
		// A slab counts as graded, also when its label couldn't be read...
		scan.Grader = cmp.Or(seen.Slab.Grader, singles.Graders[0])
	}

	if seen.Card != nil {
		seen.Card.Language = cmp.Or(seen.Card.Language, card.LanguageCode(photo.Language))

		known, err := singles.Settle(ctx, *seen.Card)
		if err != nil {
			return scan, err
		}

		sure := setCard(ctx, &scan, known, photo.Foil)
		switch {
		case !seen.Sure:
			scan.Note = "Other printings look like this one. Check the set and the number."
		case seen.Slab != nil && (seen.Slab.Grade == "" || seen.Slab.CertNumber == ""):
			scan.Note = "Enter what the label says."
		case !sure:
			scan.Note = "This one comes as " + strings.Join(known.Finishes, " or ") + ". Check which you have."
		}
	}

	err = model.Create(ctx, &scan)
	if db.IsUniqueViolation(err) {
		return pile.Query(ctx).WhereEq("key", photo.Key).First(ctx)
	}

	return scan, err
}

func small(photo string) string {
	encoded, ok := strings.CutPrefix(photo, thumbnail)
	if _, err := base64.StdEncoding.DecodeString(encoded); !ok || err != nil || len(photo) > mostThumbnail {
		return ""
	}

	return photo
}

// setCard says which card a scan is of, and reports whether its finish is
// certain. Without the market price, staff enter their own.
func setCard(ctx context.Context, scan *models.CardScan, c card.Card, foil bool) bool {
	quote, err := singles.QuoteFor(ctx, c)
	if err != nil {
		slog.WarnContext(ctx, "the price of a scanned card could not be read", "error", err)
	}

	scan.Quote = nil
	if quote != nil {
		scan.Quote = new(db.NewJSON(*quote))
	}

	if len(c.Finishes) == 0 {
		c.Finishes = []string{card.Normal}
	}
	scan.Card = new(db.NewJSON(c))

	var sure bool
	scan.Finish, sure = finishOf(c.Finishes, foil)

	return sure
}

// finishOf picks a finish by whether the card is a foil, which no photo shows
// well enough. It is a guess when several could be meant.
func finishOf(finishes []string, foil bool) (finish string, sure bool) {
	shiny := slices.DeleteFunc(slices.Clone(finishes), func(f string) bool { return f == card.Normal })

	switch {
	case !foil && len(shiny) < len(finishes):
		return card.Normal, true
	case len(shiny) == 0:
		return finishes[0], false
	}

	return shiny[0], len(shiny) == 1
}

// Choose corrects which card a scan is of.
func Choose(ctx context.Context, scan *models.CardScan, source, sourceID, language string) error {
	var chosen card.Card

	at := slices.IndexFunc(scan.Others.V, func(c card.Card) bool { return c.Source == source && c.SourceID == sourceID })
	if at >= 0 {
		chosen = scan.Others.V[at]
		chosen.Language = cmp.Or(chosen.Language, card.LanguageCode(language))
		// The one that it replaces may turn out to be right after all...
		if scan.Card != nil {
			scan.Others.V[at] = scan.Card.V
		}

		var err error
		if chosen, err = singles.Settle(ctx, chosen); err != nil {
			return err
		}
	} else {
		var err error
		if chosen, err = singles.Find(ctx, source, sourceID, language); err != nil {
			return err
		}
	}

	was := scan.Finish
	setCard(ctx, scan, chosen, was != "" && was != card.Normal)
	if slices.Contains(chosen.Finishes, was) {
		scan.Finish = was
	}
	scan.Note, scan.Problem = "", ""

	return model.Save(ctx, scan)
}

// Change is what staff say about a card on the pile.
type Change struct {
	Condition  string `json:"condition"`
	Finish     string `json:"finish"`
	Grader     string `json:"grader"`
	Grade      string `json:"grade"`
	CertNumber string `json:"cert_number"`
	Quantity   int64  `json:"quantity"`
	Price      *int64 `json:"price"`
}

func Update(ctx context.Context, scan *models.CardScan, change Change) error {
	graded := change.Grader != ""

	switch {
	case graded == (change.Condition != ""), !graded && card.ConditionName(change.Condition) == "":
		return &singles.Problem{Field: "condition", Message: "Choose a condition."}
	case change.Quantity < 1 || change.Quantity > 10_000:
		return &singles.Problem{Field: "quantity", Message: "Enter a quantity of at least 1."}
	case change.Price != nil && *change.Price < 0:
		return &singles.Problem{Field: "price", Message: "A price can't be negative."}
	case max(len(change.Finish), len(change.Grader), len(change.Grade), len(change.CertNumber)) > 100:
		return &singles.Problem{Field: "finish", Message: "Use a shorter text."}
	}

	scan.Condition, scan.Finish, scan.Quantity, scan.Price = change.Condition, change.Finish, change.Quantity, change.Price
	scan.Grader, scan.Grade, scan.CertNumber = change.Grader, change.Grade, change.CertNumber
	if graded {
		scan.Quantity = 1
	}
	scan.Problem = ""
	if scan.Card != nil {
		scan.Note = ""
	}

	return model.Save(ctx, scan)
}

func Remove(ctx context.Context, scan models.CardScan) error { return model.Delete(ctx, &scan) }

// Row is a scan with what the store knows about its card.
type Row struct {
	models.CardScan
	// Suggestions are for every condition and finish, so that staff see the
	// price change along with them.
	Suggestions []singles.Suggestion `json:"suggestions"`
	Have        []singles.Have       `json:"have"`
}

// Describe adds what the store knows about the cards.
func Describe(ctx context.Context, scans []models.CardScan) ([]Row, error) {
	rows := make([]Row, len(scans))
	known := map[string]Row{}

	for i, scan := range scans {
		row := Row{CardScan: scan, Suggestions: []singles.Suggestion{}, Have: []singles.Have{}}

		if scan.Card != nil {
			facts, ok := known[identity(scan)]
			if !ok {
				var err error
				if facts.Have, err = singles.HaveOf(ctx, scan.Card.V); err != nil {
					return nil, err
				}
				if facts.Suggestions, err = suggest(ctx, scan); err != nil {
					return nil, err
				}
				known[identity(scan)] = facts
			}
			row.Have, row.Suggestions = facts.Have, facts.Suggestions
		}

		rows[i] = row
	}

	return rows, nil
}

func identity(scan models.CardScan) string {
	c := scan.Card.V

	return strings.Join([]string{c.Source, c.SourceID, c.Language}, "|")
}

func suggest(ctx context.Context, scan models.CardScan) ([]singles.Suggestion, error) {
	if scan.Quote == nil {
		return []singles.Suggestion{}, nil
	}

	return singles.SuggestFrom(ctx, scan.Card.V, scan.Quote.V)
}

// Added says how far Intake came.
type Added struct {
	Cards int64 `json:"cards"`
	// Left is how many scans are ready to be added by the next call.
	Left int `json:"left"`
}

// Intake puts cards of a pile in stock, and in the pile's lot. It leaves cards
// that aren't recognized or have a problem on the pile. With again, it tries
// those that had a problem before too.
func Intake(ctx context.Context, pile Pile, locationID int64, again bool) (Added, error) {
	added := Added{}

	if again {
		if _, err := pile.Query(ctx).WhereNe("problem", "").Update(ctx, db.Values{"problem": ""}); err != nil {
			return added, err
		}
	}

	ready := func() *model.Builder[models.CardScan] {
		return pile.Query(ctx).WhereNotNull("card").WhereEq("problem", "")
	}

	scans, err := ready().OrderBy("id").Get(ctx)
	if err != nil {
		return added, err
	}

	groups := groupsOf(scans)
	for _, ids := range groups[:min(len(groups), mostAtOnce)] {
		cards, err := intake(ctx, pile, ids, locationID)
		if err != nil {
			return added, err
		}
		added.Cards += cards
	}

	added.Left, err = ready().Count(ctx)

	return added, err
}

// groupsOf puts scans of the same card together, in the order that they came.
func groupsOf(scans []models.CardScan) [][]int64 {
	groups, places := [][]int64{}, map[string]int{}

	for _, scan := range scans {
		at, ok := places[identity(scan)]
		if !ok {
			at = len(groups)
			places[identity(scan)] = at
			groups = append(groups, nil)
		}
		groups[at] = append(groups[at], scan.ID)
	}

	return groups
}

// intake adds the scans of one card, and returns how many cards that were. When
// something is wrong with one of them, it notes that and adds none.
func intake(ctx context.Context, pile Pile, ids []int64, locationID int64) (int64, error) {
	cards := int64(0)
	var b batch

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		if b, err = lock(ctx, pile, ids); err != nil || len(b.scans) != len(ids) {
			// Someone else added or removed them meanwhile...
			return err
		}

		added, err := b.add(ctx, pile, locationID, true)
		if err != nil {
			return err
		}

		if pile.LotID != nil {
			wanted := make([]lots.Wanted, len(b.copies))
			for i, id := range added.VariantIDs {
				wanted[i] = lots.Wanted{VariantID: id, Quantity: b.copies[i].Quantity}
			}
			if err := lots.Receive(ctx, *pile.LotID, locationID, b.key(), wanted, &pile.UserID); err != nil {
				return err
			}
		}

		for _, copies := range b.copies {
			cards += copies.Quantity
		}

		return b.remove(ctx)
	})
	if err != nil {
		return 0, b.note(ctx, err)
	}

	return cards, nil
}

// batch is the scans of one card, with their copies counted together.
type batch struct {
	scans  []models.CardScan
	copies []singles.Copies
	// places say which copies each scan is part of.
	places      []int
	suggestions []singles.Suggestion
}

func lock(ctx context.Context, pile Pile, ids []int64) (batch, error) {
	scans, err := pile.Query(ctx).WhereIn("id", ids).WhereNotNull("card").LockForUpdate().OrderBy("id").Get(ctx)
	if err != nil || len(scans) == 0 {
		return batch{}, err
	}

	b := batch{scans: scans, places: make([]int, len(scans))}
	if b.suggestions, err = suggest(ctx, scans[0]); err != nil {
		return b, err
	}

	for i, scan := range scans {
		at := slices.IndexFunc(b.copies, func(c singles.Copies) bool {
			return c.Condition == scan.Condition && c.Finish == scan.Finish && c.Grader == scan.Grader && c.CertNumber == scan.CertNumber
		})
		if at < 0 {
			at = len(b.copies)
			b.copies = append(b.copies, singles.Copies{
				Condition: scan.Condition, Finish: scan.Finish, Grader: scan.Grader, Grade: scan.Grade, CertNumber: scan.CertNumber,
			})
		}

		b.places[i] = at
		b.copies[at].Quantity += scan.Quantity
		b.copies[at].Price = cmp.Or(scan.Price, b.copies[at].Price)
	}

	for i := range b.copies {
		b.copies[i].FollowsMarket = b.copies[i].Price == nil && b.suggestion(b.copies[i]) != nil
	}

	return b, nil
}

func (b batch) key() string { return "scan:" + strconv.FormatInt(b.scans[0].ID, 10) }

func (b batch) suggestion(c singles.Copies) *singles.Suggestion {
	at := slices.IndexFunc(b.suggestions, func(s singles.Suggestion) bool {
		return c.Grader == "" && s.Condition == c.Condition && s.Finish == c.Finish
	})
	if at < 0 {
		return nil
	}

	return &b.suggestions[at]
}

// add makes the card and its variants, and with stock also counts the copies.
func (b batch) add(ctx context.Context, pile Pile, locationID int64, stock bool) (singles.Added, error) {
	copies := slices.Clone(b.copies)
	if !stock {
		for i := range copies {
			if copies[i].Grader != "" && copies[i].Quantity > 1 {
				return singles.Added{}, &singles.Problem{Field: "copies." + strconv.Itoa(i), Message: "This certification number is on the pile twice."}
			}
			copies[i].Quantity = 0
		}
	}

	var quote *card.Quote
	if b.scans[0].Quote != nil {
		quote = &b.scans[0].Quote.V
	}

	return singles.Add(ctx, singles.Intake{
		Card: b.scans[0].Card.V, Copies: copies, LocationID: locationID, Key: b.key(), UserID: &pile.UserID, Quote: quote,
	})
}

func (b batch) remove(ctx context.Context) error {
	ids := make([]int64, len(b.scans))
	for i, scan := range b.scans {
		ids[i] = scan.ID
	}

	_, err := model.Query[models.CardScan]().WhereIn("id", ids).Delete(ctx)

	return err
}

// note keeps what staff have to correct with the scans that it is about.
func (b batch) note(ctx context.Context, err error) error {
	problem, ok := errors.AsType[*singles.Problem](err)
	if !ok {
		return err
	}

	at := -1
	if place, ok := strings.CutPrefix(problem.Field, "copies."); ok {
		place, _, _ = strings.Cut(place, ".")
		if n, err := strconv.Atoi(place); err == nil {
			at = n
		}
	}

	for i, scan := range b.scans {
		if at < 0 || b.places[i] == at {
			if err := model.Update(ctx, &scan, db.Values{"problem": problem.Message}); err != nil {
				return err
			}
		}
	}

	return nil
}

// Offer makes a trade-in offer for everything on a pile, and returns how many of
// its lines have no market price to work out what to pay from.
func Offer(ctx context.Context, pile Pile, customerID, locationID int64) (tradeIn models.TradeIn, unpriced int, err error) {
	scans, err := pile.Query(ctx).OrderBy("id").Get(ctx)
	if err != nil {
		return tradeIn, 0, err
	}

	switch {
	case len(scans) == 0:
		return tradeIn, 0, &singles.Problem{Field: "customer_id", Message: "There is nothing on the pile."}
	case slices.ContainsFunc(scans, func(s models.CardScan) bool { return s.Card == nil }):
		return tradeIn, 0, &singles.Problem{Field: "customer_id", Message: "Some cards weren't recognized. Find them by name or remove them first."}
	}

	var b batch
	err = db.Transaction(ctx, func(ctx context.Context) error {
		items := []tradeins.Item{}

		for _, ids := range groupsOf(scans) {
			if b, err = lock(ctx, pile, ids); err != nil {
				return err
			}
			if len(b.scans) != len(ids) {
				return &singles.Problem{Field: "customer_id", Message: "The pile changed meanwhile. Look at it again."}
			}

			added, err := b.add(ctx, pile, locationID, false)
			if err != nil {
				return err
			}

			for i, copies := range b.copies {
				item, priced, err := b.item(ctx, copies, added.VariantIDs[i])
				if err != nil {
					return err
				}
				if !priced {
					unpriced++
				}
				items = append(items, item)
			}

			if err := b.remove(ctx); err != nil {
				return err
			}
		}

		b = batch{}
		tradeIn, err = tradeins.Create(ctx, tradeins.Offer{
			Key: "scan:" + strconv.FormatInt(scans[0].ID, 10), CustomerID: customerID, LocationID: locationID, Items: items, UserID: &pile.UserID,
		})

		return err
	})

	if problem, ok := errors.AsType[*singles.Problem](err); ok && strings.HasPrefix(problem.Field, "copies") {
		if err := b.note(ctx, err); err != nil {
			return tradeIn, 0, err
		}

		return tradeIn, 0, &singles.Problem{Field: "customer_id", Message: fmt.Sprintf("Check %s first. %s", b.scans[0].Card.V.Name, problem.Message)}
	}

	return tradeIn, unpriced, err
}

func (b batch) item(ctx context.Context, copies singles.Copies, variantID int64) (item tradeins.Item, priced bool, err error) {
	variant, err := model.Query[models.Variant]().Find(ctx, variantID)

	item = tradeins.Item{
		VariantID: &variantID, Title: singles.Title(b.scans[0].Card.V) + ", " + variant.Title, ProductType: singles.ProductType,
		Condition: card.ConditionName(copies.Condition), Quantity: copies.Quantity, Price: variant.Price,
	}
	if suggestion := b.suggestion(copies); suggestion != nil {
		item.Cash, item.Credit, priced = suggestion.Offer.Cash, suggestion.Offer.Credit, true
	}

	return item, priced, err
}
