package reviews

import (
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type filters struct {
	Search string `json:"search"`
	Status string `json:"status"`
	// ID finds one of them, or everything when it is 0.
	ID int64 `json:"id,omitzero"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	type query = *model.Builder[models.Review]

	found, err := model.Query[models.Review]().With("product", "customer").
		When(f.ID != 0, func(q query) query { return q.WhereEq("id", f.ID) }).
		When(f.Status != "", func(q query) query { return q.WhereEq("status", f.Status) }).
		When(f.Search != "", func(q query) query {
			return q.WhereGroup(func(q query) query {
				return q.WhereContains("title", f.Search).OrWhereRaw("strpos(lower(body), lower(?)) > 0", f.Search).
					OrWhereRaw("strpos(lower(name), lower(?)) > 0", f.Search).
					OrWhereRaw("product_id in (select id from products where strpos(lower(title), lower(?)) > 0)", f.Search)
			})
		}).
		// What waits for someone comes first...
		OrderByRaw("status <> 'pending'").OrderByDesc("reviewed_at").OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Reviews", inertia.Props{"reviews": found, "filters": f})
}

type form struct {
	Status string `json:"status"`
	Reply  string `json:"reply"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.Required, rule.In(models.ReviewPending, models.ReviewPublished, models.ReviewRejected)),
		rule.Field(&f.Reply, rule.Max(5000)),
	)
}

var saved = map[string]string{
	models.ReviewPending: "Review saved.", models.ReviewPublished: "Review published.", models.ReviewRejected: "Review rejected.",
}

func Update(r *web.Request) *web.Response {
	review, err := model.FromRoute[models.Review](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	message := saved[f.Status]
	if f.Status == review.Status {
		message = "Review saved."
	}

	return respond.Saved(r, model.Update(r, &review, db.Values{"status": f.Status, "reply": strings.TrimSpace(f.Reply)}), message)
}

func Destroy(r *web.Request) *web.Response {
	review, err := model.FromRoute[models.Review](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &review), "Review deleted.")
}
