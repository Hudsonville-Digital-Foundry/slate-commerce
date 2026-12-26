package consignment

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/consignment"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// owner is a customer that the store owes money, or who owes it some.
type owner struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	consignment.Balance
}

func IndexOwners(r *web.Request) *web.Response {
	owners, err := db.Select[owner](r, `
		select c.id, trim(c.first_name || ' ' || c.last_name) as name, coalesce(c.email, '') as email, sum(e.amount)::bigint as owed,
			greatest(coalesce(sum(e.amount) filter (where e.payable_at <= ?), 0), 0)::bigint as payable
		from consignment_entries e join customers c on c.id = e.customer_id
		group by c.id having sum(e.amount) <> 0 order by payable desc, owed desc, c.id limit 500`, date.Now(r))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Consignments/Owners", inertia.Props{"owners": append([]owner{}, owners...)})
}

func ShowOwner(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	balance, err := consignment.BalanceOf(r, customer.ID)
	if err != nil {
		return web.Fail(err)
	}

	entries, err := model.Query[models.ConsignmentEntry]().WhereEq("customer_id", customer.ID).With("user").OrderByDesc("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	agreements, err := model.Query[models.Consignment]().WhereRaw(access.From(r).Within(0)).WhereEq("customer_id", customer.ID).With("items").OrderByDesc("id").Limit(50).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Consignments/Owner", inertia.Props{
		"customer": customer, "balance": balance, "entries": entries, "consignments": append([]models.Consignment{}, agreements...),
	})
}

type payoutForm struct {
	Key    string `json:"key"`
	Method string `json:"method"`
	Amount int64  `json:"amount"`
	Note   string `json:"note"`
}

func (f *payoutForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Key, rule.Max(100)), rule.Field(&f.Note, rule.Max(255)))
}

func StorePayout(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[payoutForm]()
	if err != nil {
		return web.Fail(err)
	}

	err = consignment.Pay(store.Managing(r), consignment.Payout{
		Key: f.Key, CustomerID: customer.ID, Method: f.Method, Amount: f.Amount, Note: f.Note, UserID: &models.CurrentUser(r).ID,
	})

	return respond.Saved(r, err, "Payout saved.")
}

type correctionForm struct {
	Key    string `json:"key"`
	Amount int64  `json:"amount"`
	Note   string `json:"note"`
}

func (f *correctionForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Key, rule.Max(100)), rule.Field(&f.Note, rule.Required, rule.Max(255)))
}

func StoreCorrection(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[correctionForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, consignment.Correct(store.Managing(r), customer.ID, f.Amount, f.Note, f.Key, &models.CurrentUser(r).ID), "Correction saved.")
}
