package repairs

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	settings "github.com/hudsonville-digital-foundry/slate-commerce/modules/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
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

	type query = *model.Builder[models.Repair]

	found, err := model.Query[models.Repair]().With("customer", "technician", "items", "payments").
		WhereRaw(access.From(r).Within(f.StoreID)).
		When(f.Status == "" && f.Search == "", func(q query) query {
			return q.WhereNotIn("status", []string{models.RepairPickedUp, models.RepairCanceled})
		}).
		WhereEqIf(f.Status != "" && f.Status != "all", "status", f.Status).
		When(f.Search != "", func(q query) query {
			return q.WhereGroup(func(q query) query {
				return q.WhereContains("number", f.Search).
					OrWhereRaw("strpos(lower(device || ' ' || serial), lower(?)) > 0", f.Search).
					OrWhereRaw("customer_id in (select id from customers where strpos(lower(first_name || ' ' || last_name || ' ' || coalesce(email, '') || ' ' || phone), lower(?)) > 0)", f.Search)
			})
		}).
		OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	supplied, err := repairs.Supplied(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Repairs/Index", inertia.Props{"repairs": found, "supplied": append([]int64{}, supplied...), "filters": f})
}

func Create(r *web.Request) *web.Response { return form(r, nil) }

func Show(r *web.Request) *web.Response {
	repair, err := model.Query[models.Repair]().With("customer", "user", "items", "payments", "events.user").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	slices.SortFunc(repair.Items, func(a, b models.RepairItem) int { return a.Position - b.Position })
	slices.SortFunc(repair.Payments, func(a, b models.RepairPayment) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(repair.Events, func(a, b models.RepairEvent) int { return cmp.Compare(b.ID, a.ID) })

	return form(r, &repair)
}

func form(r *web.Request, repair *models.Repair) *web.Response {
	usual, err := module.Load(r, settings.ID)
	if err != nil {
		return web.Fail(err)
	}

	locations, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	type person struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	staff, err := db.Select[person](r, "select id, name from users order by name")
	if err != nil {
		return web.Fail(err)
	}

	type used struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
	}

	ctx := store.Managing(r)
	url, supplies, guides := "", []repairs.Supply{}, []used{}
	if repair != nil {
		if ctx, err = store.On(r, repair.StoreID); err != nil {
			return web.Fail(err)
		}
		url = repairs.URL(ctx, *repair)

		found, err := repairs.Supplies(r, repair.ID)
		if err != nil {
			return web.Fail(err)
		}
		supplies = append(supplies, found...)

		helped, err := db.Select[used](r, `
			select g.id, v.title from repair_guide_uses u join repair_guides g on g.id = u.repair_guide_id
			join articles a on a.id = g.article_id join article_revisions v on v.id = a.current_revision_id
			where u.repair_id = ? order by g.id`, repair.ID)
		if err != nil {
			return web.Fail(err)
		}
		guides = append(guides, helped...)
	}

	wording, err := texts.RepairWording(ctx)
	if err != nil {
		return web.Fail(err)
	}

	included, err := store.PricesIncludeTax(store.Managing(r))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Repairs/Show", inertia.Props{
		"repair": repair, "url": url, "locations": locations, "staff": staff, "supplies": supplies, "guides": guides,
		"taxable":        map[string]bool{models.RepairPart: usual.On("tax_parts"), models.RepairLabor: usual.On("tax_labor")},
		"taxes_included": included, "texts": wording,
	})
}

type ticketForm struct {
	Key          string         `json:"key"`
	CustomerID   int64          `json:"customer_id"`
	LocationID   int64          `json:"location_id"`
	TechnicianID *int64         `json:"technician_id"`
	Device       string         `json:"device"`
	Serial       string         `json:"serial"`
	Belongings   string         `json:"belongings"`
	Problem      string         `json:"problem"`
	Note         string         `json:"note"`
	Findings     string         `json:"findings"`
	Guides       []int64        `json:"guides"`
	DueOn        string         `json:"due_on"`
	Deposit      int64          `json:"deposit"`
	Items        []repairs.Item `json:"items"`
	Notify       bool           `json:"notify"`
	TextPhone    string         `json:"text_phone"`
}

func (f *ticketForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Key, rule.Max(100)),
		rule.Field(&f.Device, rule.Required, rule.Max(255)),
		rule.Field(&f.Serial, rule.Max(255)),
		rule.Field(&f.Belongings, rule.Max(255)),
		rule.Field(&f.Problem, rule.Max(5000)),
		rule.Field(&f.Note, rule.Max(5000)),
		rule.Field(&f.Findings, rule.Max(5000)),
		rule.Field(&f.TextPhone, rule.Max(30)),
	)
}

