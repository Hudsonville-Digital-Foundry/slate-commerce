package articles

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/redirects"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Folders are where the Astro starter has each kind of article. Redirects from
// an address that changed use them.
var Folders = map[string]string{
	models.ArticlePage: "/pages/", models.ArticlePost: "/blog/", models.ArticleEvent: "/events/", models.ArticleGuide: "/guides/",
}

// Address is where an article is on its store's site. The context has to be
// about that store.
func Address(ctx context.Context, article models.Article) string {
	if article.Handle == nil {
		return store.From(ctx).SiteURL
	}

	return strings.TrimSuffix(store.From(ctx).SiteURL, "/") + Folders[article.Kind] + url.PathEscape(*article.Handle)
}

// Public starts a query for what visitors of a store may see now.
func Public(ctx context.Context, storeID int64, kind string) *model.Builder[models.Article] {
	return model.Query[models.Article]().
		WhereEq("store_id", storeID).WhereEq("kind", kind).
		WhereNotNull("published_revision_id").WhereLe("published_at", date.Now(ctx)).
		With("published_revision")
}

// Write saves an article for the website, with the handle that names it there.
// When that changes, the old address leads to the new one.
func Write(ctx context.Context, article *models.Article, handle string, text Text) error {
	if err := text.check(ctx); err != nil {
		return err
	}

	if handle == "" && article.Handle != nil {
		handle = *article.Handle
	}
	handle = catalog.Handle(cmp.Or(handle, text.Title))
	if handle == "" {
		return &Problem{"handle", "Give it a handle made of letters and numbers."}
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := Save(ctx, article, text); err != nil {
			return err
		}

		before := article.Handle
		if before != nil && *before == handle {
			return nil
		}

		if err := model.Update(ctx, article, db.Values{"handle": handle}); err != nil {
			return err
		}

		if before == nil || !article.Live(date.Now(ctx)) {
			return nil
		}

		folder := Folders[article.Kind]
		if err := redirects.Move(ctx, folder+*before, folder+handle); err != nil {
			return err
		}

		return Announce(ctx, article)
	})
	if db.IsUniqueViolation(err) {
		return &Problem{"handle", "Another one already has this handle."}
	}

	return err
}

// Move gives an article that isn't public to another store.
func Move(ctx context.Context, article *models.Article, storeID int64) error {
	if article.PublishedRevisionID != nil || article.StoreID == storeID {
		return nil
	}

	err := model.Update(ctx, article, db.Values{"store_id": storeID})
	if db.IsUniqueViolation(err) {
		return &Problem{"handle", "Another one already has this handle."}
	}

	return err
}

// Publish shows the public what staff see now, from a moment on. Without one,
// that is now, or stays what it was.
func Publish(ctx context.Context, article *models.Article, at *time.Time) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.Article]().LockForUpdate().Find(ctx, article.ID)
		if err != nil {
			return err
		}
		*article = locked

		now := date.Now(ctx)
		if at == nil {
			at = article.PublishedAt
		}
		if at == nil {
			at = &now
		}

		switch {
		case article.Handle == nil || article.CurrentRevisionID == nil:
			return &Problem{"handle", "Give it a handle first."}
		case article.Live(now) && at.After(now):
			return &Problem{"published_at", "This is public already. Take it offline first to publish it later."}
		}

		err = model.Update(ctx, article, db.Values{
			"published_revision_id": article.CurrentRevisionID, "published_at": at, "announced": false,
		})
		if err != nil || at.After(now) {
			return err
		}

		return Announce(ctx, article)
	})
}

// Unpublish makes an article private again.
func Unpublish(ctx context.Context, article *models.Article) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := withdraw(ctx, *article); err != nil {
			return err
		}

		return model.Update(ctx, article, db.Values{"published_revision_id": nil, "published_at": nil, "announced": false})
	})
}

func Delete(ctx context.Context, article models.Article) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := withdraw(ctx, article); err != nil {
			return err
		}

		return model.Delete(ctx, &article)
	})
}

// Announce tells other systems that the public sees something new.
func Announce(ctx context.Context, article *models.Article) error {
	if err := outbox.Publish(ctx, outbox.ArticlePublished, describe(*article)); err != nil {
		return err
	}

	return model.Update(ctx, article, db.Values{"announced": true})
}

func withdraw(ctx context.Context, article models.Article) error {
	if !article.Live(date.Now(ctx)) {
		return nil
	}

	return outbox.Publish(ctx, outbox.ArticleUnpublished, describe(article))
}

func describe(article models.Article) map[string]any {
	return map[string]any{"article_id": article.ID, "store_id": article.StoreID, "kind": article.Kind, "handle": article.Handle}
}

// Work announces what became public because its time came, so that a site which
// is built ahead of time can be built again.
func Work(ctx context.Context) error {
	for {
		err := db.Transaction(ctx, func(ctx context.Context) error {
			article, err := model.Query[models.Article]().
				WhereNotNull("published_revision_id").WhereLe("published_at", date.Now(ctx)).WhereEq("announced", false).
				OrderBy("published_at").OrderBy("id").LockForUpdate().SkipLocked().First(ctx)
			if err != nil {
				return err
			}

			return Announce(ctx, &article)
		})
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return errors.Join(errors.New("announcing an article"), err)
		}
	}
}

// Backlog counts what should have been announced by now.
func Backlog(ctx context.Context) (monitor.Counts, error) {
	return db.SelectOne[monitor.Counts](ctx, `
		select count(*) as waiting, 0 as running, 0 as failed, min(published_at) as oldest
		from articles where published_revision_id is not null and not announced and published_at <= ?`, date.Now(ctx))
}
