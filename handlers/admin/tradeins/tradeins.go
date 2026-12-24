package tradeins

import (
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/tradeins"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	settings "github.com/hudsonville-digital-foundry/slate-commerce/modules/tradeins"
)

type filters struct {
	Search string `json:"search"`
	Status string `json:"status"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	type query = *model.Builder[models.TradeIn]

	found, err := model.Query[models.TradeIn]().With("customer", "items").
		WhereEqIf(f.Status != "", "status", f.Status).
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

	rates, err := loadRates(r)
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

func loadRates(r *web.Request) (rates, error) {
	usual, err := module.Load(r, settings.ID)
	if err != nil {
		return rates{}, err
	}

	types, err := model.Query[models.TradeInRate]().OrderBy("product_type").Get(r)

	return rates{CashPPM: usual.PPM("cash_percent"), CreditPPM: usual.PPM("credit_percent"), Types: append([]models.TradeInRate{}, types...)}, err
}

func Create(r *web.Request) *web.Response { return form(r, nil) }

func Show(r *web.Request) *web.Response {
	tradeIn, err := model.Query[models.TradeIn]().With("customer", "location", "user", "items.variant.product").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	slices.SortFunc(tradeIn.Items, func(a, b models.TradeInItem) int { return a.Position - b.Position })

	return form(r, &tradeIn)
}

func form(r *web.Request, tradeIn *models.TradeIn) *web.Response {
	rates, err := loadRates(r)
	if err != nil {
		return web.Fail(err)
	}

	locations, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/TradeIns/Show", inertia.Props{"trade_in": tradeIn, "rates": rates, "locations": locations})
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

	tradeIn, err := tradeins.Create(r, f.offer(r))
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
	ProductType string `json:"product_type"`
	CashPPM     int64  `json:"cash_ppm"`
	CreditPPM   int64  `json:"credit_ppm"`
}

func (f *rateForm) Rules() validation.Rules {
	const wrong = "Enter a percentage from 0 to 100."

	return validation.For(f,
		rule.Field(&f.ProductType, rule.Required, rule.Max(255)),
		rule.Field(&f.CashPPM, rule.Between(int64(0), int64(1_000_000)).Message(wrong)),
		rule.Field(&f.CreditPPM, rule.Between(int64(0), int64(1_000_000)).Message(wrong)),
	)
}

// StoreRate sets what the store pays for a product type, also when it already
// had a rate.
func StoreRate(r *web.Request) *web.Response {
	f, err := r.Validate[rateForm]()
	if err != nil {
		return web.Fail(err)
	}

	_, _, err = model.UpdateOrCreate[models.TradeInRate](r,
		map[string]any{"product_type": strings.TrimSpace(f.ProductType)}, map[string]any{"cash_ppm": f.CashPPM, "credit_ppm": f.CreditPPM})

	return respond.Saved(r, err, "Rate saved.")
}

func DestroyRate(r *web.Request) *web.Response {
	rate, err := model.FromRoute[models.TradeInRate](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &rate), "Rate deleted.")
}