// textsOn works out where a repair is texted about. The store of ctx may have
// switched that off since the customer agreed, or they may have sent STOP, so a
// number that was there before just stays.
func (f ticketForm) textsOn(ctx context.Context, before string) (phone string, agreed *models.TextAgreement, err error) {
	if phone = texts.ParsePhone(f.TextPhone); phone != "" && phone == before {
		return phone, nil, nil
	}

	wording, err := texts.RepairWording(ctx)
	if err != nil {
		return "", nil, err
	}

	agreed, err = texts.Agree(ctx, "text_phone", f.TextPhone, wording, texts.SourceStaff)
	if err != nil || agreed == nil {
		return "", nil, err
	}

	return agreed.Phone, agreed, nil
}

func (f ticketForm) ticket(r *web.Request) (repairs.Ticket, error) {
	t := repairs.Ticket{
		Key: f.Key, CustomerID: f.CustomerID, LocationID: f.LocationID, TechnicianID: f.TechnicianID, Device: f.Device, Serial: f.Serial,
		Belongings: f.Belongings, Problem: f.Problem, Note: f.Note, Findings: f.Findings, Guides: f.Guides, Deposit: f.Deposit, Items: f.Items, Notify: f.Notify,
		UserID: &models.CurrentUser(r).ID,
	}

	if f.DueOn != "" {
		// Noon is the same day everywhere that a store is likely to be...
		day, err := time.Parse(time.DateOnly, f.DueOn)
		if err != nil {
			return t, &repairs.Problem{Field: "due_on", Message: "Choose a day."}
		}
		t.DueAt = new(day.Add(12 * time.Hour))
	}

	return t, nil
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[ticketForm]()
	if err != nil {
		return web.Fail(err)
	}

	t, err := f.ticket(r)
	if err != nil {
		return problems.Fail(err)
	}

	if t.TextPhone, t.Texts, err = f.textsOn(store.Managing(r), ""); err != nil {
		return problems.Fail(err)
	}

	repair, err := repairs.Create(store.Managing(r), t)
	if err != nil {
		return problems.Fail(err)
	}

	return respond.Moved(r, nil, "/admin/repairs/"+strconv.FormatInt(repair.ID, 10), "Repair saved.")
}

func Update(r *web.Request) *web.Response {
	repair, err := model.FromRoute[models.Repair](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[ticketForm]()
	if err != nil {
		return web.Fail(err)
	}

	t, err := f.ticket(r)
	if err != nil {
		return problems.Fail(err)
	}

	ctx, err := store.On(r, repair.StoreID)
	if err != nil {
		return web.Fail(err)
	}
	if t.TextPhone, t.Texts, err = f.textsOn(ctx, repair.TextPhone); err != nil {
		return problems.Fail(err)
	}

	return respond.Saved(r, repairs.Update(r, repair.ID, t), "Repair saved.")
}

type statusForm struct {
	Status string `json:"status"`
	Notify bool   `json:"notify"`
}

func UpdateStatus(r *web.Request) *web.Response {
	repair, err := model.FromRoute[models.Repair](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Bind[statusForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, repairs.SetStatus(r, repair.ID, f.Status, f.Notify, &models.CurrentUser(r).ID), "Status changed.")
}

type noteForm struct {
	Body string `json:"body"`
}

func (f *noteForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.Required, rule.Max(5000)))
}

func StoreNote(r *web.Request) *web.Response {
	repair, err := model.FromRoute[models.Repair](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[noteForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, repairs.AddNote(r, repair.ID, f.Body, &models.CurrentUser(r).ID), "Note added.")
}

type paymentForm struct {
	Key    string `json:"key"`
	Method string `json:"method"`
	Amount int64  `json:"amount"`
	Note   string `json:"note"`
}

func (f *paymentForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Key, rule.Max(100)), rule.Field(&f.Note, rule.Max(255)))
}

func StorePayment(r *web.Request) *web.Response {
	repair, err := model.FromRoute[models.Repair](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[paymentForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if f.Amount < 0 && !access.From(r).Can(access.ManageRepairs) {
		return web.Invalid("amount", "Your role can't give money back. Ask someone who can.")
	}

	err = repairs.AddPayment(r, repair.ID, repairs.Payment{Method: f.Method, Amount: f.Amount, Note: f.Note, Key: f.Key, UserID: &user.ID})

	return respond.Saved(r, err, "Payment saved.")
}
