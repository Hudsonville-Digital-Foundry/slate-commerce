package discounts

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

func Index(r *web.Request) *web.Response {
	found, err := model.Query[models.Discount]().OrderByDesc("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Discounts", inertia.Props{"discounts": found})
}

type form struct {
	Code            string     `json:"code"`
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
		rule.Field(&f.Code, rule.Required, rule.Max(100)),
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

	values := db.Values{
		"code": checkout.NormalizeCode(f.Code), "kind": f.Kind, "value": f.Value, "minimum_subtotal": f.MinimumSubtotal,
		"usage_limit": f.UsageLimit, "active": f.Active, "starts_at": f.StartsAt, "ends_at": f.EndsAt,
	}

	if discount.ID == 0 {
		discount = models.Discount{
			Code: checkout.NormalizeCode(f.Code), Kind: f.Kind, Value: f.Value, MinimumSubtotal: f.MinimumSubtotal,
			UsageLimit: f.UsageLimit, Active: f.Active, StartsAt: f.StartsAt, EndsAt: f.EndsAt,
		}
		err = model.Create(r, &discount)
	} else {
		// Checkouts change the use count at any moment, so an edit must not write it...
		err = model.Update(r, &discount, values)
	}

	if db.IsUniqueViolation(err) {
		return web.Invalid("code", "Another discount already has this code.")
	}

	return respond.Saved(r, err, "Discount saved.")
}

func Destroy(r *web.Request) *web.Response {
	discount, err := model.FromRoute[models.Discount](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &discount), "Discount deleted.")
}
