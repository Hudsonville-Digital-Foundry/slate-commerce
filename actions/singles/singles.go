// Package singles manages single trading cards. A card is a product, with a
// variant for each condition and finish that the store has had.
package singles

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Problem is something that whoever adds a card has to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Options are the options of every product that is a card, in this order.
var Options = []string{"Condition", "Finish"}

const (
	// ProductType is what the product of every card is.
	ProductType = "Trading card"
	// A card in a sleeve weighs about this much.
	weightGrams = 2
	mostCopies  = 100_000
)

// Graders are the companies that staff can choose. Another name works too.
var Graders = []string{"PSA", "BGS", "CGC", "SGC", "TAG", "ACE"}

// Copies are cards in the same state, to add to the stock.
type Copies struct {
	// Condition is a code from package card. It is empty for a graded card, which
	// has a Grader and a Grade instead.
	Condition  string `json:"condition"`
	Finish     string `json:"finish"`
	Grader     string `json:"grader"`
	Grade      string `json:"grade"`
	CertNumber string `json:"cert_number"`
	Quantity   int64  `json:"quantity"`
	// Price is what each costs. Nil keeps the price it has, or works it out from
	// the market.
	Price         *int64 `json:"price"`
	FollowsMarket bool   `json:"follows_market"`

	// Photos show a graded copy. Nil keeps the ones it has.
	Photos []catalog.Photo `json:"photos"`

	SKU          string `json:"-"`
	TCGplayerSKU string `json:"-"`
}

func (c Copies) graded() bool { return c.Grader != "" }

// Intake is cards that came in.
type Intake struct {
	Card       card.Card
	Copies     []Copies
	LocationID int64
	// Key makes repeating an intake harmless.
	Key    string
	Source string
	UserID *int64
	// Counted says that the quantities are all there is, and not what came in.
	Counted bool
	// Quote has the prices of the card when they were read already.
	Quote *card.Quote
}

// Added is the outcome of an intake. VariantIDs are in the order of the copies.
type Added struct {
	Product    models.Product
	VariantIDs []int64
	Created    bool
}

// Add puts copies of a card in stock, and makes the product and its variants
// when the store never had them.
func Add(ctx context.Context, intake Intake) (Added, error) {
	if err := check(&intake); err != nil {
		return Added{}, err
	}

	// Looking up a price can take a while, so that comes before the transaction...
	quote, err := quoteIfNeeded(ctx, intake)
	if err != nil {
		return Added{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (Added, error) {
		// Two people may add the same new card at once...
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtext('slate-cards'))"); err != nil {
			return Added{}, err
		}

		return add(ctx, intake, quote)
	})
}

func quoteIfNeeded(ctx context.Context, intake Intake) (*card.Quote, error) {
	if intake.Quote != nil || !slices.ContainsFunc(intake.Copies, func(c Copies) bool { return c.FollowsMarket }) {
		return intake.Quote, nil
	}

	quote, err := QuoteFor(ctx, intake.Card)
	// Copies that have a price can go in stock without the market's...
	if err != nil && slices.ContainsFunc(intake.Copies, func(c Copies) bool { return c.Price == nil }) {
		return nil, &Problem{"copies", "The market price couldn't be looked up. Enter a price, or try again."}
	}

	return quote, nil
}

func check(intake *Intake) error {
	c := &intake.Card
	c.Name, c.SetName, c.Number = strings.TrimSpace(c.Name), strings.TrimSpace(c.SetName), strings.TrimSpace(c.Number)
	c.Game.Name = strings.TrimSpace(c.Game.Name)
	c.Game.ID = cmp.Or(c.Game.ID, card.GameID(c.Game.Name))
	c.Language = card.LanguageCode(c.Language)

	switch {
	case c.Name == "":
		return &Problem{"name", "Enter the name of the card."}
	case c.Game.ID == "" || c.Game.Name == "":
		return &Problem{"game", "Choose the game that the card is from."}
	case c.Language == "":
		return &Problem{"language", "Choose a language from the list."}
	case len(intake.Copies) == 0:
		return &Problem{"copies", "Enter how many you have, in at least one condition."}
	}

	intake.Copies = slices.Clone(intake.Copies)
	seen := map[string]bool{}

	for i := range intake.Copies {
		copies, field := &intake.Copies[i], "copies."+strconv.Itoa(i)
		copies.Finish = cmp.Or(strings.TrimSpace(copies.Finish), card.Normal)
		copies.Grader, copies.Grade = strings.TrimSpace(copies.Grader), strings.TrimSpace(copies.Grade)
		copies.CertNumber = strings.TrimSpace(copies.CertNumber)

		switch {
		case copies.graded() && copies.Condition != "":
			return &Problem{field + ".condition", "A graded card has a grade instead of a condition."}
		case copies.graded() && copies.Grade == "":
			return &Problem{field + ".grade", "Enter the grade."}
		case copies.graded() && copies.CertNumber == "":
			return &Problem{field + ".cert_number", "Enter the certification number on the label, which tells graded copies apart."}
		case copies.graded() && copies.Quantity > 1:
			return &Problem{field + ".quantity", "Each graded card has its own certification number, so add them one at a time."}
		case !copies.graded() && len(copies.Photos) > 0:
			return &Problem{field + ".photos", "Only a graded copy has photos of its own."}
		case !copies.graded() && card.ConditionName(copies.Condition) == "":
			return &Problem{field + ".condition", "Choose a condition."}
		case copies.Quantity < 0 || copies.Quantity > mostCopies:
			return &Problem{field + ".quantity", "Enter a quantity between 0 and 100,000."}
		case copies.Price != nil && *copies.Price < 0:
			return &Problem{field + ".price", "A price can't be negative."}
		}

		if copies.graded() {
			copies.FollowsMarket = false
		}

		title := strings.ToLower(catalog.VariantTitle(optionsOf(*copies)))
		if seen[title] {
			return &Problem{field + ".condition", "The same condition and finish is in the list twice."}
		}
		seen[title] = true
	}

	return nil
}

