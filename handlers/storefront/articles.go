package storefront

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type article struct {
	ID             int64     `json:"id"`
	Handle         string    `json:"handle"`
	Title          string    `json:"title"`
	Body           string    `json:"body_html"`
	Summary        string    `json:"summary"`
	Author         string    `json:"author"`
	Tags           []string  `json:"tags"`
	Image          *image    `json:"image"`
	SEOTitle       string    `json:"seo_title"`
	SEODescription string    `json:"seo_description"`
	PublishedAt    time.Time `json:"published_at"`
}

type articleQuery struct {
	Tag     string `json:"tag"`
	PerPage int    `json:"per_page"`
}

func (q *articleQuery) Rules() validation.Rules {
	return validation.For(q, rule.Field(&q.Tag, rule.Max(255)), rule.Field(&q.PerPage, rule.Between(1, 100)))
}

func IndexPosts(r *web.Request) *web.Response { return indexArticles(r, models.ArticlePost) }
func ShowPost(r *web.Request) *web.Response   { return showArticle(r, models.ArticlePost) }
func IndexPages(r *web.Request) *web.Response { return indexArticles(r, models.ArticlePage) }
func ShowPage(r *web.Request) *web.Response   { return showArticle(r, models.ArticlePage) }

// IndexGuides lists the repair guides that staff share, and none while the shop
// takes in no repairs.
func IndexGuides(r *web.Request) *web.Response {
	on, err := module.Enabled(r, repairs.ID)
	if err != nil {
		return web.Fail(err)
	}
	if !on {
		return cached(web.JSON(page[article]{[]article{}, meta{Page: 1, LastPage: 1, PerPage: 24}}))
	}

	return indexArticles(r, models.ArticleGuide)
}

func ShowGuide(r *web.Request) *web.Response {
	on, err := module.Enabled(r, repairs.ID)
	if err != nil {
		return web.Fail(err)
	}
	if !on {
		return web.Abort(http.StatusNotFound)
	}

	return showArticle(r, models.ArticleGuide)
}

func indexArticles(r *web.Request, kind string) *web.Response {
	q := articleQuery{PerPage: 24}
	if err := r.QueryInto(&q); err != nil {
		return web.Fail(err)
	}

	query := articles.Public(r, store.From(r).ID, kind)
	if q.Tag != "" {
		tag, err := json.Marshal([]string{q.Tag})
		if err != nil {
			return web.Fail(err)
		}
		query = query.WhereRaw("published_revision_id in (select id from article_revisions where tags @> ?::jsonb)", string(tag))
	}

	found, err := query.OrderByDesc("published_at").OrderByDesc("id").Paginate(r, r.Page(q.PerPage))
	if err != nil {
		return web.Fail(err)
	}

	described, err := describeArticles(r, found.Items())
	if err != nil {
		return web.Fail(err)
	}

	return cached(web.JSON(page[article]{described, metaOf(found)}))
}

func showArticle(r *web.Request, kind string) *web.Response {
	found, err := articles.Public(r, store.From(r).ID, kind).FromRouteBy(r, "article", "handle")
	if err != nil {
		return web.Fail(err)
	}

	described, err := describeArticles(r, []models.Article{found})
	if err != nil {
		return web.Fail(err)
	}

	return cached(web.JSON(described[0]))
}

func describeArticles(ctx context.Context, found []models.Article) ([]article, error) {
	revisions := make([]models.ArticleRevision, len(found))
	for i, a := range found {
		revisions[i] = *a.PublishedRevision
	}

	pictures, err := articles.Pictures(ctx, revisions...)
	if err != nil {
		return nil, err
	}

	described := make([]article, len(found))
	for i, a := range found {
		text := revisions[i]
		described[i] = article{
			ID: a.ID, Handle: *a.Handle, Title: text.Title, Body: articles.Render(ctx, text.Body, pictures), Summary: text.Summary,
			Author: text.Author, Tags: text.Tags.V, SEOTitle: text.SEOTitle, SEODescription: text.SEODescription, PublishedAt: *a.PublishedAt,
		}

		if text.ImageURL != "" {
			described[i].Image = new(describeImage(ctx, models.ProductMedium{
				URL: text.ImageURL, Alt: text.ImageAlt, StoredImage: pictures[text.ImageURL],
			}))
		}
	}

	return described, nil
}
