// Package companies holds the business accounts that wholesale customers buy
// for.
package companies

import (
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/wholesale"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type filters struct {
	Search string `json:"search"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	found, err := model.Query[models.Company]().With("price_list", "customers").
		WhereContainsIf(f.Search != "", "name", f.Search).
		OrderBy("name").OrderBy("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	lists, err := priceLists(r)
	if err != nil {
		return web.Fail(err)
	}

	waiting, err := model.Query[models.CompanyApplication]().WhereRaw(access.From(r).Within(0)).WhereEq("status", models.ApplicationPending).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Wholesale/Accounts", inertia.Props{"companies": found, "price_lists": lists, "waiting": waiting, "filters": f})
}

func priceLists(r *web.Request) ([]models.PriceList, error) {
	return model.Query[models.PriceList]().OrderBy("name").OrderBy("id").Get(r)
}

func Show(r *web.Request) *web.Response {
	company, err := model.Query[models.Company]().With("customers").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	orders, err := model.Query[models.Order]().WhereRaw(access.From(r).Within(0)).WhereEq("company_id", company.ID).OrderByDesc("placed_at").OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	lists, err := priceLists(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Wholesale/Account", inertia.Props{"company": company, "orders": orders, "price_lists": lists})
}

type form struct {
	Name           string `json:"name"`
	PriceListID    *int64 `json:"price_list_id"`
	TaxExempt      bool   `json:"tax_exempt"`
	TaxCertificate string `json:"tax_certificate"`
	PaymentDays    int    `json:"payment_days"`
	Note           string `json:"note"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.PriceListID, model.Exists[models.PriceList]("id")),
		rule.Field(&f.TaxCertificate, rule.Max(255)),
		rule.Field(&f.PaymentDays, rule.Between(0, wholesale.MaxPaymentDays)),
		rule.Field(&f.Note, rule.Max(5000)),
	)
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	company := models.Company{
		Name: f.Name, PriceListID: f.PriceListID, TaxExempt: f.TaxExempt, TaxCertificate: f.TaxCertificate,
		PaymentDays: f.PaymentDays, Note: f.Note,
	}
	if err := model.Create(r, &company); err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, nil, "/admin/wholesale/accounts/"+strconv.FormatInt(company.ID, 10), "Business account added. Now add the people who buy for it.")
}

func Update(r *web.Request) *web.Response {
	company, err := model.FromRoute[models.Company](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Update(r, &company, db.Values{
		"name": f.Name, "price_list_id": f.PriceListID, "tax_exempt": f.TaxExempt, "tax_certificate": f.TaxCertificate,
		"payment_days": f.PaymentDays, "note": f.Note,
	}), "Business account saved.")
}

func Destroy(r *web.Request) *web.Response {
	company, err := model.FromRoute[models.Company](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, wholesale.DeleteCompany(r, company), "/admin/wholesale", "Business account deleted.")
}

// StorePriceList gives the account prices of its own.
func StorePriceList(r *web.Request) *web.Response {
	company, err := model.FromRoute[models.Company](r)
	if err != nil {
		return web.Fail(err)
	}

	list, err := wholesale.OwnList(r, company.ID)

	return respond.Moved(r, err, "/admin/wholesale/price-lists/"+strconv.FormatInt(list.ID, 10), company.Name+" has its own price list now. Change what is different for them.")
}

type personForm struct {
	Email     string `json:"email"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

func (f *personForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.FirstName, rule.Max(100)),
		rule.Field(&f.LastName, rule.Max(100)),
	)
}

func StorePerson(r *web.Request) *web.Response {
	company, err := model.FromRoute[models.Company](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[personForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, wholesale.AddPerson(r, company, f.Email, f.FirstName, f.LastName), "Person added.")
}

// DestroyPerson takes someone off the account. They stay a customer.
func DestroyPerson(r *web.Request) *web.Response {
	company, err := model.FromRoute[models.Company](r)
	if err != nil {
		return web.Fail(err)
	}

	customer, err := model.Query[models.Customer]().WhereEq("company_id", company.ID).FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Update(r, &customer, db.Values{"company_id": nil}), "Person removed.")
}
