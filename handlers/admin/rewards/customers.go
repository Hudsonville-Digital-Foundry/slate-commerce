package rewards

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type birthdayForm struct {
	Birthday string `json:"birthday"`
}

func (f *birthdayForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Birthday, rule.Max(5)))
}

func UpdateBirthday(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[birthdayForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, rewards.SetBirthday(store.Managing(r), &customer, f.Birthday), "Birthday saved.")
}

type referralForm struct {
	ReferrerID int64 `json:"referrer_id"`
}

func (f *referralForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ReferrerID, rule.Required.Message("Choose who brought them.")))
}

func StoreReferral(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[referralForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, rewards.Refer(store.Managing(r), customer.ID, f.ReferrerID), "Saved. Both get their points after the first order.")
}