func optionsOf(c Copies) []string {
	condition := card.ConditionName(c.Condition)
	if c.graded() {
		condition = fmt.Sprintf("%s %s (%s)", c.Grader, c.Grade, c.CertNumber)
	}

	return []string{condition, c.Finish}
}

func add(ctx context.Context, intake Intake, quote *card.Quote) (Added, error) {
	rules, err := LoadPricing(ctx)
	if err != nil {
		return Added{}, err
	}

	known, input, err := find(ctx, intake.Card)
	if err != nil {
		return Added{}, err
	}

	existing := []models.CardVariant{}
	if known.ID != 0 && input.ID != 0 {
		if existing, err = Kept().WhereEq("card_id", known.ID).Get(ctx); err != nil {
			return Added{}, err
		}
	}

	rows := make([]models.CardVariant, len(intake.Copies))
	places := make([]int, len(intake.Copies))

	for i, copies := range intake.Copies {
		at := slices.IndexFunc(existing, func(v models.CardVariant) bool { return same(v, copies) })
		if at >= 0 {
			rows[i] = existing[at]
			places[i] = slices.IndexFunc(input.Variants, func(v catalog.Variant) bool { return v.ID == existing[at].VariantID })
		} else {
			// Somebody may have added the variant on the product's page...
			places[i] = slices.IndexFunc(input.Variants, func(v catalog.Variant) bool {
				return slices.EqualFunc(v.OptionValues, optionsOf(copies), strings.EqualFold)
			})
		}

		if places[i] < 0 {
			input.Variants = append(input.Variants, catalog.Variant{
				OptionValues: optionsOf(copies), TrackInventory: true, RequiresShipping: true, Taxable: true, WeightGrams: weightGrams,
				OneOfAKind: new(copies.graded()),
			})
			places[i] = len(input.Variants) - 1
		}

		if copies.Photos != nil {
			input.Variants[places[i]].Photos = copies.Photos
		}

		isNew := input.Variants[places[i]].ID == 0
		if err := price(ctx, &rows[i], &input.Variants[places[i]], copies, rules, quote, intake.Card.Language, isNew); err != nil {
			if problem, ok := errors.AsType[*Problem](err); ok {
				problem.Field = fmt.Sprintf("copies.%d.%s", i, problem.Field)
			}

			return Added{}, err
		}
	}

	added := Added{Created: input.ID == 0, VariantIDs: make([]int64, len(rows))}

	if added.Product, err = catalog.Save(ctx, input); err != nil {
		return added, err
	}

	if err := saveCard(ctx, &known, added.Product.ID, intake.Card, quote); err != nil {
		return added, err
	}

	// Positions tell which variant is which, now that they all have an ID...
	saved, err := models.Kept[models.Variant]().WhereEq("product_id", added.Product.ID).OrderBy("position").Get(ctx)
	if err != nil {
		return added, err
	}

	for i, copies := range intake.Copies {
		variant := saved[places[i]]
		added.VariantIDs[i] = variant.ID

		if err := saveVariant(ctx, rows[i], known.ID, variant, copies); err != nil {
			return added, err
		}
		if err := stock(ctx, intake, copies, variant.ID); err != nil {
			return added, err
		}
	}

	return added, nil
}

