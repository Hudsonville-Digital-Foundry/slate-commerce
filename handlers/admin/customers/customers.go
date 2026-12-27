package customers

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
)

type filters struct {
	Search string `json:"search"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	type query = *model.Builder[models.Customer]

	found, err := model.Query[models.Customer]().With("addresses").
		When(f.Search != "", func(q query) query {
			return q.WhereGroup(func(q query) query {
				phone := models.PhoneDigits(f.Search)

				return q.WhereContains("email", f.Search).
					OrWhereRaw("(first_name || ' ' || last_name) ilike ?", "%"+f.Search+"%").
					OrWhereEq("id", models.CustomerNumber(f.Search)).
					OrWhereRaw(`? <> '' and strpos(regexp_replace(phone, '\D', '', 'g'), ?) > 0`, phone, phone)
			})
		}).
		OrderByRaw("id = ? desc", models.CustomerNumber(f.Search)).OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Customers/Index", inertia.Props{"customers": found, "filters": f})
}

func Show(r *web.Request) *web.Response {
	customer, err := model.Query[models.Customer]().With("addresses", "company").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	orders, err := model.Query[models.Order]().WhereRaw(access.From(r).Within(0)).WhereEq("customer_id", customer.ID).OrderByDesc("placed_at").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	reviews, err := model.Query[models.Review]().With("product").WhereEq("customer_id", customer.ID).OrderByDesc("reviewed_at").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	subscriptions, err := subscriptionsOf(r, customer)
	if err != nil {
		return web.Fail(err)
	}

	entries, err := model.Query[models.CreditEntry]().With("user").WhereEq("customer_id", customer.ID).
		OrderByDesc("happened_at").OrderByDesc("id").Limit(50).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	points, err := rewards.Balance(store.Managing(r), customer.ID)
	if err != nil {
		return web.Fail(err)
	}

	phones, err := texts.PhonesOf(r, customer)
	if err != nil {
		return web.Fail(err)
	}

	service, err := texts.Service(r)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{
		"customer": customer, "orders": orders, "reviews": reviews, "subscriptions": subscriptions, "credit": entries, "points": points,
		"phones": phones, "texting": service != nil,
	}

	if !access.From(r).Can(access.ViewOrders) {
		props["orders"] = nil
	}
	if !access.From(r).Can(access.ViewReviews) {
		props["reviews"] = []models.Review{}
	}

	return inertia.Render("Admin/Customers/Show", props)
}

type creditForm struct {
	// Key makes a repeated click count once.
	Key string `json:"key"`
	// Kind says whether the customer spent it in person, or staff corrected it.
	Kind   string `json:"kind"`
	Amount int64  `json:"amount"`
	Note   string `json:"note"`
}

func (f *creditForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Key, rule.Required, rule.Max(100)),
		rule.Field(&f.Kind, rule.Required, rule.In(models.CreditUsed, models.CreditAdjusted)),
		rule.Field(&f.Note, rule.Required.Message("Say what this is for."), rule.Max(255)),
	)
}

func StoreCredit(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[creditForm]()
	if err != nil {
		return web.Fail(err)
	}

	if f.Amount == 0 || max(f.Amount, -f.Amount) > mostCredit || f.Kind == models.CreditUsed && f.Amount > 0 {
		return web.Invalid("amount", "Enter an amount.")
	}

	err = credit.Add(r, credit.Entry{
		CustomerID: customer.ID, Amount: f.Amount, Kind: f.Kind, Note: f.Note, Key: "staff:" + f.Key, UserID: &models.CurrentUser(r).ID,
	})

	return respond.Saved(r, err, "Store credit changed.")
}

// mostCredit catches typing mistakes.
const mostCredit = 1_000_000_00

// subscription is whether a customer gets the marketing emails of a store.
type subscription struct {
	StoreID    int64  `json:"store_id"`
	Store      string `json:"store"`
	Subscribed bool   `json:"subscribed"`
	// Suppression is why this address gets none, or empty.
	Suppression string `json:"suppression"`
}

func subscriptionsOf(r *web.Request, customer models.Customer) ([]subscription, error) {
	stores, err := store.Theirs(r)
	if err != nil || customer.Email == nil {
		return []subscription{}, err
	}

	found := make([]subscription, len(stores))
	for i, s := range stores {
		ctx := store.With(r, s)
		found[i] = subscription{StoreID: s.ID, Store: s.Name}

		if found[i].Subscribed, err = marketing.Subscribed(ctx, *customer.Email); err != nil {
			return nil, err
		}
		if found[i].Suppression, err = marketing.Suppression(ctx, *customer.Email); err != nil {
			return nil, err
		}
	}

	return found, nil
}

type subscriptionForm struct {
	StoreID    int64 `json:"store_id"`
	Subscribed bool  `json:"subscribed"`
}

func (f *subscriptionForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.StoreID, rule.Required, rule.Exists("stores", "id")))
}

// UpdateSubscription is for customers who asked staff to add or remove them.
func UpdateSubscription(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[subscriptionForm]()
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Allow(access.From(r).InStore(f.StoreID)); err != nil {
		return web.Fail(err)
	}

	ctx, err := store.On(r, f.StoreID)
	if err != nil {
		return web.Fail(err)
	}

	if customer.Email == nil {
		return web.Invalid("subscribed", "This customer has no email address.")
	}

	if f.Subscribed {
		suppression, err := marketing.Suppression(ctx, *customer.Email)
		if err != nil {
			return web.Fail(err)
		}
		if suppression == models.SuppressedComplained {
			return web.Invalid("subscribed", "This customer marked an email as spam, so Slate doesn't write to them anymore.")
		}

		return respond.Saved(r, marketing.Subscribe(ctx, *customer.Email, marketing.SourceStaff, ""), "Customer subscribed.")
	}

	return respond.Saved(r, marketing.Unsubscribe(ctx, *customer.Email, marketing.SourceStaff), "Customer unsubscribed.")
}

type form struct {
	Note string `json:"note"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Note, rule.Max(5000)))
}

func Update(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Update(r, &customer, map[string]any{"note": f.Note}), "Customer saved.")
}
