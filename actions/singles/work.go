package singles

import (
	"context"
	"errors"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

const (
	// Prices are read once a day...
	freshFor = 24 * time.Hour
	// ...in a few requests a minute, which every paid plan allows.
	requestsPerRun = 5
	pauseAfter     = 15 * time.Minute
	repriceBatch   = 500
	// Cheap cards may jump by any percentage without waiting for staff.
	smallChange = 100
)

// Work reads the market prices that are due and moves the prices that follow
// them.
func Work(ctx context.Context) error {
	_, err := module.Exclusively(ctx, "card-prices", work)

	return err
}

func work(ctx context.Context) error {
	rules, err := LoadPricing(ctx)
	if err != nil {
		return err
	}

	pricer, err := module.From(ctx).CardPricer(ctx)
	if err != nil {
		return err
	}
	if pricer == nil {
		return forget(ctx, rules)
	}

	// Nobody would see the new prices, or those that wait for staff...
	if on, err := module.Enabled(ctx, singles.ID); err != nil || !on {
		return err
	}

	if err := reprice(ctx, rules); err != nil {
		return err
	}
	if rules.PausedUntil != nil && now(ctx).Before(*rules.PausedUntil) {
		return nil
	}

	for range requestsPerRun {
		asked, err := readDue(ctx, pricer, rules)
		if err != nil {
			return pause(ctx, rules, err)
		}
		if asked == 0 {
			break
		}
	}

	if rules.Problem != "" {
		if err := model.Update(ctx, &rules, db.Values{"problem": "", "paused_until": nil}); err != nil {
			return err
		}
	}

	return reprice(ctx, rules)
}

// forget drops the market prices when the price source is switched off, because
// a source may only allow them to be used while the store has a plan. What the
// cards cost stays.
func forget(ctx context.Context, rules models.CardPricing) error {
	_, err := model.Query[models.CardVariant]().WhereNotNull("market_price").Update(ctx, db.Values{
		"market_price": nil, "market_priced_at": nil, "proposed_price": nil, "stale": false,
	})
	if err != nil {
		return err
	}

	if _, err = model.Query[models.CardScan]().WhereNotNull("quote").Update(ctx, db.Values{"quote": nil}); err != nil {
		return err
	}

	if _, err = model.Query[models.Card]().WhereNotNull("price_checked_at").Update(ctx, db.Values{"price_checked_at": nil}); err != nil || rules.Problem == "" {
		return err
	}

	return model.Update(ctx, &rules, db.Values{"problem": "", "paused_until": nil})
}

func pause(ctx context.Context, rules models.CardPricing, problem error) error {
	return model.Update(ctx, &rules, db.Values{"problem": problem.Error(), "paused_until": now(ctx).Add(pauseAfter)})
}

// due are the cards to read prices for: those with copies that aren't graded,
// and a name that the price source may know.
func due(ctx context.Context) *model.Builder[models.Card] {
	return model.Query[models.Card]().
		WhereRaw("price_checked_at is null or price_checked_at < ?", now(ctx).Add(-freshFor)).
		WhereRaw(`exists (select 1 from card_variants cv join variants v on v.id = cv.variant_id
			where cv.card_id = cards.id and cv.grader = '' and v.deleted_at is null
			and (cards.justtcg_id <> '' or cards.tcgplayer_id <> '' or cards.scryfall_id <> '' or cv.tcgplayer_sku <> ''))`)
}

func readDue(ctx context.Context, pricer card.Pricer, rules models.CardPricing) (int, error) {
	size, err := pricer.Batch(ctx)
	if err != nil {
		return 0, err
	}

	cards, err := due(ctx).OrderByRaw("price_checked_at nulls first").OrderBy("id").Limit(size).Get(ctx)
	if err != nil || len(cards) == 0 {
		return 0, err
	}

	ids := make([]int64, len(cards))
	for i, c := range cards {
		ids[i] = c.ID
	}

	copies, err := Kept().WhereIn("card_id", ids).WhereEq("grader", "").Get(ctx)
	if err != nil {
		return 0, err
	}

	lookups := make([]card.Lookup, len(cards))
	for i, c := range cards {
		lookups[i].Refs = refsOf(c)
		for _, v := range copies {
			if v.CardID == c.ID && v.TCGplayerSKU != "" {
				lookups[i].SKU = v.TCGplayerSKU
			}
		}
	}

	quotes, err := pricer.Quotes(ctx, lookups)
	if refused, ok := errors.AsType[*card.Refused](err); ok {
		return 0, refused
	}
	if err != nil {
		return 0, err
	}

	return len(cards), db.Transaction(ctx, func(ctx context.Context) error {
		for i, c := range cards {
			own := slices.DeleteFunc(slices.Clone(copies), func(v models.CardVariant) bool { return v.CardID != c.ID })
			if err := keepQuote(ctx, c, own, quoteOf(quotes, lookups[i]), rules); err != nil {
				return err
			}
		}

		return nil
	})
}

func refsOf(c models.Card) card.Refs {
	return card.Refs{TCGplayer: c.TCGplayerID, Scryfall: c.ScryfallID, JustTCG: c.JustTCGID}
}

func quoteOf(quotes []card.Quote, l card.Lookup) *card.Quote {
	for i, q := range quotes {
		if l.Refs.JustTCG != "" && q.Refs.JustTCG == l.Refs.JustTCG ||
			l.Refs.TCGplayer != "" && q.Refs.TCGplayer == l.Refs.TCGplayer ||
			l.Refs.Scryfall != "" && q.Refs.Scryfall == l.Refs.Scryfall ||
			l.SKU != "" && slices.ContainsFunc(q.Prices, func(p card.Price) bool { return p.SKU == l.SKU }) {
			return &quotes[i]
		}
	}

	return nil
}

func keepQuote(ctx context.Context, c models.Card, copies []models.CardVariant, quote *card.Quote, rules models.CardPricing) error {
	checked := db.Values{"price_checked_at": now(ctx)}

	if quote != nil {
		known := c
		fillRefs(&known, quote.Refs)
		checked["tcgplayer_id"], checked["scryfall_id"], checked["justtcg_id"] = known.TCGplayerID, known.ScryfallID, known.JustTCGID
	}

	if err := model.Update(ctx, &c, checked); err != nil || quote == nil {
		return err
	}

	for _, v := range copies {
		p, ok := marketOf(rules, quote.Prices, v.Condition, v.Finish, c.Language)
		if !ok {
			continue
		}

		if err := model.Update(ctx, &v, db.Values{"market_price": p.Amount, "market_priced_at": p.At, "stale": v.FollowsMarket}); err != nil {
			return err
		}
	}

	return nil
}

// reprice moves the prices of all copies that are marked as stale.
func reprice(ctx context.Context, rules models.CardPricing) error {
	last := int64(0)

	for {
		found, err := Kept().WhereEq("stale", true).WhereGt("id", last).With("variant").OrderBy("id").Limit(repriceBatch).Get(ctx)
		if err != nil || len(found) == 0 {
			return err
		}

		for _, v := range found {
			last = v.ID

			if err := db.Transaction(ctx, func(ctx context.Context) error { return move(ctx, v.ID, rules) }); err != nil {
				return err
			}
		}
	}
}

func move(ctx context.Context, id int64, rules models.CardPricing) error {
	v, err := model.Query[models.CardVariant]().WhereEq("id", id).LockForUpdate().First(ctx)
	if err != nil || !v.Stale {
		return err
	}

	variant, err := models.Kept[models.Variant]().WhereEq("id", v.VariantID).First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return err
	}

	settled := db.Values{"stale": false}

	switch {
	case db.IsNotFound(err) || !v.FollowsMarket || v.MarketPrice == nil:
		return model.Update(ctx, &v, settled)
	case v.AppliedPrice != nil && *v.AppliedPrice != variant.Price:
		// Someone set another price since, on the product's page or in another system...
		settled["follows_market"], settled["proposed_price"] = false, nil

		return model.Update(ctx, &v, settled)
	}

	next := PriceFor(rules, *v.MarketPrice)

	if far(variant.Price, next, rules.HoldPercent) {
		settled["proposed_price"], settled["applied_price"] = next, variant.Price

		return model.Update(ctx, &v, settled)
	}

	settled["proposed_price"], settled["applied_price"] = nil, next
	if err := model.Update(ctx, &v, settled); err != nil || next == variant.Price {
		return err
	}

	return setPrice(ctx, v.VariantID, next)
}