// find returns the card and its product, or new ones to save.
func find(ctx context.Context, c card.Card) (models.Card, catalog.Product, error) {
	known, err := findCard(ctx, c)
	if err != nil {
		return known, catalog.Product{}, err
	}

	if known.ID != 0 {
		product, err := models.Kept[models.Product]().LockForUpdate().WhereEq("id", known.ProductID).First(ctx)
		if err == nil {
			found := []models.Product{product}
			if err := catalog.Load(ctx, found, "variants.downloads", "collections"); err != nil {
				return known, catalog.Product{}, err
			}

			input := catalog.Describe(found[0])
			if len(input.Options) != len(Options) {
				return known, input, &Problem{"copies", fmt.Sprintf("The options of %s were changed. Name them Condition and Finish again on the product's page.", product.Title)}
			}
			if len(input.Media) == 0 {
				input.Media = pictures(c)
			}

			return known, input, nil
		}
		if !db.IsNotFound(err) {
			return known, catalog.Product{}, err
		}
	}

	input := catalog.Product{
		Title: Title(c), Status: models.ProductActive, Vendor: c.Game.Name, ProductType: ProductType, Tags: []string{},
		Options: slices.Clone(Options), Metafields: map[string]string{}, Media: pictures(c), CollectionIDs: []int64{},
	}
	input.Handle, err = freeHandle(ctx, catalog.Handle(input.Title))

	return known, input, err
}

func pictures(c card.Card) []catalog.Medium {
	if c.ImageURL == "" {
		return []catalog.Medium{}
	}

	return []catalog.Medium{{URL: c.ImageURL, Alt: Title(c)}}
}

// Title names the product of a card, such as Lightning Bolt (Magic 2010 #146).
func Title(c card.Card) string {
	title, printing := c.Name, strings.TrimSpace(c.SetName)

	if c.Number != "" {
		printing = strings.TrimSpace(printing + " #" + c.Number)
	}
	if printing != "" {
		title += " (" + printing + ")"
	}
	if c.Language != "en" {
		title += " " + card.LanguageName(c.Language)
	}

	return title
}

func freeHandle(ctx context.Context, handle string) (string, error) {
	taken, err := models.Kept[models.Product]().WhereEq("handle", handle).Exists(ctx)
	if err != nil || !taken {
		return handle, err
	}

	return handle + "-" + strings.ToLower(rand.Text()[:6]), nil
}

func findCard(ctx context.Context, c card.Card) (models.Card, error) {
	if c.SourceID != "" {
		known, err := model.Query[models.Card]().WhereEq("source", c.Source).WhereEq("source_id", c.SourceID).WhereEq("language", c.Language).First(ctx)
		if err == nil || !db.IsNotFound(err) {
			return known, err
		}
	}

	if key := c.Key(); key != "" {
		// Two cards of one catalog are never the same, however alike they look...
		known, err := model.Query[models.Card]().WhereEq("match_key", key).
			WhereRaw("source <> ? or ? in (?, ?)", c.Source, c.Source, models.CardByHand, models.CardFromFile).OrderBy("id").First(ctx)
		if err == nil || !db.IsNotFound(err) {
			return known, err
		}
	}

	return models.Card{}, nil
}

func same(v models.CardVariant, c Copies) bool {
	if c.graded() {
		return strings.EqualFold(v.Grader, c.Grader) && v.CertNumber == c.CertNumber
	}

	return v.Grader == "" && v.Condition == c.Condition && sameFinish(v.Finish, c.Finish)
}

func sameFinish(a, b string) bool {
	return strings.EqualFold(cmp.Or(a, card.Normal), cmp.Or(b, card.Normal))
}

// price sets what a variant costs and whether it follows the market.
func price(ctx context.Context, row *models.CardVariant, variant *catalog.Variant, c Copies, rules models.CardPricing, quote *card.Quote, language string, isNew bool) error {
	if !isNew && c.Price == nil {
		return nil
	}

	row.FollowsMarket, row.AppliedPrice, row.ProposedPrice = c.FollowsMarket, nil, nil

	if c.FollowsMarket && quote != nil {
		if p, ok := marketOf(rules, quote.Prices, c.Condition, c.Finish, language); ok {
			row.MarketPrice, row.MarketPricedAt = &p.Amount, &p.At
		}
	}

	switch {
	case c.Price != nil:
		variant.Price = *c.Price
	case row.FollowsMarket && row.MarketPrice != nil:
		variant.Price = PriceFor(rules, *row.MarketPrice)
	default:
		return &Problem{"price", "Enter a price. There is no market price for this condition."}
	}

	if row.FollowsMarket {
		row.AppliedPrice = &variant.Price
	}

	return nil
}

