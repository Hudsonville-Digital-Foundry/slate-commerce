package consignment

import (
	"slices"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/consignment"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	settings "github.com/hudsonville-digital-foundry/slate-commerce/modules/consignment"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type filters struct {
	Search  string `json:"search"`
	StoreID int64  `json:"store_id"`
	State   string `json:"state"`
}

const itemsLeft = "id in (select consignment_id from consignment_items where quantity > sold_quantity + returned_quantity)"

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	type query = *model.Builder[models.Consignment]
	now := date.Now(r)

	found, err := model.Query[models.Consignment]().With("customer", "items").
		WhereRaw(access.From(r).Within(f.StoreID)).
		When(f.State == "selling", func(q query) query { return q.WhereRaw(itemsLeft) }).
		When(f.State == "ended", func(q query) query { return q.WhereRaw(itemsLeft).WhereLt("ends_at", now) }).
		When(f.State == "finished", func(q query) query { return q.WhereRaw("not " + itemsLeft) }).
		When(f.Search != "", func(q query) query {
			return q.WhereGroup(func(q query) query {
				return q.WhereContains("number", f.Search).
					OrWhereRaw("customer_id in (select id from customers where strpos(lower(first_name || ' ' || last_name || ' ' || coalesce(email, '')), lower(?)) > 0)", f.Search).
					OrWhereRaw("id in (select consignment_id from consignment_items where strpos(lower(title), lower(?)) > 0)", f.Search)
			})
		}).
		OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	ended, err := model.Query[models.Consignment]().WhereRaw(access.From(r).Within(0)).WhereRaw(itemsLeft).WhereLt("ends_at", now).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Consignments/Index", inertia.Props{"consignments": found, "filters": f, "ended": ended})
}

func Create(r *web.Request) *web.Response { return form(r, nil) }

func Show(r *web.Request) *web.Response {
	agreement, err := model.Query[models.Consignment]().With("customer", "location", "user", "items.variant.product").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	slices.SortFunc(agreement.Items, func(a, b models.ConsignmentItem) int { return a.Position - b.Position })

	return form(r, &agreement)
}

func form(r *web.Request, agreement *models.Consignment) *web.Response {
	usual, err := module.Load(r, settings.ID)
	if err != nil {
		return web.Fail(err)
	}

	locations, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	saleDays, _ := strconv.Atoi(usual["sale_days"])
	waitingDays, _ := strconv.Atoi(usual["waiting_days"])

	return inertia.Render("Admin/Consignments/Show", inertia.Props{
		"consignment": agreement, "locations": locations, "share_ppm": usual.PPM("owner_percent"), "waiting_days": waitingDays,
		"ends_on": date.Now(r).AddDate(0, 0, saleDays).Format(time.DateOnly),
	})
}

// Terms are the parts of the form that can change later.
type Terms struct {
	WaitingDays int64 `json:"waiting_days"`
	// EndsOn is a day, such as 2027-03-24.
	EndsOn string `json:"ends_on"`
	Note   string `json:"note"`
}

// endsAt is the end of the last day.
func (t Terms) endsAt() (time.Time, error) {
	day, err := time.Parse(time.DateOnly, t.EndsOn)
	if err != nil {
		return day, &consignment.Problem{Field: "ends_on", Message: "Choose the last day."}
	}

	return day.Add(24*time.Hour - time.Second), nil
}

type agreementForm struct {
	Key        string             `json:"key"`
	CustomerID int64              `json:"customer_id"`
	LocationID int64              `json:"location_id"`
	Items      []consignment.Item `json:"items"`
	Terms
}

func (f *agreementForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Key, rule.Max(100)), rule.Field(&f.Note, rule.Max(5000)))
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[agreementForm]()
	if err != nil {
		return web.Fail(err)
	}

	endsAt, err := f.endsAt()
	if err != nil {
		return problems.Fail(err)
	}

	agreement, err := consignment.Create(store.Managing(r), consignment.Agreement{
		Key: f.Key, CustomerID: f.CustomerID, LocationID: f.LocationID, WaitingDays: f.WaitingDays, EndsAt: endsAt, Note: f.Note,
		Items: f.Items, UserID: &models.CurrentUser(r).ID,
	})
	if err != nil {
		return problems.Fail(err)
	}

	return respond.Moved(r, nil, "/admin/consignments/"+strconv.FormatInt(agreement.ID, 10),
		"Agreement saved. The items are in stock as drafts until you publish them.")
}

type termsForm struct{ Terms }

func (f *termsForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Note, rule.Max(5000)))
}

func Update(r *web.Request) *web.Response {
	agreement, err := model.FromRoute[models.Consignment](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[termsForm]()
	if err != nil {
		return web.Fail(err)
	}

	endsAt, err := f.endsAt()
	if err != nil {
		return problems.Fail(err)
	}

	err = consignment.Update(r, agreement, consignment.Terms{WaitingDays: f.WaitingDays, EndsAt: endsAt, Note: f.Note})

	return respond.Saved(r, err, "Agreement saved.")
}

type itemForm struct {
	SharePPM int64 `json:"share_ppm"`
}

func UpdateItem(r *web.Request) *web.Response {
	return changeItem(r, "The owner's part is saved.", func(item models.ConsignmentItem) error {
		f, err := r.Bind[itemForm]()
		if err != nil {
			return err
		}

		return consignment.SetShare(r, item.ID, f.SharePPM)
	})
}

type changeForm struct {
	Key      string `json:"key"`
	Quantity int64  `json:"quantity"`
	Price    int64  `json:"price"`
}

func (f *changeForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Key, rule.Max(100)))
}

func (f changeForm) change(r *web.Request, item models.ConsignmentItem) consignment.Change {
	return consignment.Change{ItemID: item.ID, Quantity: f.Quantity, Price: f.Price, Key: f.Key, UserID: &models.CurrentUser(r).ID}
}

func StoreReturn(r *web.Request) *web.Response {
	return changeItem(r, "Given back to the owner.", func(item models.ConsignmentItem) error {
		f, err := r.Validate[changeForm]()
		if err != nil {
			return err
		}

		return consignment.GiveBack(r, f.change(r, item))
	})
}

func StoreSale(r *web.Request) *web.Response {
	return changeItem(r, "Sale saved.", func(item models.ConsignmentItem) error {
		f, err := r.Validate[changeForm]()
		if err != nil {
			return err
		}

		return consignment.Sell(r, f.change(r, item))
	})
}

func changeItem(r *web.Request, message string, change func(models.ConsignmentItem) error) *web.Response {
	item, err := model.Query[models.ConsignmentItem]().FromRouteBy(r, "item", "id")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, change(item), message)
}
