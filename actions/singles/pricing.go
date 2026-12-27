package singles

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

// Offer is what the store pays for a copy of a card.
type Offer struct {
	Cash   int64 `json:"cash"`
	Credit int64 `json:"credit"`
}

func LoadPricing(ctx context.Context) (models.CardPricing, error) {
	return model.Query[models.CardPricing]().OrderBy("id").First(ctx)
}

// SavePricing changes the rules. Prices follow in the background.
func SavePricing(ctx context.Context, rules models.CardPricing) error {
	for i, rule := range rules.OfferRules.V {
		if problem := checkRule(rule); problem != "" {
			return &Problem{fmt.Sprintf("offer_rules.%d", i), problem}
		}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		current, err := LoadPricing(ctx)
		if err != nil {
			return err
		}

		err = model.Update(ctx, &current, db.Values{
			"percent": rules.Percent, "minimum_price": rules.MinimumPrice, "rounding": rules.Rounding,
			"cash_percent": rules.CashPercent, "credit_percent": rules.CreditPercent,
			"lightly_played_percent": rules.LightlyPlayedPercent, "moderately_played_percent": rules.ModeratelyPlayedPercent,
			"heavily_played_percent": rules.HeavilyPlayedPercent, "damaged_percent": rules.DamagedPercent,
			"hold_percent": rules.HoldPercent, "offer_rules": rules.OfferRules,
		})
		if err != nil {
			return err
		}

		_, err = model.Query[models.CardVariant]().WhereEq("follows_market", true).WhereNotNull("market_price").
			Update(ctx, db.Values{"stale": true})

		return err
	})
}

// PriceFor is what the store asks for a copy with this market price.
func PriceFor(rules models.CardPricing, market int64) int64 {
	return max(round(share(market, rules.Percent), rules.Rounding), rules.MinimumPrice)
}

func checkRule(rule models.OfferRule) string {
	switch {
	case rule.Condition != "" && card.ConditionName(rule.Condition) == "":
		return "Choose a condition from the list."
	case rule.InStock < 0 || rule.From != nil && *rule.From < 0:
		return "Enter numbers that aren't negative."
	case rule.Below != nil && (*rule.Below <= 0 || rule.From != nil && *rule.Below <= *rule.From):
		return "No market price is in this range."
	case min(rule.CashPercent, rule.CreditPercent) < 0 || max(rule.CashPercent, rule.CreditPercent) > 100:
		return "Enter percentages between 0 and 100."
	}

	return ""
}

// Wanted is a copy of a card that someone offers the store.
type Wanted struct {
	Game      string
	Rarity    string
	Condition string
	Market    int64
	// InStock is how many copies of the card the store has, in any condition.
	InStock int64
}

// OfferFor is what the store pays for a copy, if staff don't decide otherwise.
func OfferFor(rules models.CardPricing, w Wanted) Offer {
	cash, credit := rules.CashPercent, rules.CreditPercent

	for _, rule := range rules.OfferRules.V {
		if about(rule, w) {
			cash, credit = rule.CashPercent, rule.CreditPercent

			break
		}
	}

	return Offer{Cash: w.Market * cash / 100, Credit: w.Market * credit / 100}
}

func about(rule models.OfferRule, w Wanted) bool {
	return cmp.Or(rule.Game, w.Game) == w.Game &&
		strings.EqualFold(cmp.Or(rule.Rarity, w.Rarity), w.Rarity) &&
		cmp.Or(rule.Condition, w.Condition) == w.Condition &&
		(rule.From == nil || w.Market >= *rule.From) &&
		(rule.Below == nil || w.Market < *rule.Below) &&
		w.InStock >= rule.InStock
}

func share(amount, percent int64) int64 { return (amount*percent + 50) / 100 }

// round goes up, so that rounding never costs the store money.
func round(amount int64, rounding string) int64 {
	up := func(step int64) int64 { return (amount + step - 1) / step * step }

	switch rounding {
	case models.RoundQuarters:
		return up(25)
	case models.RoundHalves:
		return up(50)
	case models.RoundWhole:
		return up(100)
	case models.RoundNines:
		return (amount+100)/100*100 - 1
	}

	return amount
}

// OfferOf says what the store pays for a card variant, or nil without a market
// price.
func OfferOf(ctx context.Context, variantID int64) (*Offer, error) {
	copies, err := model.Query[models.CardVariant]().WhereEq("variant_id", variantID).With("card").Get(ctx)
	if err != nil {
		return nil, err
	}

	offers, err := OffersOf(ctx, copies)
	if err != nil || len(offers) == 0 {
		return nil, err
	}

	return new(offers[variantID]), nil
}

