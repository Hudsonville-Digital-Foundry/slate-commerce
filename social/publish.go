package social

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/network"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	// Another server may take over a post after this, if the one that had it
	// stopped halfway.
	lease = 10 * time.Minute
	// patience is how long one attempt may take, which is less than the lease so
	// that two servers never post the same thing.
	patience = 5 * time.Minute
	// soon is when to ask again whether a network is ready.
	soon = 15 * time.Second
	// latest is how late a post may still go out. A sale may be over by then.
	latest = 24 * time.Hour
)

// backoff is how long to wait after each failed attempt.
var backoff = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 3 * time.Hour}

func postDue(ctx context.Context) error {
	for {
		delivery, found, err := claim(ctx)
		if err != nil || !found {
			return err
		}

		if err := deliver(ctx, delivery); err != nil {
			return err
		}
	}
}

func claim(ctx context.Context) (delivery models.SocialDelivery, found bool, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)

		delivery, err = model.Query[models.SocialDelivery]().WhereEq("status", models.DeliveryWaiting).WhereLe("next_attempt_at", now).
			OrderBy("next_attempt_at").OrderBy("id").LockForUpdate().SkipLocked().First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}

		found = true

		if err := model.Update(ctx, &delivery, db.Values{"next_attempt_at": now.Add(lease)}); err != nil {
			return err
		}

		return model.Load(ctx, &delivery, "social_post", "social_account")
	})

	return delivery, found, err
}

func deliver(ctx context.Context, delivery models.SocialDelivery) error {
	address, err := publish(ctx, delivery)
	now := date.Now(ctx)
	values := db.Values{}

	switch refused, _ := errors.AsType[*network.Refused](err); {
	case ctx.Err() != nil:
		return ctx.Err()
	case err == nil:
		values = db.Values{"status": models.DeliveryPosted, "url": address, "posted_at": now, "reason": ""}
	case errors.Is(err, network.ErrNotReady):
		values = db.Values{"next_attempt_at": now.Add(soon)}
	case errors.Is(err, network.ErrSignIn):
		values = db.Values{"status": models.DeliveryFailed, "reason": signInAgain}
		if err := change(ctx, *delivery.SocialAccountID, db.Values{"problem": signInAgain}); err != nil {
			return err
		}
	case refused != nil, delivery.Attempts >= len(backoff):
		values = db.Values{"status": models.DeliveryFailed, "reason": err.Error()}
	default:
		values = db.Values{"attempts": delivery.Attempts + 1, "reason": err.Error(), "next_attempt_at": now.Add(backoff[delivery.Attempts])}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		// The same order as in changePost, so that the two never wait for each other...
		if _, err := model.Query[models.SocialPost]().WhereEq("id", delivery.SocialPostID).LockForUpdate().First(ctx); err != nil {
			return err
		}

		if _, err := model.Query[models.SocialDelivery]().WhereEq("id", delivery.ID).Update(ctx, values); err != nil {
			return err
		}

		return settle(ctx, delivery.SocialPostID, now)
	})
}

// settle says how a post went, once no account is left to try.
func settle(ctx context.Context, postID int64, now time.Time) error {
	_, err := db.Exec(ctx, `
		update social_posts p set updated_at = ?, status = case
			when exists (select 1 from social_deliveries d where d.social_post_id = p.id and d.status = 'failed') then 'failed' else 'posted' end
		where p.id = ? and not exists (select 1 from social_deliveries d where d.social_post_id = p.id and d.status = 'waiting')`, now, postID)

	return err
}

func publish(ctx context.Context, delivery models.SocialDelivery) (string, error) {
	if delivery.SocialAccount == nil || delivery.SocialPost == nil {
		return "", &network.Refused{Message: "This account was removed."}
	}

	if delivery.DueAt.Before(date.Now(ctx).Add(-latest)) {
		return "", &network.Refused{Message: "Slate couldn't post this within a day, so it stopped trying."}
	}

	ctx, err := store.On(ctx, delivery.SocialPost.StoreID)
	if err != nil {
		return "", err
	}

	_, found, ok := module.From(ctx).Network(delivery.Network)
	if !ok {
		return "", &network.Refused{Message: "The module for this network isn't installed."}
	}

	client, err := open(ctx, *delivery.SocialAccount)
	if err != nil {
		return "", err
	}

	post := outline(ctx, *delivery.SocialPost, delivery)
	if post.Images, err = pictures(ctx, delivery.SocialPost.Images.V, found.Traits()); err != nil {
		return "", err
	}

	progress := maps.Clone(delivery.Progress.V)
	if progress == nil {
		progress = map[string]string{}
	}

	post.Progress = &network.Progress{Values: progress, Save: func(ctx context.Context, values map[string]string) error {
		_, err := model.Query[models.SocialDelivery]().WhereEq("id", delivery.ID).Update(ctx, db.Values{"progress": db.NewJSON(values)})

		return err
	}}

	attempt, cancel := context.WithTimeout(ctx, patience)
	defer cancel()

	return client.Publish(attempt, post)
}

func pictures(ctx context.Context, wanted []models.SocialImage, traits network.Traits) ([]network.Image, error) {
	made := []network.Image{}

	for _, image := range wanted {
		stored, err := images.Find(ctx, image.URL)
		if err != nil {
			return nil, err
		}
		if stored == nil {
			return nil, &network.Refused{Message: "An image is missing. Upload it again."}
		}

		photo, err := images.PhotoOf(ctx, *stored, traits.Narrowest, traits.Widest)
		if errors.Is(err, images.ErrUnreadable) {
			return nil, &network.Refused{Message: "An image is of a kind that Slate can't convert. Use a JPEG or PNG file."}
		}
		if err != nil {
			return nil, fmt.Errorf("preparing an image: %w", err)
		}

		made = append(made, network.Image{URL: photo.URL, Contents: photo.Contents, Width: photo.Width, Height: photo.Height, Alt: image.Alt})
	}

	return made, nil
}
