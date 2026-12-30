// Package singles has the admin pages for single trading cards.
package singles

import (
	"errors"
	"log/slog"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	adminlots "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type listed struct {
	singles.Filter

	// ID finds one of them, or everything when it is 0.
	ID int64 `json:"id"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[listed]()
	if err != nil {
		return web.Fail(err)
	}

	type query = *model.Builder[models.CardVariant]

	found, err := f.Query().When(f.ID != 0, func(q query) query { return q.WhereEq("id", f.ID) }).
		With("card.product.media.stored_image", "card.product.media.video.poster", "variant.levels").
		OrderByRaw("(select concat(c.name, c.set_name, c.number) from cards c where c.id = card_variants.card_id)").
		OrderBy("card_id").OrderBy("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	waiting, err := singles.Filter{Show: "waiting"}.Query().Count(r)
	if err != nil {
		return web.Fail(err)
	}

	owned, err := singles.Games(r)
	if err != nil {
		return web.Fail(err)
	}

	locations, err := locations(r)
	if err != nil {
		return web.Fail(err)
	}

	rules, err := singles.LoadPricing(r)
	if err != nil {
		return web.Fail(err)
	}

	offers, err := singles.OffersOf(r, found.Items())
	if err != nil {
		return web.Fail(err)
	}

	pricer, err := module.From(r).CardPricer(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Singles/Index", inertia.Props{
		"singles": found, "filters": f.Filter, "waiting": waiting, "games": owned, "locations": locations, "conditions": card.Conditions,
		"problem": rules.Problem, "has_prices": pricer != nil, "offers": offers, "pictures": pictures(r, found.Items()),
	})
}

// pictures are the small images of the cards, by product.
func pictures(r *web.Request, copies []models.CardVariant) map[int64]string {
	addresses := map[int64]string{}
	for _, v := range copies {
		if found := images.Of(*v.Card.Product); len(found) > 0 {
			addresses[v.Card.ProductID] = images.Thumbnail(r, found[0])
		}
	}

	return addresses
}

func locations(r *web.Request) ([]models.Location, error) {
	return models.Kept[models.Location]().OrderBy("position").OrderBy("id").Get(r)
}

type search struct {
	Game     string `json:"game"`
	Search   string `json:"search"`
	Set      string `json:"set"`
	Number   string `json:"number"`
	Language string `json:"language"`
	// Lot is the one that the cards came in with, or 0.
	Lot int64 `json:"lot"`
}

func (s *search) Rules() validation.Rules {
	return validation.For(s,
		rule.Field(&s.Search, rule.Max(200)), rule.Field(&s.Set, rule.Max(100)), rule.Field(&s.Number, rule.Max(30)),
	)
}

// Create shows the cards that a catalog has for a search, to add one of them.
func Create(r *web.Request) *web.Response {
	s := search{Language: "en"}
	if err := r.QueryInto(&s); err != nil {
		return web.Fail(err)
	}

	games, problem, err := singles.CatalogGames(r)
	if err != nil {
		return web.Fail(err)
	}
	if s.Game == "" && len(games) > 0 {
		s.Game = games[0].ID
	}

	results := []card.Card{}
	if s.Search != "" || s.Set != "" && s.Number != "" {
		query := card.Query{Game: s.Game, Text: s.Search, Set: s.Set, Number: s.Number, Language: s.Language}
		if results, err = singles.Search(r, query); err != nil {
			results, problem = []card.Card{}, explain(r, err)
		}
	}

	locations, err := locations(r)
	if err != nil {
		return web.Fail(err)
	}

	var lot *models.Lot
	if s.Lot != 0 {
		if err := auth.Allow(access.From(r).Can(access.ViewCosts)); err != nil {
			return web.Fail(err)
		}

		if err := adminlots.MayUse(r, s.Lot); err != nil {
			return web.Fail(err)
		}

		found, err := lots.Open(r, s.Lot)
		if err != nil {
			return problems.Fail(err)
		}
		lot = &found
	}

	return inertia.Render("Admin/Singles/Create", inertia.Props{
		"games": games, "filters": s, "results": results, "problem": problem, "locations": locations,
		"conditions": card.Conditions, "languages": card.Languages, "graders": singles.Graders, "lot": lot,
	})
}

func explain(r *web.Request, err error) string {
	if refused, ok := errors.AsType[*card.Refused](err); ok {
		return refused.Message
	}

	slog.ErrorContext(r, "a card catalog could not be reached", "error", err)

	return "The card catalog couldn't be reached. Try again in a minute, or enter the card by hand."
}

type details struct {
	Card        card.Card            `json:"card"`
	Suggestions []singles.Suggestion `json:"suggestions"`
	// Have is what the store has of the card already.
	Have    []singles.Have `json:"have"`
	Problem string         `json:"problem"`
}

type which struct {
	Source   string `json:"source"`
	SourceID string `json:"source_id"`
	Language string `json:"language"`
}

// ShowCard has what staff need to know to add a card: its finishes, what it
// sells for, and the copies that are there.
func ShowCard(r *web.Request) *web.Response {
	w, err := r.Query[which]()
	if err != nil {
		return web.Fail(err)
	}

	found, err := singles.Find(r, w.Source, w.SourceID, w.Language)
	if err != nil {
		return web.JSON(details{Problem: explainFind(r, err)})
	}

	d := details{Card: found}

	if d.Have, err = singles.HaveOf(r, found); err != nil {
		return web.Fail(err)
	}

	if d.Suggestions, err = singles.Suggest(r, found); err != nil {
		slog.ErrorContext(r, "the prices of a card could not be read", "error", err)
		d.Suggestions, d.Problem = []singles.Suggestion{}, "The market prices couldn't be read, so enter your own. "+err.Error()+"."
	}

	return web.JSON(d)
}

func explainFind(r *web.Request, err error) string {
	if errors.Is(err, card.ErrNotFound) {
		return "The catalog doesn't have this card anymore. Search again."
	}

	return explain(r, err)
}

type form struct {
	// Source and SourceID name a card in a catalog. Without them, Card says what
	// it is.
	Source     string           `json:"source"`
	SourceID   string           `json:"source_id"`
	Language   string           `json:"language"`
	Card       manual           `json:"card"`
	Copies     []singles.Copies `json:"copies"`
	LocationID int64            `json:"location_id"`
	Key        string           `json:"key"`
	// LotID is the lot that the cards came in with, or 0.
	LotID int64 `json:"lot_id"`
}

type manual struct {
	Game    string `json:"game"`
	SetName string `json:"set_name"`
	Number  string `json:"number"`
	Name    string `json:"name"`
	Rarity  string `json:"rarity"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Key, rule.Required, rule.Max(100)),
		rule.Field(&f.Copies, rule.Max(50)),
	)
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	location, err := models.Kept[models.Location]().WhereEq("id", f.LocationID).First(r)
	if err != nil {
		return web.Invalid("location_id", "Choose where the cards are.")
	}

	c := card.Card{
		Source: models.CardByHand, Game: card.Game{ID: card.GameID(f.Card.Game), Name: f.Card.Game}, SetName: f.Card.SetName,
		Number: f.Card.Number, Name: f.Card.Name, Rarity: f.Card.Rarity, Language: f.Language,
	}
	if f.SourceID != "" {
		if c, err = singles.Find(r, f.Source, f.SourceID, f.Language); err != nil {
			return web.Invalid("copies", explainFind(r, err))
		}
	}

	if f.LotID != 0 {
		if err := auth.Allow(access.From(r).Can(access.ViewCosts)); err != nil {
			return web.Fail(err)
		}

		if err := adminlots.MayUse(r, f.LotID); err != nil {
			return web.Fail(err)
		}

		if _, err := lots.Open(r, f.LotID); err != nil {
			return problems.Fail(err)
		}
	}

	userID := &models.CurrentUser(r).ID

	added, err := singles.Add(store.Managing(r), singles.Intake{Card: c, Copies: f.Copies, LocationID: location.ID, Key: f.Key, UserID: userID})
	if err == nil && f.LotID != 0 {
		cards := make([]lots.Wanted, len(f.Copies))
		for i, id := range added.VariantIDs {
			cards[i] = lots.Wanted{VariantID: id, Quantity: f.Copies[i].Quantity}
		}

		err = lots.Receive(r, f.LotID, location.ID, f.Key, cards, userID)
	}

	return respond.Saved(r, err, "Added to stock: "+added.Product.Title+".")
}