func saveCard(ctx context.Context, known *models.Card, productID int64, c card.Card, quote *card.Quote) error {
	known.ProductID = productID

	// What is known already stays, because staff or orders may rely on it...
	fill := func(target *string, value string) { *target = cmp.Or(*target, value) }
	fill(&known.Game, c.Game.ID)
	fill(&known.GameName, c.Game.Name)
	fill(&known.SetCode, c.SetCode)
	fill(&known.SetName, c.SetName)
	fill(&known.Number, c.Number)
	fill(&known.Name, c.Name)
	fill(&known.Rarity, c.Rarity)
	fill(&known.Language, c.Language)
	fill(&known.MatchKey, c.Key())
	fillRefs(known, c.Refs)
	if quote != nil {
		fillRefs(known, quote.Refs)
	}

	if known.ID == 0 {
		known.Source, known.SourceID = cmp.Or(c.Source, models.CardByHand), cmp.Or(c.SourceID, rand.Text())
	} else if c.SourceID != "" && c.Source != models.CardFromFile && (known.Source == models.CardByHand || known.Source == models.CardFromFile) {
		// Now a catalog knows it...
		known.Source, known.SourceID = c.Source, c.SourceID
	}

	return models.Save(ctx, known.ID, known)
}

func fillRefs(c *models.Card, refs card.Refs) {
	c.TCGplayerID = cmp.Or(c.TCGplayerID, refs.TCGplayer)
	c.ScryfallID = cmp.Or(c.ScryfallID, refs.Scryfall)
	c.JustTCGID = cmp.Or(c.JustTCGID, refs.JustTCG)
}

func saveVariant(ctx context.Context, row models.CardVariant, cardID int64, variant models.Variant, c Copies) error {
	if sku := cmp.Or(variant.SKU, strings.TrimSpace(c.SKU), "TCG-"+strconv.FormatInt(variant.ID, 10)); sku != variant.SKU {
		if err := model.Update(ctx, &variant, db.Values{"sku": sku}); err != nil {
			return err
		}
	}

	row.CardID, row.VariantID = cardID, variant.ID
	row.Condition, row.Finish = c.Condition, cmp.Or(row.Finish, c.Finish)
	row.Grader, row.Grade, row.CertNumber = c.Grader, c.Grade, c.CertNumber
	row.TCGplayerSKU = cmp.Or(row.TCGplayerSKU, c.TCGplayerSKU)

	return models.Save(ctx, row.ID, &row)
}

func stock(ctx context.Context, intake Intake, c Copies, variantID int64) error {
	movement := inventory.Movement{
		VariantID: variantID, LocationID: intake.LocationID, Source: intake.Source,
		Key: fmt.Sprintf("singles:%s:%d", intake.Key, variantID), Cause: inventory.Cause{UserID: intake.UserID},
	}

	if intake.Counted {
		movement.Reason = "imported"

		return inventory.SetAvailable(ctx, c.Quantity, movement)
	}
	if c.Quantity == 0 {
		return nil
	}

	movement.Kind, movement.OnHand = models.MovementReceived, c.Quantity

	return inventory.Apply(ctx, movement)
}

// Kept starts a query of the copies whose variant wasn't deleted.
func Kept() *model.Builder[models.CardVariant] {
	return model.Query[models.CardVariant]().
		WhereRaw("variant_id in (select v.id from variants v where v.deleted_at is null)")
}

// Change is what staff may change about copies of a card.
type Change struct {
	Price         int64 `json:"price"`
	FollowsMarket bool  `json:"follows_market"`
}

// Update sets the price of a card variant. It settles a price that waited for
// staff, whichever they chose.
func Update(ctx context.Context, row models.CardVariant, change Change) error {
	if change.Price < 0 {
		return &Problem{"price", "A price can't be negative."}
	}
	if change.FollowsMarket && row.Grader != "" {
		return &Problem{"follows_market", "Slate has no market prices for graded cards."}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := setPrice(ctx, row.VariantID, change.Price); err != nil {
			return err
		}

		return model.Update(ctx, &row, db.Values{
			"follows_market": change.FollowsMarket, "applied_price": change.Price, "proposed_price": nil, "stale": change.FollowsMarket,
		})
	})
}

// Follow makes all card variants of a query follow the market, or keep the
// price they have now.
func Follow(ctx context.Context, query *model.Builder[models.CardVariant], follow bool) (int64, error) {
	values := db.Values{"follows_market": follow, "proposed_price": nil, "stale": follow}
	if follow {
		values["applied_price"] = nil
	}

	return query.WhereEq("grader", "").WhereEq("follows_market", !follow).Update(ctx, values)
}

func now(ctx context.Context) time.Time { return date.Now(ctx) }
