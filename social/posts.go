package social

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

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
	maxText   = 65_000
	maxImages = 20
	maxAlt    = 1000
)

// Target is an account to post on. Its Text takes the place of the post's,
// unless it is empty.
type Target struct {
	AccountID int64  `json:"id"`
	Text      string `json:"text"`
}

// Save keeps a draft, which doesn't have to be finished. It adds the post when
// its ID is zero.
func Save(ctx context.Context, post *models.SocialPost, targets []Target) error {
	if err := check(ctx, *post, targets); err != nil {
		return err
	}

	post.Images.V = append([]models.SocialImage{}, post.Images.V...)

	return db.Transaction(ctx, func(ctx context.Context) error {
		if post.ID == 0 {
			post.StoreID, post.Status = store.From(ctx).ID, models.PostDraft
			if err := model.Create(ctx, post); err != nil {
				return err
			}
		} else {
			saved, err := model.Query[models.SocialPost]().WhereEq("id", post.ID).WhereEq("status", models.PostDraft).Update(ctx, db.Values{
				"text": post.Text, "link": post.Link, "link_title": post.LinkTitle, "images": post.Images, "scheduled_at": post.ScheduledAt,
			})
			if err != nil {
				return err
			}
			if saved == 0 {
				return &Problem{"text", "This post can't be changed anymore."}
			}
		}

		return aim(ctx, post.ID, targets)
	})
}

// aim sets which accounts a draft is for.
func aim(ctx context.Context, postID int64, targets []Target) error {
	if _, err := model.Query[models.SocialDelivery]().WhereEq("social_post_id", postID).Delete(ctx); err != nil {
		return err
	}

	for _, target := range targets {
		account, err := model.Query[models.SocialAccount]().WhereEq("id", target.AccountID).WhereEq("store_id", store.From(ctx).ID).WhereNe("account", "").First(ctx)
		if db.IsNotFound(err) {
			return &Problem{"accounts", "One of the accounts was removed. Choose again."}
		}
		if err != nil {
			return err
		}

		if err := model.Create(ctx, &models.SocialDelivery{
			SocialPostID: postID, SocialAccountID: &account.ID, Network: account.Network, AccountName: account.Name,
			Text: strings.TrimSpace(target.Text), Status: models.DeliveryDraft, Progress: db.NewJSON(map[string]string{}),
		}); err != nil {
			return err
		}
	}

	return nil
}

func check(ctx context.Context, post models.SocialPost, targets []Target) error {
	seen := map[int64]bool{}
	for _, target := range targets {
		if seen[target.AccountID] {
			return &Problem{"accounts", "Choose each account once."}
		}
		if len(target.Text) > maxText {
			return &Problem{"accounts", "The text is too long."}
		}
		seen[target.AccountID] = true
	}

	switch {
	case len(post.Text) > maxText:
		return &Problem{"text", "The text is too long."}
	case post.Link != "" && !isWebAddress(post.Link):
		return &Problem{"link", "A link has to start with https://"}
	case len(post.Images.V) > maxImages:
		return &Problem{"images", fmt.Sprintf("A post can have up to %d images.", maxImages)}
	}

	for _, image := range post.Images.V {
		if utf8.RuneCountInString(image.Alt) > maxAlt {
			return &Problem{"images", fmt.Sprintf("Describe an image in at most %d characters.", maxAlt)}
		}

		stored, err := images.Find(ctx, image.URL)
		if err != nil {
			return err
		}
		if stored == nil {
			return &Problem{"images", "Upload the image again."}
		}
	}

	return nil
}

func isWebAddress(address string) bool {
	parsed, err := url.Parse(address)

	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != ""
}

// Schedule posts a draft at the time that was planned for it, or right away.
func Schedule(ctx context.Context, postID int64, now bool) error {
	return changePost(ctx, postID, func(ctx context.Context, post models.SocialPost) error {
		if post.Status != models.PostDraft {
			return &Problem{"text", "This post was already scheduled."}
		}

		moment := date.Now(ctx)
		if !now {
			if post.ScheduledAt == nil || !post.ScheduledAt.After(moment) {
				return &Problem{"scheduled_at", "Choose a time that is still to come."}
			}
			moment = *post.ScheduledAt
		}

		if len(post.Deliveries) == 0 {
			return &Problem{"accounts", "Choose where to post this."}
		}

		if problems := Problems(ctx, post); len(problems) > 0 {
			return &Problem{"accounts", strings.Join(problems, " ")}
		}

		_, err := model.Query[models.SocialDelivery]().WhereEq("social_post_id", post.ID).
			Update(ctx, db.Values{"status": models.DeliveryWaiting, "due_at": moment, "next_attempt_at": moment, "attempts": 0, "reason": ""})
		if err != nil {
			return err
		}

		return model.Update(ctx, &post, db.Values{"status": models.PostScheduled, "scheduled_at": moment})
	})
}

// Problems lists why a post can't go out as it is. It has to be loaded with its
// deliveries.
func Problems(ctx context.Context, post models.SocialPost) []string {
	problems := []string{}

	for _, delivery := range post.Deliveries {
		if problem := problemOf(ctx, post, delivery); problem != "" {
			problems = append(problems, delivery.AccountName+": "+problem)
		}
	}

	return problems
}

