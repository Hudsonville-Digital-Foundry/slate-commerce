package importer

import (
	"cmp"
	"context"
	"errors"
	"html"
	"regexp"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	calendar "github.com/hudsonville-digital-foundry/slate-commerce/modules/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

var (
	markup  = regexp.MustCompile(`<[^>]*>`)
	largest = regexp.MustCompile(`(?i)(</?)h1([\s>])`)
)

// articles imports posts or pages. Shopify itself has no file for those, so the
// columns are those of Matrixify, an app that many stores export with.
func (j *job) articles(ctx context.Context, rows []row, kind string) error {
	for _, columns := range [][]string{{"title"}, {"body html", "body (html)"}} {
		if err := require(rows, columns...); err != nil {
			return err
		}
	}

	blogs := map[string]bool{}
	for _, r := range rows {
		blogs[r.get("blog: handle")] = true
	}

	seen := map[string]bool{}
	for _, r := range rows {
		// Rows without a title hold the comments of the post above...
		if r.get("title") == "" {
			continue
		}

		handle := catalog.Handle(cmp.Or(r.get("handle"), r.get("title")))
		if seen[handle] {
			j.Skipped++
			j.problem(r, "another row has the handle %q too, so give one of them another", handle)

			continue
		}
		seen[handle] = true

		created, err := j.article(ctx, r, kind, handle, len(blogs) > 1)
		if problem, ok := errors.AsType[*articles.Problem](err); ok {
			j.Skipped++
			j.problem(r, "%s", problem.Message)
		} else if problem, ok := errors.AsType[*events.Problem](err); ok {
			j.Skipped++
			j.problem(r, "%s", problem.Message)
		} else if err != nil {
			return err
		} else {
			j.count(created)
		}
	}

	return nil
}

func (j *job) article(ctx context.Context, r row, kind, handle string, nameBlog bool) (created bool, err error) {
	storeID := store.From(ctx).ID

	// Shopify has no events, so stores give a post a date instead...
	starts := parseTime(r.get(eventDates...))
	if kind == models.ArticlePost && starts != nil {
		kind = models.ArticleEvent
	}

	article, err := model.Query[models.Article]().WhereEq("store_id", storeID).WhereEq("kind", kind).WhereEq("handle", handle).First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return false, err
	}

	created = article.ID == 0
	if created {
		article = models.Article{StoreID: storeID, Kind: kind}
	}

	// The site shows the title as the largest heading...
	text := articles.Text{
		Title: r.get("title"), Body: largest.ReplaceAllString(r.get("body html", "body (html)"), "${1}h2$2"),
		Summary: html.UnescapeString(markup.ReplaceAllString(r.get("summary html"), "")), Author: r.get("author"), Tags: list(r.get("tags")),
		ImageURL: r.get("image src"), ImageAlt: r.get("image alt text"),
		SEOTitle: r.get("metafield: title_tag"), SEODescription: r.get("metafield: description_tag"),
	}
	if blog := r.get("blog: title", "blog: handle"); nameBlog && blog != "" && kind != models.ArticleEvent {
		text.Tags = append(text.Tags, blog)
	}

	return created, db.Transaction(ctx, func(ctx context.Context) error {
		if err := articles.Write(ctx, &article, handle, text); err != nil {
			return err
		}
		if kind == models.ArticleEvent {
			if err := schedule(ctx, &article, r, *starts); err != nil {
				return err
			}
		}
		if !yes(r.get("published")) {
			return nil
		}

		return articles.Publish(ctx, &article, parseTime(r.get("published at")))
	})
}

var (
	eventDates  = []string{"metafield: event.date", "metafield: event.start", "metafield: event.start_date", "metafield: custom.event_date"}
	eventEnds   = []string{"metafield: event.end", "metafield: event.end_date", "metafield: custom.event_end"}
	eventPlaces = []string{"metafield: event.location", "metafield: custom.event_location"}
)

// schedule says when and where an imported event is, and leaves alone what
// staff decided about tickets.
func schedule(ctx context.Context, article *models.Article, r row, starts time.Time) error {
	event, err := events.Of(ctx, article.ID)
	if err != nil {
		return err
	}

	details := events.DetailsOf(event)
	if event.ID == 0 {
		if details.TimeZone, err = eventZone(ctx, article.StoreID); err != nil {
			return err
		}
	}

	details.StartsAt, details.EndsAt = &starts, parseTime(r.get(eventEnds...))
	details.Place = cmp.Or(r.get(eventPlaces...), details.Place)

	if err := events.Save(ctx, article, details); err != nil {
		return err
	}

	return module.From(ctx).SwitchOn(ctx, calendar.ID)
}

// eventZone is where the store had its last event. The file only has moments.
func eventZone(ctx context.Context, storeID int64) (string, error) {
	last, err := model.Query[models.Event]().WhereRaw("article_id in (select id from articles where store_id = ?)", storeID).OrderByDesc("id").First(ctx)
	if db.IsNotFound(err) {
		return "UTC", nil
	}

	return last.TimeZone, err
}
