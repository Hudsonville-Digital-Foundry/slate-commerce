package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	ArticlePage  = "page"
	ArticlePost  = "post"
	ArticleGuide = "guide"
)

// Article is something that staff wrote: a page or a post for the website, or a
// guide for themselves that they can put there too. What it says is in its revisions.
type Article struct {
	model.Model

	ID      int64  `json:"id"`
	StoreID int64  `json:"store_id" db:",default"`
	Kind    string `json:"kind"`
	// Handle names it in its address. Guides that were never public have none.
	Handle *string `json:"handle"`
	// CurrentRevisionID is what staff see and edit.
	CurrentRevisionID *int64 `json:"-"`
	// PublishedRevisionID is the only one that may leave the admin. It is nil for
	// an article that isn't public.
	PublishedRevisionID *int64 `json:"-"`
	// PublishedAt can be in the future, and the article is hidden until then.
	PublishedAt *time.Time `json:"published_at"`
	Announced   bool       `json:"-"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	CurrentRevision   *ArticleRevision `json:"current_revision,omitzero" model:"belongs_to"`
	PublishedRevision *ArticleRevision `json:"-" model:"belongs_to"`
}

// Changed reports whether staff see something else than the public does.
func (a Article) Changed() bool {
	return a.PublishedRevisionID != nil && (a.CurrentRevisionID == nil || *a.CurrentRevisionID != *a.PublishedRevisionID)
}

// Live reports whether the public can see it now.
func (a Article) Live(now time.Time) bool {
	return a.PublishedRevisionID != nil && a.PublishedAt != nil && !a.PublishedAt.After(now)
}

// ArticleRevision is what an article says, or said when it was published.
type ArticleRevision struct {
	model.Model

	ID        int64  `json:"id"`
	ArticleID int64  `json:"-"`
	UserID    *int64 `json:"-"`
	Title     string `json:"title"`
	// Body is HTML that articles.Clean has been through.
	Body           string            `json:"body"`
	Summary        string            `json:"summary"`
	Author         string            `json:"author"`
	Tags           db.JSON[[]string] `json:"tags"`
	ImageURL       string            `json:"image_url"`
	ImageAlt       string            `json:"image_alt"`
	SEOTitle       string            `json:"seo_title"`
	SEODescription string            `json:"seo_description"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}
