package orders

import (
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/lots"
	adminlots "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/forms"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/regions"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type buyerSearch struct {
	Search   string `json:"search"`
	Customer int64  `json:"customer"`
	// Lot is the lot of singles that the order is for, or 0.
	Lot int64 `json:"lot"`
}

// Create is where staff enter an order for a customer. They choose the customer
// first, because the prices depend on them.
func Create(r *web.Request) *web.Response {
	f, err := r.Query[buyerSearch]()
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{"search": f.Search, "customers": []models.Customer{}, "regions": regions.ByCountry}

	if f.Lot != 0 {
		if err := auth.Allow(access.From(r).Can(access.ManageSingles, access.ViewCosts)); err != nil {
			return web.Fail(err)
		}

		if err := adminlots.MayUse(r, f.Lot); err != nil {
			return web.Fail(err)
		}

		lot, err := lots.Open(r, f.Lot)
		if err != nil {
			return problems.Fail(err)
		}

		totals, err := lots.TotalsOf(r, []models.Lot{lot})
		if err != nil {
			return web.Fail(err)
		}

		props["lot"], props["lot_totals"] = lot, totals[lot.ID]
	}

	if f.Customer != 0 {
		customer, err := model.Query[models.Customer]().With("company", "addresses").Find(r, f.Customer)
		if err != nil {
			return web.Fail(err)
		}

		props["customer"] = customer

		return inertia.Render("Admin/Orders/Create", props)
	}

	type query = *model.Builder[models.Customer]

	// Those who buy for a business come first...
	props["customers"], err = model.Query[models.Customer]().With("company").WhereNotNull("email").
		When(f.Search != "", func(q query) query {
			return q.WhereGroup(func(q query) query {
				return q.WhereContains("email", f.Search).
					OrWhereRaw("(first_name || ' ' || last_name) ilike ?", "%"+f.Search+"%").
					OrWhereRaw("company_id in (select id from companies where name ilike ?)", "%"+f.Search+"%")
			})
		}).
		OrderByRaw("company_id is null").OrderByDesc("id").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Orders/Create", props)
}

// variantChoice is something that staff can put on an order.
type variantChoice struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Variant   string `json:"variant"`
	SKU       string `json:"sku"`
	Available *int64 `json:"available"`
	// MadeToOrder says that more can be ordered than there are.
	MadeToOrder bool `json:"made_to_order"`
}

// IndexVariants finds what can be ordered. Staff can also sell what isn't in the
// shop, such as a draft for one customer.
func IndexVariants(r *web.Request) *web.Response {
	f, err := r.Query[buyerSearch]()
	if err != nil {
		return web.Fail(err)
	}

	// What the store sells comes first...
	chosen := store.Managed(r).ID

	found, err := db.Select[variantChoice](r, `
		select v.id, p.title, case when p.options = '[]'::jsonb then '' else v.title end as variant, v.sku,
			case when v.track_inventory then greatest(coalesce((
				select sum(l.on_hand - l.committed) from stock_levels l where l.variant_id = v.id
			), 0), 0)::bigint end as available, v.made_to_order
		from variants v join products p on p.id = v.product_id
		where v.deleted_at is null and p.deleted_at is null and p.status <> 'archived'
			and (strpos(lower(p.title || ' ' || v.title), lower(?)) > 0 or lower(v.sku) = lower(?))
		order by `+models.SoldInSQL("p.id")+` desc, p.title, p.id, v.position, v.id limit 30`, f.Search, f.Search, chosen, chosen)
	if err != nil {
		return web.Fail(err)
	}

	if found == nil {
		found = []variantChoice{}
	}

	return web.JSON(found)
}

type entryLine struct {
	VariantID int64 `json:"variant_id"`
	Quantity  int64 `json:"quantity"`
	// UnitPrice is null for the customer's own price.
	UnitPrice *int64 `json:"unit_price"`
}

// Entered is what staff fill in before the address. It is exported so that
// forms can embed it.
type Entered struct {
	CustomerID    int64       `json:"customer_id"`
	Lines         []entryLine `json:"lines"`
	ShippingTotal int64       `json:"shipping_total"`
}

func (e Entered) describe(address models.Address) checkout.Entry {
	described := checkout.Entry{CustomerID: e.CustomerID, ShippingTotal: e.ShippingTotal, Address: address}
	for _, line := range e.Lines {
		described.Lines = append(described.Lines, checkout.EntryLine(line))
	}

	return described
}

type quoteForm struct {
	Entered
	// Address may be half filled in.
	Address models.Address `json:"address"`
}

// StoreQuote says what the order comes to so far.
func StoreQuote(r *web.Request) *web.Response {
	f, err := r.Bind[quoteForm]()
	if err != nil {
		return web.Fail(err)
	}

	quote, err := checkout.PriceEntry(store.Managing(r), f.describe(forms.Address{Address: f.Address}.Tidy()))
	if err != nil {
		return problems.Fail(err)
	}

	return web.JSON(quote)
}

type orderForm struct {
	Entered
	Address  forms.Address `json:"address"`
	PONumber string        `json:"po_number"`
	Note     string        `json:"note"`
}

func (f *orderForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.PONumber, rule.Max(100)), rule.Field(&f.Note, rule.Max(5000)))
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[orderForm]()
	if err != nil {
		return web.Fail(err)
	}

	order := f.describe(f.Address.Tidy())
	order.PONumber, order.Note, order.UserID = f.PONumber, f.Note, models.CurrentUser(r).ID

	placed, err := checkout.Enter(store.Managing(r), order)

	return respond.Moved(r, err, "/admin/orders/"+strconv.FormatInt(placed.ID, 10), "Order "+placed.Number+" is placed. "+store.Managed(r).Name+" emails the customer about it.")
}

type paymentForm struct {
	Method string `json:"method"`
	Note   string `json:"note"`
}

func (f *paymentForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Method, rule.Required, rule.In(models.ManualPayments...)),
		rule.Field(&f.Note, rule.Max(255)),
	)
}

// StorePayment records money that came in outside of Slate.
func StorePayment(r *web.Request) *web.Response {
	order, err := model.FromRoute[models.Order](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[paymentForm]()
	if err != nil {
		return web.Fail(err)
	}

	err = checkout.Receive(r, order, checkout.Received{Method: f.Method, Note: f.Note, UserID: models.CurrentUser(r).ID})

	return respond.Saved(r, err, "Marked as paid. The customer gets an email.")
}

// StoreReminder asks the customer for the money again.
func StoreReminder(r *web.Request) *web.Response {
	order, err := model.FromRoute[models.Order](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, checkout.Remind(r, order), "Reminder sent to "+order.Email+".")
}