// far reports whether a price moves so much that it may be a mistake.
func far(from, to, percent int64) bool {
	change := max(from-to, to-from)

	return change >= smallChange && change*100 > from*percent
}

func setPrice(ctx context.Context, variantID, price int64) error {
	variant, err := models.Kept[models.Variant]().WhereEq("id", variantID).With("product").First(ctx)
	if err != nil || variant.Price == price {
		return err
	}

	product := *variant.Product
	if err := model.Update(ctx, &variant, db.Values{"price": price}); err != nil {
		return err
	}

	return outbox.Publish(ctx, outbox.ProductUpdated, map[string]any{
		"product_id": product.ID, "handle": product.Handle, "status": product.Status,
	})
}

// Backlog counts the cards whose prices are due, for the system monitor.
func Backlog(ctx context.Context) (monitor.Counts, error) {
	pricer, err := module.From(ctx).CardPricer(ctx)
	if err != nil || pricer == nil {
		return monitor.Counts{}, err
	}

	rules, err := LoadPricing(ctx)
	if err != nil {
		return monitor.Counts{}, err
	}

	waiting, err := due(ctx).Count(ctx)
	counts := monitor.Counts{Waiting: waiting}
	if rules.Problem != "" {
		counts.Failed = 1
	}

	return counts, err
}