func Update(r *web.Request) *web.Response {
	row, err := singles.Kept().FromRouteBy(r, "single", "id")
	if err != nil {
		return web.Fail(err)
	}

	change, err := r.JSON[singles.Change]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, singles.Update(r, row, change), "Price saved.")
}

type following struct {
	singles.Filter
	Follow bool `json:"follow"`
}

// UpdateFollowing switches everything that the filters show.
func UpdateFollowing(r *web.Request) *web.Response {
	f, err := r.JSON[following]()
	if err != nil {
		return web.Fail(err)
	}

	_, err = singles.Follow(r, f.Query(), f.Follow)
	message := "These prices stay as they are."
	if f.Follow {
		message = "These prices will follow the market. New ones appear within a few minutes."
	}

	return respond.Saved(r, err, message)
}

func EditPricing(r *web.Request) *web.Response {
	rules, err := singles.LoadPricing(r)
	if err != nil {
		return web.Fail(err)
	}

	owned, err := singles.Games(r)
	if err != nil {
		return web.Fail(err)
	}

	rarities, err := model.Query[models.Card]().WhereNe("rarity", "").Distinct().OrderBy("rarity").Pluck[string](r, "rarity")
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Singles/Pricing", inertia.Props{
		"rules": rules, "games": owned, "rarities": rarities, "conditions": card.Conditions,
	})
}

