// Package applications holds the businesses that ask for an account.
package applications

import (
	"context"
	"strconv"
	"strings"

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
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const path = "/admin/wholesale/applications"

type filters struct {
	Search  string `json:"search"`
	Status  string `json:"status"`
	StoreID int64  `json:"store_id"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	type query = *model.Builder[models.CompanyApplication]

	found, err := model.Query[models.CompanyApplication]().
		WhereRaw(access.From(r).Within(f.StoreID)).
		When(f.Status != "", func(q query) query { return q.WhereEq("status", f.Status) }).
		When(f.Search != "", func(q query) query {
			return q.WhereGroup(func(q query) query {
				return q.WhereContains("name", f.Search).OrWhereRaw("strpos(email, lower(?)) > 0", f.Search)
			})
		}).
		// What waits for someone comes first...
		OrderByRaw("status <> 'pending'").OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	settings, lists, err := choices(store.Managing(r))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Wholesale/Applications", inertia.Props{
		"applications": found, "filters": f, "settings": settings, "price_lists": lists,
	})
}

func choices(ctx context.Context) (models.WholesaleSettings, []models.PriceList, error) {
	settings, err := wholesale.LoadSettings(ctx)
	if err != nil {
		return settings, nil, err
	}

	lists, err := model.Query[models.PriceList]().OrderBy("name").OrderBy("id").Get(ctx)

	return settings, lists, err
}

func Show(r *web.Request) *web.Response {
	application, err := model.Query[models.CompanyApplication]().With("company", "user").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	ctx, err := store.On(r, application.StoreID)
	if err != nil {
		return web.Fail(err)
	}

	settings, lists, err := choices(ctx)
	if err != nil {
		return web.Fail(err)
	}

	known, err := model.Query[models.Customer]().With("company").WhereEq("email", application.Email).First(r)
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}

	props := inertia.Props{"application": application, "price_lists": lists, "price_list_id": settings.PriceListID}
	if err == nil {
		props["customer"] = known
	}

	return inertia.Render("Admin/Wholesale/Application", props)
}

type approvalForm struct {
	Name           string `json:"name"`
	PriceListID    *int64 `json:"price_list_id"`
	TaxExempt      bool   `json:"tax_exempt"`
	TaxCertificate string `json:"tax_certificate"`
	PaymentDays    int    `json:"payment_days"`
	Reply          string `json:"reply"`
}

func (f *approvalForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.PriceListID, model.Exists[models.PriceList]("id")),
		rule.Field(&f.TaxCertificate, rule.Max(255)),
		rule.Field(&f.PaymentDays, rule.Between(0, wholesale.MaxPaymentDays)),
		rule.Field(&f.Reply, rule.Max(5000)),
	)
}

func StoreApproval(r *web.Request) *web.Response {
	application, err := model.FromRoute[models.CompanyApplication](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[approvalForm]()
	if err != nil {
		return web.Fail(err)
	}

	company, err := wholesale.Approve(r, application.ID, models.CurrentUser(r).ID, models.Company{
		Name: f.Name, PriceListID: f.PriceListID, TaxExempt: f.TaxExempt, TaxCertificate: f.TaxCertificate, PaymentDays: f.PaymentDays,
	}, strings.TrimSpace(f.Reply))

	return respond.Moved(r, err, "/admin/wholesale/accounts/"+strconv.FormatInt(company.ID, 10), "Approved. We're telling "+application.Email+" that the account is ready.")
}

type rejectionForm struct {
	Reply string `json:"reply"`
	Tell  bool   `json:"tell"`
}

func (f *rejectionForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Reply, rule.Max(5000)))
}

func StoreRejection(r *web.Request) *web.Response {
	application, err := model.FromRoute[models.CompanyApplication](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[rejectionForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, wholesale.Decline(r, application.ID, models.CurrentUser(r).ID, strings.TrimSpace(f.Reply), f.Tell), "Application declined.")
}

func Destroy(r *web.Request) *web.Response {
	application, err := model.FromRoute[models.CompanyApplication](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, model.Delete(r, &application), path, "Application deleted.")
}

type settingsForm struct {
	TakesApplications bool   `json:"takes_applications"`
	Introduction      string `json:"introduction"`
	NotifyEmail       string `json:"notify_email"`
	PriceListID       *int64 `json:"price_list_id"`
}

func (f *settingsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Introduction, rule.Max(2000)),
		rule.Field(&f.NotifyEmail, rule.Email, rule.Max(255)),
		rule.Field(&f.PriceListID, model.Exists[models.PriceList]("id")),
	)
}

func UpdateSettings(r *web.Request) *web.Response {
	f, err := r.Validate[settingsForm]()
	if err != nil {
		return web.Fail(err)
	}

	_, _, err = model.UpdateOrCreate[models.WholesaleSettings](r, db.Values{"store_id": store.Managed(r).ID}, db.Values{
		"takes_applications": f.TakesApplications, "introduction": strings.TrimSpace(f.Introduction),
		"notify_email": f.NotifyEmail, "price_list_id": f.PriceListID,
	})

	return respond.Saved(r, err, "Settings saved.")
}
