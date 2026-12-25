package rewards

import (
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type levelForm struct {
	Name            string `json:"name"`
	Spend           int64  `json:"spend"`
	MultiplierMilli int64  `json:"multiplier_milli"`
}

func (f *levelForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Spend, rule.Between(int64(0), int64(1_000_000_000_00))),
		rule.Field(&f.MultiplierMilli, rule.Between(int64(1000), int64(100_000)).Message("Enter a number from 1 to 100.")),
	)
}

func StoreLevel(r *web.Request) *web.Response {
	return saveLevel(r, models.RewardLevel{StoreID: store.Managed(r).ID})
}

func UpdateLevel(r *web.Request) *web.Response {
	level, err := findLevel(r)
	if err != nil {
		return web.Fail(err)
	}

	return saveLevel(r, level)
}

func saveLevel(r *web.Request, level models.RewardLevel) *web.Response {
	f, err := r.Validate[levelForm]()
	if err != nil {
		return web.Fail(err)
	}

	level.Name, level.Spend, level.MultiplierMilli = strings.TrimSpace(f.Name), f.Spend, f.MultiplierMilli

	return respond.Saved(r, models.Save(r, level.ID, &level), "Level saved.")
}

func DestroyLevel(r *web.Request) *web.Response {
	level, err := findLevel(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &level), "Level deleted. Customers keep the points they earned with it.")
}

func findLevel(r *web.Request) (models.RewardLevel, error) {
	return model.Query[models.RewardLevel]().WhereEq("store_id", store.Managed(r).ID).FromRouteBy(r, "level", "id")
}
