// Package articles holds the screens for the pages and posts of a store's
// website.
package articles

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	listPath = "/admin/website"

	draft     = "draft"
	scheduled = "scheduled"
	published = "published"
)

func path(article models.Article) string {
	return listPath + "/articles/" + strconv.FormatInt(article.ID, 10)
}

type filters struct {
	Kind   string `json:"kind"`
	Search string `json:"search"`
}

func (f *filters) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Kind, rule.In(models.ArticlePost, models.ArticlePage)))
}

type summary struct {
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Author      string     `json:"author"`
	Handle      string     `json:"handle"`
	Status      string     `json:"status"`
	Changed     bool       `json:"changed"`
	PublishedAt *time.Time `json:"published_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Index lists posts or pages, with drafts and what was changed last on top.
func Index(r *web.Request) *web.Response {
	f := filters{Kind: models.ArticlePost}
	if err := r.QueryInto(&f); err != nil {
		return web.Fail(err)
	}

	query := model.Query[models.Article]().WhereEq("store_id", store.Managed(r).ID).WhereEq("kind", f.Kind).With("current_revision")
	if f.Search != "" {
		query = query.WhereRaw(
			"current_revision_id in (select id from article_revisions where strpos(lower(title), lower(?)) > 0)", f.Search,
		)
	}

	found, err := query.OrderByRaw("published_at desc nulls first").OrderByDesc("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Website/Index", inertia.Props{
		"articles": found.Map(func(a models.Article) summary { return summarize(r, a) }), "filters": f,
	})
}

func summarize(r *web.Request, a models.Article) summary {
	s := summary{ID: a.ID, Status: statusOf(r, a), Changed: a.Changed(), PublishedAt: a.PublishedAt, UpdatedAt: a.UpdatedAt}
	if a.Handle != nil {
		s.Handle = *a.Handle
	}
	if a.CurrentRevision != nil {
		s.Title, s.Author = a.CurrentRevision.Title, a.CurrentRevision.Author
	}

	return s
}

func statusOf(r *web.Request, a models.Article) string {
	switch {
	case a.PublishedRevisionID == nil:
		return draft
	case a.Live(date.Now(r)):
		return published
	default:
		return scheduled
	}
}

// article is what the form has.
type article struct {
	ID          int64      `json:"id"`
	Kind        string     `json:"kind"`
	Handle      string     `json:"handle"`
	Status      string     `json:"status"`
	Changed     bool       `json:"changed"`
	PublishedAt *time.Time `json:"published_at"`
	articles.Text
}

func Create(r *web.Request) *web.Response {
	f := filters{Kind: models.ArticlePost}
	if err := r.QueryInto(&f); err != nil {
		return web.Fail(err)
	}

	fresh := article{Kind: f.Kind, Status: draft, Text: articles.Text{Tags: []string{}}}
	if user := models.CurrentUser(r); f.Kind == models.ArticlePost && user != nil {
		fresh.Author = user.Name
	}

	return inertia.Render("Admin/Website/Article", inertia.Props{"article": fresh, "address": store.Managed(r).SiteURL})
}

func Show(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	current, err := articles.Current(r, found)
	if err != nil {
		return web.Fail(err)
	}

	if current, err = articles.Editable(r, current); err != nil {
		return web.Fail(err)
	}

	shown := article{
		ID: found.ID, Kind: found.Kind, Status: statusOf(r, found), Changed: found.Changed(), PublishedAt: found.PublishedAt,
		Text: articles.Text{
			Title: current.Title, Body: current.Body, Summary: current.Summary, Author: current.Author, Tags: current.Tags.V,
			ImageURL: current.ImageURL, ImageAlt: current.ImageAlt, SEOTitle: current.SEOTitle, SEODescription: current.SEODescription,
		},
	}
	if found.Handle != nil {
		shown.Handle = *found.Handle
	}

	return inertia.Render("Admin/Website/Article", inertia.Props{"article": shown, "address": store.Managed(r).SiteURL})
}

// find leaves out the articles of other stores, and guides, which aren't for
// the website.
func find(r *web.Request) (models.Article, error) {
	return model.Query[models.Article]().
		WhereEq("store_id", store.Managed(r).ID).WhereIn("kind", []string{models.ArticlePost, models.ArticlePage}).
		FromRouteBy(r, "article", "id")
}

type form struct {
	articles.Text
	Kind        string     `json:"kind"`
	Handle      string     `json:"handle"`
	PublishedAt *time.Time `json:"published_at"`
	// Publish also shows the public what is saved, from PublishedAt on.
	Publish bool `json:"publish"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Kind, rule.Required, rule.In(models.ArticlePost, models.ArticlePage)))
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	fresh := models.Article{StoreID: store.Managed(r).ID, Kind: f.Kind}
	err = save(r, &fresh, f)

	return respond.Moved(r, err, path(fresh), message(r, fresh, f))
}

func Update(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	err = save(r, &found, f)

	return respond.Saved(r, err, message(r, found, f))
}

// save keeps a draft and publishes it, or does neither.
func save(r *web.Request, article *models.Article, f form) error {
	return db.Transaction(store.Managing(r), func(ctx context.Context) error {
		if err := articles.Write(ctx, article, f.Handle, f.Text); err != nil || !f.Publish {
			return err
		}

		return articles.Publish(ctx, article, f.PublishedAt)
	})
}

func message(r *web.Request, article models.Article, f form) string {
	switch {
	case f.Publish && article.Live(date.Now(r)):
		return "Published."
	case f.Publish:
		return "Scheduled."
	case article.PublishedRevisionID != nil:
		return "Draft saved. Your site still shows what you published before."
	default:
		return "Draft saved."
	}
}

func Destroy(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, articles.Delete(store.Managing(r), found), listPath+"?kind="+found.Kind, "Deleted.")
}

// DestroyPublication takes an article off the website and keeps it as a draft.
func DestroyPublication(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, articles.Unpublish(store.Managing(r), &found), "It's a draft again, and your site doesn't show it.")
}