// OffersOf says what the store pays for card variants, by the ID of the
// variant. It leaves out those without a market price. Load their cards first.
func OffersOf(ctx context.Context, copies []models.CardVariant) (map[int64]Offer, error) {
	rules, err := LoadPricing(ctx)
	if err != nil {
		return nil, err
	}

	ids := make([]int64, len(copies))
	for i, v := range copies {
		ids[i] = v.CardID
	}

	stock, err := onHand(ctx, ids)
	if err != nil {
		return nil, err
	}

	offers := map[int64]Offer{}
	for _, v := range copies {
		if v.MarketPrice != nil {
			offers[v.VariantID] = OfferFor(rules, Wanted{v.Card.Game, v.Card.Rarity, v.Condition, *v.MarketPrice, stock[v.CardID]})
		}
	}

	return offers, nil
}

// onHand counts the copies of cards in all conditions and locations.
func onHand(ctx context.Context, cardIDs []int64) (map[int64]int64, error) {
	type row struct {
		CardID int64
		Count  int64
	}

	if len(cardIDs) == 0 {
		return nil, nil
	}

	rows, err := db.Select[row](ctx, `
		select cv.card_id, sum(l.on_hand)::bigint as count
		from card_variants cv
		join inventory_levels l on l.variant_id = cv.variant_id
		join locations o on o.id = l.location_id and o.deleted_at is null
		where cv.card_id = any(?)
		group by cv.card_id`, cardIDs)

	counts := map[int64]int64{}
	for _, r := range rows {
		counts[r.CardID] = r.Count
	}

	return counts, err
}

// marketOf picks the price of a condition and finish, or estimates it from
// Near Mint when nobody sold that condition lately.
func marketOf(rules models.CardPricing, prices []card.Price, condition, finish, language string) (card.Price, bool) {
	find := func(condition string) (card.Price, bool) {
		for _, p := range prices {
			if p.Condition == condition && sameFinish(p.Finish, finish) && p.Language == language {
				return p, true
			}
		}

		return card.Price{}, false
	}

	if p, ok := find(condition); ok {
		return p, true
	}

	percent, estimated := map[string]int64{
		card.LightlyPlayed:    rules.LightlyPlayedPercent,
		card.ModeratelyPlayed: rules.ModeratelyPlayedPercent,
		card.HeavilyPlayed:    rules.HeavilyPlayedPercent,
		card.Damaged:          rules.DamagedPercent,
	}[condition]

	p, ok := find(card.NearMint)
	p.Amount = share(p.Amount, percent)

	return p, ok && estimated && p.Amount > 0
}

// Suggestion is what one condition and finish of a card should cost.
type Suggestion struct {
	Condition string `json:"condition"`
	Finish    string `json:"finish"`
	Market    int64  `json:"market"`
	Price     int64  `json:"price"`
	Offer     Offer  `json:"offer"`
}

// Suggest looks up today's prices of a card in all its conditions. It has no
// suggestions without a price source, or when that doesn't know the card.
func Suggest(ctx context.Context, c card.Card) ([]Suggestion, error) {
	quote, err := QuoteFor(ctx, c)
	if err != nil || quote == nil {
		return []Suggestion{}, err
	}

	return SuggestFrom(ctx, c, *quote)
}

// SuggestFrom works out what a card should cost from prices that were read
// before.
func SuggestFrom(ctx context.Context, c card.Card, quote card.Quote) ([]Suggestion, error) {
	rules, err := LoadPricing(ctx)
	if err != nil {
		return nil, err
	}

	known, err := findCard(ctx, c)
	if err != nil {
		return nil, err
	}

	stock, err := onHand(ctx, []int64{known.ID})
	if err != nil {
		return nil, err
	}

	suggestions := []Suggestion{}
	for _, finish := range c.Finishes {
		for _, condition := range card.Conditions {
			if p, ok := marketOf(rules, quote.Prices, condition.Code, finish, c.Language); ok {
				suggestions = append(suggestions, Suggestion{
					Condition: condition.Code, Finish: finish, Market: p.Amount, Price: PriceFor(rules, p.Amount),
					Offer: OfferFor(rules, Wanted{c.Game.ID, c.Rarity, condition.Code, p.Amount, stock[known.ID]}),
				})
			}
		}
	}

	return suggestions, nil
}

// QuoteFor reads the prices of a card, or nil when no price source knows it.
func QuoteFor(ctx context.Context, c card.Card) (*card.Quote, error) {
	pricer, err := module.From(ctx).CardPricer(ctx)
	if err != nil || pricer == nil || c.Refs == (card.Refs{}) {
		return nil, err
	}

	quotes, err := pricer.Quotes(ctx, []card.Lookup{{Refs: c.Refs}})
	if err != nil || len(quotes) == 0 {
		return nil, err
	}

	return &quotes[0], nil
}
