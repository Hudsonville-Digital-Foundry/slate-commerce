package discounts

import (
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func Index(r *web.Request) *web.Response {
	found, err := model.Query[models.Discount]().WhereEq("store_id", store.Managed(r).ID).With("codes").OrderByDesc("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Discounts", inertia.Props{"discounts": found})
}

type form struct {
	Title           string     `json:"title"`
	Codes           []string   `json:"codes"`
	Kind            string     `json:"kind"`
	Value           int64      `json:"value"`
	MinimumSubtotal int64      `json:"minimum_subtotal"`
	UsageLimit      *int       `json:"usage_limit"`
	Active          bool       `json:"active"`
	StartsAt        *time.Time `json:"starts_at"`
	EndsAt          *time.Time `json:"ends_at"`
}

func (f *form) Rules() validation.Rules {
	highest := int64(1_000_000_000)
	if f.Kind == models.DiscountPercentage {
		highest = 10_000
	}

	return validation.For(f,
		rule.Field(&f.Title, rule.Max(255)),
		rule.Field(&f.Kind, rule.Required, rule.In(models.DiscountPercentage, models.DiscountFixedAmount, models.DiscountFreeShipping)),
		rule.Field(&f.Value, rule.Between(int64(0), highest)),
		rule.Field(&f.MinimumSubtotal, rule.Min(int64(0))),
		rule.Field(&f.UsageLimit, rule.Min(1)),
	)
}

func Store(r *web.Request) *web.Response { return save(r, models.Discount{}) }

func Update(r *web.Request) *web.Response {
	discount, err := model.FromRoute[models.Discount](r)
	if err != nil {
		return web.Fail(err)
	}

	return save(r, discount)
}

func save(r *web.Request, discount models.Discount) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	_, err = checkout.SaveDiscount(store.Managing(r), models.Discount{
		ID: discount.ID, Title: f.Title, Kind: f.Kind, Value: f.Value, MinimumSubtotal: f.MinimumSubtotal,
		UsageLimit: f.UsageLimit, Active: f.Active, StartsAt: f.StartsAt, EndsAt: f.EndsAt,
	}, f.Codes)

	return respond.Saved(r, err, "Discount saved.")
}

func Destroy(r *web.Request) *web.Response {
	discount, err := model.FromRoute[models.Discount](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &discount), "Discount deleted.")
}