func problemOf(ctx context.Context, post models.SocialPost, delivery models.SocialDelivery) string {
	info, found, ok := module.From(ctx).Network(delivery.Network)
	if !ok || delivery.SocialAccountID == nil {
		return "This account was removed."
	}

	written, traits := outline(ctx, post, delivery), found.Traits()
	written.Images = make([]network.Image, len(post.Images.V))
	length := found.Length(written)

	switch {
	case written.Text == "" && len(post.Images.V) == 0 && (written.Link == "" || traits.IgnoresLinks):
		return "The post is still empty."
	case length > traits.MaxText:
		return fmt.Sprintf("The text is too long for %s. It has %d of %d characters.", info.Name, length, traits.MaxText)
	case traits.NeedsImage && len(post.Images.V) == 0:
		return info.Name + " needs an image."
	case len(post.Images.V) > traits.MaxImages:
		return fmt.Sprintf("%s takes up to %d images.", info.Name, traits.MaxImages)
	}

	return ""
}

// outline is a post for one account, without its images.
func outline(ctx context.Context, post models.SocialPost, delivery models.SocialDelivery) network.Post {
	return network.Post{
		Text: strings.TrimSpace(cmp.Or(delivery.Text, post.Text)),
		Link: tagged(ctx, post.Link, delivery.Network), LinkTitle: post.LinkTitle,
	}
}

// tagged adds where a visitor came from to links to the store, in the way that
// analytics tools read it.
func tagged(ctx context.Context, link, networkID string) string {
	ours, err := url.Parse(store.From(ctx).SiteURL)
	if err != nil {
		return link
	}

	address, err := url.Parse(link)
	if err != nil || address.Host != ours.Host || link == "" {
		return link
	}

	query := address.Query()
	if query.Has("utm_source") {
		return link
	}

	query.Set("utm_source", networkID)
	query.Set("utm_medium", "social")
	address.RawQuery = query.Encode()

	return address.String()
}

// Unschedule makes a post a draft again, as long as its time hasn't come.
func Unschedule(ctx context.Context, postID int64) error {
	return changePost(ctx, postID, func(ctx context.Context, post models.SocialPost) error {
		if post.Status != models.PostScheduled || !post.ScheduledAt.After(date.Now(ctx)) {
			return &Problem{"post", "This post is already going out."}
		}

		_, err := model.Query[models.SocialDelivery]().WhereEq("social_post_id", post.ID).
			Update(ctx, db.Values{"status": models.DeliveryDraft, "due_at": nil, "next_attempt_at": nil})
		if err != nil {
			return err
		}

		return model.Update(ctx, &post, db.Values{"status": models.PostDraft})
	})
}

// Retry posts again on the accounts where it didn't work.
func Retry(ctx context.Context, postID int64) error {
	return changePost(ctx, postID, func(ctx context.Context, post models.SocialPost) error {
		now := date.Now(ctx)

		again, err := model.Query[models.SocialDelivery]().WhereEq("social_post_id", post.ID).WhereEq("status", models.DeliveryFailed).WhereNotNull("social_account_id").
			Update(ctx, db.Values{"status": models.DeliveryWaiting, "due_at": now, "next_attempt_at": now, "attempts": 0, "reason": ""})
		if err != nil {
			return err
		}
		if again == 0 {
			return &Problem{"post", "There is nothing to try again."}
		}

		return model.Update(ctx, &post, db.Values{"status": models.PostScheduled})
	})
}

// Copy makes a new draft of a post, for the accounts that are still connected.
func Copy(ctx context.Context, post models.SocialPost) (models.SocialPost, error) {
	made := models.SocialPost{Text: post.Text, Link: post.Link, LinkTitle: post.LinkTitle, Images: post.Images}

	targets := []Target{}
	for _, delivery := range post.Deliveries {
		if delivery.SocialAccountID != nil {
			targets = append(targets, Target{*delivery.SocialAccountID, delivery.Text})
		}
	}

	return made, Save(ctx, &made, targets)
}

// Delete takes a post off the calendar. It stays on the networks.
func Delete(ctx context.Context, postID int64) error {
	return changePost(ctx, postID, func(ctx context.Context, post models.SocialPost) error {
		if post.Status == models.PostScheduled {
			return &Problem{"post", "This post is still going out. Change it back to a draft first."}
		}

		return model.Delete(ctx, &post)
	})
}

func changePost(ctx context.Context, postID int64, with func(context.Context, models.SocialPost) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		post, err := model.Query[models.SocialPost]().WhereEq("id", postID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}

		if err := model.Load(ctx, &post, "deliveries"); err != nil {
			return err
		}

		return with(ctx, post)
	})
}

// Between lists the posts that have a place on the calendar in a period.
func Between(ctx context.Context, from, to time.Time) ([]models.SocialPost, error) {
	return model.Query[models.SocialPost]().WhereEq("store_id", store.From(ctx).ID).WhereGe("scheduled_at", from).WhereLt("scheduled_at", to).
		With("deliveries").OrderBy("scheduled_at").OrderBy("id").Get(ctx)
}

// Unplanned lists the newest drafts that have no time yet.
func Unplanned(ctx context.Context) ([]models.SocialPost, error) {
	posts, err := model.Query[models.SocialPost]().WhereEq("store_id", store.From(ctx).ID).WhereNull("scheduled_at").With("deliveries").OrderByDesc("id").Limit(50).Get(ctx)
	if posts == nil {
		posts = []models.SocialPost{}
	}

	return slices.Clip(posts), err
}
