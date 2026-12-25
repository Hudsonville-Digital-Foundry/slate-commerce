// Package segments holds the screen for groups of subscribers.
package segments

import (
	"context"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func Index(r *web.Request) *web.Response {
	ctx := store.Managing(r)

	found, err := model.Query[models.MarketingSegment]().WhereEq("store_id", store.Managed(r).ID).OrderBy("name").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	counts := map[int64]int64{}
	products := map[string]string{}
	for _, s := range found.Items() {
		if counts[s.ID], err = marketing.Count(ctx, s.Conditions.V); err != nil {
			return web.Fail(err)
		}

		for _, condition := range s.Conditions.V {
			if condition.Field == "product" {
				products[condition.Value] = ""
			}
		}
	}

	if err := nameProducts(r, products); err != nil {
		return web.Fail(err)
	}

	subscribers, err := marketing.Subscribers(ctx)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Marketing/Segments", inertia.Props{
		"segments": found, "counts": counts, "products": products, "subscribers": subscribers,
	})
}

func nameProducts(r *web.Request, products map[string]string) error {
	ids := []int64{}
	for id := range products {
		if number, err := strconv.ParseInt(id, 10, 64); err == nil {
			ids = append(ids, number)
		}
	}
	if len(ids) == 0 {
		return nil
	}

	found, err := model.Query[models.Product]().WhereIn("id", ids).Get(r)
	for _, product := range found {
		products[strconv.FormatInt(product.ID, 10)] = product.Title
	}

	return err
}

type form struct {
	Name       string             `json:"name"`
	Conditions []models.Condition `json:"conditions"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(200)))
}

func Store(r *web.Request) *web.Response {
	return save(r, store.Managing(r), models.MarketingSegment{})
}

func Update(r *web.Request) *web.Response {
	ctx, found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return save(r, ctx, found)
}

func save(r *web.Request, ctx context.Context, s models.MarketingSegment) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	s.Name, s.Conditions = f.Name, db.JSON[[]models.Condition]{V: f.Conditions}

	return respond.Saved(r, marketing.SaveSegment(ctx, s), "Segment saved.")
}

func Destroy(r *web.Request) *web.Response {
	ctx, found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, marketing.DeleteSegment(ctx, found), "Segment deleted.")
}

// StoreCount says how many people a form would reach.
func StoreCount(r *web.Request) *web.Response {
	f, err := r.Bind[form]()
	if err != nil {
		return web.Fail(err)
	}

	people, err := marketing.Count(store.Managing(r), f.Conditions)
	if err != nil {
		return problems.Fail(err)
	}

	return web.JSON(map[string]int64{"people": people})
}

// find returns a segment, and a context that is about its store.
func find(r *web.Request) (context.Context, models.MarketingSegment, error) {
	found, err := model.Query[models.MarketingSegment]().FromRouteBy(r, "segment", "id")
	if err != nil {
		return nil, found, err
	}

	ctx, err := store.On(r, found.StoreID)

	return ctx, found, err
}
