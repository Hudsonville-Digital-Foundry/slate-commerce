package tradeins

import (
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/tradeins"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	cards "github.com/hudsonville-digital-foundry/slate-commerce/modules/singles"
	settings "github.com/hudsonville-digital-foundry/slate-commerce/modules/tradeins"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type filters struct {
	Search  string `json:"search"`
	StoreID int64  `json:"store_id"`
	Status  string `json:"status"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	type query = *model.Builder[models.TradeIn]

	found, err := model.Query[models.TradeIn]().With("customer", "items").
		WhereEqIf(f.Status != "", "status", f.Status).
		WhereRaw(access.From(r).Within(f.StoreID)).
		When(f.Search != "", func(q query) query {
			return q.WhereGroup(func(q query) query {
				return q.WhereContains("number", f.Search).
					OrWhereRaw("customer_id in (select id from customers where strpos(lower(first_name || ' ' || last_name || ' ' || coalesce(email, '')), lower(?)) > 0)", f.Search).
					OrWhereRaw("id in (select trade_in_id from trade_in_items where strpos(lower(title), lower(?)) > 0)", f.Search)
			})
		}).
		OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	rates, err := loadRates(r, store.Managed(r).ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/TradeIns/Index", inertia.Props{"trade_ins": found, "filters": f, "rates": rates})
}

// rates are what the store pays, in millionths of what it sells for.
type rates struct {
	CashPPM   int64                `json:"cash_ppm"`
	CreditPPM int64                `json:"credit_ppm"`
	Types     []models.TradeInRate `json:"types"`
}

func loadRates(r *web.Request, storeID int64) (rates, error) {
	usual, err := module.Load(r, settings.ID)
	if err != nil {
		return rates{}, err
	}

	types, err := model.Query[models.TradeInRate]().WhereEq("store_id", storeID).OrderBy("product_type").OrderBy("condition").OrderBy("minimum_price").OrderBy("minimum_stock").Get(r)

	return rates{CashPPM: usual.PPM("cash_percent"), CreditPPM: usual.PPM("credit_percent"), Types: append([]models.TradeInRate{}, types...)}, err
}

func Create(r *web.Request) *web.Response { return form(r, nil) }

func Show(r *web.Request) *web.Response {
	tradeIn, err := model.Query[models.TradeIn]().With("customer", "location", "user", "lot", "items.variant.product").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	slices.SortFunc(tradeIn.Items, func(a, b models.TradeInItem) int { return a.Position - b.Position })

	return form(r, &tradeIn)
}

func form(r *web.Request, tradeIn *models.TradeIn) *web.Response {
	storeID := store.Managed(r).ID
	if tradeIn != nil {
		storeID = tradeIn.StoreID
	}

	rates, err := loadRates(r, storeID)
	if err != nil {
		return web.Fail(err)
	}

	locations, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	stock, offers := map[string]int64{}, map[string]*singles.Offer{}
	if tradeIn != nil {
		for _, item := range tradeIn.Items {
			if item.VariantID == nil {
				continue
			}

			onHand, err := model.Query[models.InventoryLevel]().WhereEq("variant_id", *item.VariantID).Sum[int64](r, "on_hand")
			if err != nil {
				return web.Fail(err)
			}
			stock[item.Key] = onHand

			if offers[item.Key], err = singles.OfferOf(r, *item.VariantID); err != nil {
				return web.Fail(err)
			}
		}
	}

	hasCards, openLots, err := lotsFor(r, tradeIn)
	if err != nil {
		return web.Fail(err)
	}

	if !access.From(r).Can(access.ManageSingles, access.ViewCosts) {
		hasCards, openLots = false, nil
		if tradeIn != nil {
			tradeIn.Lot = nil
		}
	}

	return inertia.Render("Admin/TradeIns/Show", inertia.Props{
		"trade_in": tradeIn, "rates": rates, "locations": locations, "stock": stock, "offers": offers, "has_cards": hasCards, "lots": openLots,
	})
}

// lotsFor says whether a trade-in has cards to put in a lot, and which lots are
// open.
func lotsFor(r *web.Request, tradeIn *models.TradeIn) (bool, []models.Lot, error) {
	if tradeIn == nil || tradeIn.Status != models.TradeInAccepted || tradeIn.LotID != nil {
		return false, nil, nil
	}

	if on, err := module.Enabled(r, cards.ID); err != nil || !on {
		return false, nil, err
	}

	cards, err := lots.CardsOf(r, tradeIn.ID)
	if err != nil || len(cards) == 0 {
		return false, nil, err
	}

	found, err := model.Query[models.Lot]().WhereRaw(access.From(r).Within(0)).WhereEq("status", models.LotOpen).OrderByDesc("id").Get(r)

	return true, found, err
}

type offerForm struct {
	Key        string          `json:"key"`
	CustomerID int64           `json:"customer_id"`
	LocationID int64           `json:"location_id"`
	Note       string          `json:"note"`
	Items      []tradeins.Item `json:"items"`
}

func (f *offerForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Key, rule.Max(100)), rule.Field(&f.Note, rule.Max(5000)))
}

func (f offerForm) offer(r *web.Request) tradeins.Offer {
	return tradeins.Offer{
		Key: f.Key, CustomerID: f.CustomerID, LocationID: f.LocationID, Note: f.Note, Items: f.Items, UserID: &models.CurrentUser(r).ID,
	}
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[offerForm]()
	if err != nil {
		return web.Fail(err)
	}

	tradeIn, err := tradeins.Create(store.Managing(r), f.offer(r))
	if err != nil {
		return problems.Fail(err)
	}

	return respond.Moved(r, nil, "/admin/trade-ins/"+strconv.FormatInt(tradeIn.ID, 10), "Offer saved.")
}

func Update(r *web.Request) *web.Response {
	tradeIn, err := model.FromRoute[models.TradeIn](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[offerForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, tradeins.Update(r, tradeIn.ID, f.offer(r)), "Offer saved.")
}

type decision struct {
	// Payout is empty when the customer declined.
	Payout string `json:"payout"`
}

func StoreDecision(r *web.Request) *web.Response {
	tradeIn, err := model.FromRoute[models.TradeIn](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Bind[decision]()
	if err != nil {
		return web.Fail(err)
	}

	if f.Payout == "" {
		return respond.Saved(r, tradeins.Decline(r, tradeIn.ID), "Offer declined. Nothing was paid or put into stock.")
	}

	_, err = tradeins.Accept(r, tradeIn.ID, f.Payout, &models.CurrentUser(r).ID)

	return respond.Saved(r, err, "Trade-in done. The items are in stock, and new products are drafts until you publish them.")
}

type rateForm struct {
	ProductType  string `json:"product_type"`
	Condition    string `json:"condition"`
	MinimumPrice int64  `json:"minimum_price"`
	MinimumStock int64  `json:"minimum_stock"`
	CashPPM      int64  `json:"cash_ppm"`
	CreditPPM    int64  `json:"credit_ppm"`
}

func (f *rateForm) Rules() validation.Rules {
	const wrong = "Enter a percentage from 0 to 100."

	return validation.For(f,
		rule.Field(&f.ProductType, rule.Max(255)),
		rule.Field(&f.Condition, rule.Max(255)),
		rule.Field(&f.MinimumPrice, rule.Min(int64(0))),
		rule.Field(&f.MinimumStock, rule.Min(int64(0))),
		rule.Field(&f.CashPPM, rule.Between(int64(0), int64(1_000_000)).Message(wrong)),
		rule.Field(&f.CreditPPM, rule.Between(int64(0), int64(1_000_000)).Message(wrong)),
	)
}

// StoreRate sets what the store pays for some items, also when there was a rate
// for the same ones.
func StoreRate(r *web.Request) *web.Response {
	f, err := r.Validate[rateForm]()
	if err != nil {
		return web.Fail(err)
	}

	items := db.Values{
		"store_id": store.Managed(r).ID, "product_type": strings.TrimSpace(f.ProductType), "condition": strings.TrimSpace(f.Condition),
		"minimum_price": f.MinimumPrice, "minimum_stock": f.MinimumStock,
	}
	if items["product_type"] == "" && items["condition"] == "" && f.MinimumPrice == 0 && f.MinimumStock == 0 {
		return web.Invalid("product_type", "Say which items this is for. The usual rate is in the module's settings.")
	}

	_, _, err = model.UpdateOrCreate[models.TradeInRate](r, items, db.Values{"cash_ppm": f.CashPPM, "credit_ppm": f.CreditPPM})

	return respond.Saved(r, err, "Rate saved.")
}

func DestroyRate(r *web.Request) *web.Response {
	rate, err := model.FromRoute[models.TradeInRate](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &rate), "Rate deleted.")
}
