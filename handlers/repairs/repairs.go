// Package repairs holds the page where customers follow a repair.
package repairs

import (
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	settings "github.com/hudsonville-digital-foundry/slate-commerce/modules/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func find(r *web.Request) (models.Repair, error) {
	return model.Query[models.Repair]().WhereEq("store_id", store.From(r).ID).FromRouteBy(r, "repair", "token")
}

func Show(r *web.Request) *web.Response {
	repair, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	// Someone may come back from paying before the event about it was handled...
	if err := repairs.CatchUp(r, repair.ID); err != nil {
		r.Report(err)
	}

	if err := model.Load(r, &repair, "items", "payments"); err != nil {
		return web.Fail(err)
	}

	usual, err := module.Load(r, settings.ID)
	if err != nil {
		return web.Fail(err)
	}

	providers, err := module.From(r).Payments(r)
	if err != nil {
		return web.Fail(err)
	}

	due, deposit := repairs.Due(repair)
	shop := store.From(r)

	return inertia.Render("Repairs/Show", inertia.Props{
		"token": repair.Token, "repair": describe(repair), "due": due, "due_is_deposit": deposit, "payments": providers, "terms": usual["terms"],
		"store": map[string]string{"name": shop.Name, "url": shop.SiteURL},
	}).WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Robots-Tag", "noindex").
		WithHeader("Referrer-Policy", "no-referrer")
}

// describe leaves out what only staff should see.
func describe(repair models.Repair) map[string]any {
	slices.SortFunc(repair.Items, func(a, b models.RepairItem) int { return a.Position - b.Position })

	// Prices that staff are still working on aren't an estimate yet...
	items := repair.Items
	if repair.Status == models.RepairReceived || repair.Status == models.RepairCanceled {
		items = []models.RepairItem{}
	}

	return map[string]any{
		"number": repair.Number, "status": repair.Status, "device": repair.Device, "problem": repair.Problem, "belongings": repair.Belongings,
		"due_at": repair.DueAt, "currency": repair.Currency, "deposit": repair.Deposit, "items": items, "subtotal": repair.Subtotal(),
		"tax_total": repair.TaxTotal, "tax_pending": repair.TaxPending, "taxes_included": repair.TaxesIncluded, "total": repair.Total(), "paid": repair.Paid(), "created_at": repair.CreatedAt,
	}
}

type answer struct {
	Approved bool  `json:"approved"`
	Total    int64 `json:"total"`
}

func StoreAnswer(r *web.Request) *web.Response {
	repair, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Bind[answer]()
	if err != nil {
		return web.Fail(err)
	}

	if err := repairs.Answer(r, repair.ID, f.Approved, f.Total); err != nil {
		return problems.Fail(err)
	}

	return web.Back()
}

type paymentForm struct {
	Provider string `json:"provider"`
	Amount   int64  `json:"amount"`
}

func StorePayment(r *web.Request) *web.Response {
	repair, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Bind[paymentForm]()
	if err != nil {
		return web.Fail(err)
	}

	next, err := repairs.Pay(r, repair, f.Provider, f.Amount)
	if err != nil {
		return problems.Fail(err)
	}

	return inertia.Location(next)
}