func UpdatePricing(r *web.Request) *web.Response {
	rules, err := r.Validate[pricing]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, singles.SavePricing(r, rules.CardPricing()), "Pricing saved. Prices follow within a few minutes.")
}

type pricing struct {
	Percent                 int64  `json:"percent"`
	MinimumPrice            int64  `json:"minimum_price"`
	Rounding                string `json:"rounding"`
	CashPercent             int64  `json:"cash_percent"`
	CreditPercent           int64  `json:"credit_percent"`
	LightlyPlayedPercent    int64  `json:"lightly_played_percent"`
	ModeratelyPlayedPercent int64  `json:"moderately_played_percent"`
	HeavilyPlayedPercent    int64  `json:"heavily_played_percent"`
	DamagedPercent          int64  `json:"damaged_percent"`
	HoldPercent             int64  `json:"hold_percent"`

	OfferRules []models.OfferRule `json:"offer_rules"`
}

func (p *pricing) Rules() validation.Rules {
	return validation.For(p,
		rule.Field(&p.Percent, rule.Between(1, 1000)),
		rule.Field(&p.MinimumPrice, rule.Between(0, 1_000_000)),
		rule.Field(&p.Rounding, rule.In(models.RoundExact, models.RoundQuarters, models.RoundHalves, models.RoundWhole, models.RoundNines)),
		rule.Field(&p.CashPercent, rule.Between(0, 100)),
		rule.Field(&p.CreditPercent, rule.Between(0, 100)),
		rule.Field(&p.LightlyPlayedPercent, rule.Between(1, 100)),
		rule.Field(&p.ModeratelyPlayedPercent, rule.Between(1, 100)),
		rule.Field(&p.HeavilyPlayedPercent, rule.Between(1, 100)),
		rule.Field(&p.DamagedPercent, rule.Between(1, 100)),
		rule.Field(&p.HoldPercent, rule.Between(1, 1000)),
		rule.Field(&p.OfferRules, rule.Max(100)),
	)
}

func (p pricing) CardPricing() models.CardPricing {
	return models.CardPricing{
		Percent: p.Percent, MinimumPrice: p.MinimumPrice, Rounding: p.Rounding, CashPercent: p.CashPercent, CreditPercent: p.CreditPercent,
		LightlyPlayedPercent: p.LightlyPlayedPercent, ModeratelyPlayedPercent: p.ModeratelyPlayedPercent,
		HeavilyPlayedPercent: p.HeavilyPlayedPercent, DamagedPercent: p.DamagedPercent, HoldPercent: p.HoldPercent,
		OfferRules: db.NewJSON(p.OfferRules),
	}
}
