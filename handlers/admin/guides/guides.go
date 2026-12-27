// Package guides is where staff read and write how to repair things.
package guides

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/guides"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type filters struct {
	Search string `json:"search"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	found, err := model.Query[models.RepairGuide]().With("article.current_revision").
		WhereRaw(`repair_guides.article_id in (
			select a.id from articles a join article_revisions v on v.id = a.current_revision_id
			where strpos(lower(repair_guides.device || ' ' || repair_guides.fault || ' ' || repair_guides.note || ' ' || v.title || ' ' ||
				regexp_replace(v.body, '<[^>]*>', '', 'g')), lower(?)) > 0)`, strings.TrimSpace(f.Search)).
		OrderBy("device").OrderByDesc("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Guides/Index", inertia.Props{"guides": found, "filters": f})
}

func find(r *web.Request) (models.RepairGuide, error) {
	guide, err := model.Query[models.RepairGuide]().With("article.current_revision.user", "parts.variant.product", "parts.variant.levels").FromRoute(r)
	slices.SortFunc(guide.Parts, func(a, b models.RepairGuidePart) int { return cmp.Compare(a.Position, b.Position) })

	return guide, err
}

func Show(r *web.Request) *web.Response {
	guide, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	history, err := articles.History(r, guide.ArticleID)
	if err != nil {
		return web.Fail(err)
	}

	pictures, err := articles.Pictures(r, history...)
	if err != nil {
		return web.Fail(err)
	}
	guide.Article.CurrentRevision.Body = articles.Render(r, guide.Article.CurrentRevision.Body, pictures)
	for i := range history {
		history[i].Body = articles.Render(r, history[i].Body, pictures)
	}

	lessons, err := db.Select[guides.Lesson](r, `
		select id, number, device, problem, findings from repairs
		where id in (select repair_id from repair_guide_uses where repair_guide_id = ?) and `+access.From(r).Within(0)+`
		order by id desc limit 50`, guide.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Guides/Show", inertia.Props{
		"guide": guide, "history": history, "repairs": append([]guides.Lesson{}, lessons...),
		"website": map[string]any{
			"article_id": guide.ArticleID, "public": guide.Article.Live(date.Now(r)),
			"scheduled": guide.Article.PublishedRevisionID != nil && !guide.Article.Live(date.Now(r)), "changed": guide.Article.Changed(),
		},
	})
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("Admin/Guides/Edit", inertia.Props{"guide": nil})
}

func Edit(r *web.Request) *web.Response {
	guide, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	*guide.Article.CurrentRevision, err = articles.Editable(r, *guide.Article.CurrentRevision)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Guides/Edit", inertia.Props{"guide": guide})
}

type guideForm struct{ guides.Guide }

func (f *guideForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Device, rule.Max(255)),
		rule.Field(&f.Fault, rule.Max(255)),
		rule.Field(&f.LaborTitle, rule.Max(200)),
		rule.Field(&f.Note, rule.Max(5000)),
	)
}

func Store(r *web.Request) *web.Response { return save(r, models.RepairGuide{}) }

func Update(r *web.Request) *web.Response {
	guide, err := model.FromRoute[models.RepairGuide](r)
	if err != nil {
		return web.Fail(err)
	}

	return save(r, guide)
}

func save(r *web.Request, guide models.RepairGuide) *web.Response {
	f, err := r.Validate[guideForm]()
	if err != nil {
		return web.Fail(err)
	}

	if err := guides.Save(r, &guide, f.Guide); err != nil {
		return problems.Fail(err)
	}

	return respond.Moved(r, nil, "/admin/guides/"+strconv.FormatInt(guide.ID, 10), "Guide saved.")
}

func Destroy(r *web.Request) *web.Response {
	guide, err := model.FromRoute[models.RepairGuide](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, guides.Delete(r, guide), "/admin/guides", "Guide deleted.")
}

type subject struct {
	Device  string `json:"device"`
	Problem string `json:"problem"`
	// Repair is the one that someone looks at.
	Repair int64 `json:"repair"`
}

// IndexMatches finds what helps with a repair while staff write it down.
func IndexMatches(r *web.Request) *web.Response {
	s, err := r.Query[subject]()
	if err != nil {
		return web.Fail(err)
	}

	found, err := guides.Match(r, s.Device, s.Problem)
	if err != nil {
		return web.Fail(err)
	}

	lessons, err := guides.Lessons(r, s.Device, s.Problem, s.Repair)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"guides": append([]models.RepairGuide{}, found...), "lessons": lessons})
}
