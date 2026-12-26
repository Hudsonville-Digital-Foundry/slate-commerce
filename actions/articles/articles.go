// Package articles keeps what staff write. Everything is private until it is
// published, and what the public sees only changes when it is published again.
package articles

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	longestTitle = 255
	largestBody  = 1 << 20

	// Someone who saves again within this time is still writing the same revision.
	sitting = time.Hour
)

// Problem is something that whoever wrote the article has to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Text is what an article says. A guide only needs a title and a body.
type Text struct {
	Title          string   `json:"title"`
	Body           string   `json:"body"`
	Summary        string   `json:"summary"`
	Author         string   `json:"author"`
	Tags           []string `json:"tags"`
	ImageURL       string   `json:"image_url"`
	ImageAlt       string   `json:"image_alt"`
	SEOTitle       string   `json:"seo_title"`
	SEODescription string   `json:"seo_description"`
}

// TextOf is what a revision says.
func TextOf(r models.ArticleRevision) Text {
	return Text{
		Title: r.Title, Body: r.Body, Summary: r.Summary, Author: r.Author, Tags: r.Tags.V,
		ImageURL: r.ImageURL, ImageAlt: r.ImageAlt, SEOTitle: r.SEOTitle, SEODescription: r.SEODescription,
	}
}

func (t *Text) check(ctx context.Context) error {
	t.Title, t.Author = strings.TrimSpace(t.Title), strings.TrimSpace(t.Author)

	switch {
	case t.Title == "":
		return &Problem{"title", "Give it a title."}
	case utf8.RuneCountInString(t.Title) > longestTitle:
		return &Problem{"title", "The title can have up to 255 characters."}
	case utf8.RuneCountInString(t.Author) > longestTitle:
		return &Problem{"author", "The author's name can have up to 255 characters."}
	case len(t.Body) > largestBody:
		return &Problem{"body", "This is too long. Split it into several."}
	}

	t.Body = images.ShortIn(ctx, Clean(t.Body))
	t.ImageURL = images.Short(ctx, t.ImageURL)

	tags := []string{}
	for _, tag := range t.Tags {
		if tag = strings.TrimSpace(tag); tag != "" && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	t.Tags = tags

	return nil
}

// Save keeps what staff wrote, and creates the article when its ID is zero. It
// never changes what the public sees.
func Save(ctx context.Context, article *models.Article, text Text) error {
	if err := text.check(ctx); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if article.ID == 0 {
			if err := model.Create(ctx, article); err != nil {
				return err
			}
		} else {
			// Someone may be publishing it at the same time...
			locked, err := model.Query[models.Article]().LockForUpdate().Find(ctx, article.ID)
			if err != nil {
				return err
			}
			*article = locked
		}

		revision, err := draft(ctx, *article)
		if err != nil {
			return err
		}

		revision.Title, revision.Body, revision.Summary = text.Title, text.Body, text.Summary
		revision.Author, revision.Tags = text.Author, db.NewJSON(text.Tags)
		revision.ImageURL, revision.ImageAlt = text.ImageURL, text.ImageAlt
		revision.SEOTitle, revision.SEODescription = text.SEOTitle, text.SEODescription

		if err := models.Save(ctx, revision.ID, &revision); err != nil {
			return err
		}

		return model.Update(ctx, article, db.Values{"current_revision_id": revision.ID})
	})
}

// draft returns the revision to write in. That is a new one, unless the same
// person saved the current one a moment ago and nobody published it.
func draft(ctx context.Context, article models.Article) (models.ArticleRevision, error) {
	fresh := models.ArticleRevision{ArticleID: article.ID}
	// An import from the command line has no user...
	if auth.ID(ctx) != "" {
		fresh.UserID = &models.CurrentUser(ctx).ID
	}

	if article.CurrentRevisionID == nil || article.PublishedRevisionID != nil && !article.Changed() {
		return fresh, nil
	}

	current, err := model.Find[models.ArticleRevision](ctx, *article.CurrentRevisionID)
	if err != nil {
		return fresh, err
	}

	same := current.UserID != nil && fresh.UserID != nil && *current.UserID == *fresh.UserID
	if same && date.Now(ctx).Sub(current.CreatedAt) < sitting {
		return current, nil
	}

	return fresh, nil
}

// Current is what staff see.
func Current(ctx context.Context, article models.Article) (models.ArticleRevision, error) {
	if article.CurrentRevisionID == nil {
		return models.ArticleRevision{}, sql.ErrNoRows
	}

	return model.Find[models.ArticleRevision](ctx, *article.CurrentRevisionID)
}

// History lists the revisions of an article with who wrote them, newest first.
func History(ctx context.Context, articleID int64) ([]models.ArticleRevision, error) {
	return model.Query[models.ArticleRevision]().WhereEq("article_id", articleID).With("user").OrderByDesc("id").Get(ctx)
}
