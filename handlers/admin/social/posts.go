// Package social holds the screens for posts on social networks.
package social

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/network"
	"github.com/hudsonville-digital-foundry/slate-commerce/social"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const calendarPath = "/admin/marketing/social"

func page(post models.SocialPost) string {
	return calendarPath + "/posts/" + strconv.FormatInt(post.ID, 10)
}

type period struct {
	Month string `json:"month"`
}

// Index shows a month, with the days of other months around it.
func Index(r *web.Request) *web.Response {
	asked, err := r.Query[period]()
	if err != nil {
		return web.Fail(err)
	}

	month, err := time.Parse("2006-01", asked.Month)
	if err != nil {
		now := date.Now(r).UTC()
		month = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	}

	// A calendar page has up to six weeks, in a time zone that only the browser
	// knows...
	from, to := month.AddDate(0, 0, -8), month.AddDate(0, 1, 15)

	posts, err := social.Between(store.Managing(r), from, to)
	if err != nil {
		return web.Fail(err)
	}

	unplanned, err := social.Unplanned(store.Managing(r))
	if err != nil {
		return web.Fail(err)
	}

	campaigns, err := db.Select[struct {
		ID     int64     `json:"id"`
		Name   string    `json:"name"`
		Status string    `json:"status"`
		At     time.Time `json:"at"`
	}](r, `
		select id, name, status, coalesce(started_at, scheduled_at) as at from marketing_campaigns
		where store_id = ? and coalesce(started_at, scheduled_at) >= ? and coalesce(started_at, scheduled_at) < ? order by at, id`, store.Managed(r).ID, from, to)
	if err != nil {
		return web.Fail(err)
	}

	accounts, err := model.Query[models.SocialAccount]().WhereEq("store_id", store.Managed(r).ID).OrderBy("network").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Marketing/Social/Index", inertia.Props{
		"month": month.Format("2006-01"), "posts": posts, "unplanned": unplanned, "campaigns": campaigns, "accounts": accounts, "networks": names(r),
	})
}

// names are what the networks are called, by module ID.
func names(r *web.Request) map[string]string {
	found := map[string]string{}
	for _, info := range module.From(r).Networks() {
		found[info.ID] = info.Name
	}

	return found
}

type place struct {
	models.SocialAccount
	NetworkName string         `json:"network_name"`
	Traits      network.Traits `json:"traits"`
}

// places lists the accounts of a store that can be posted to.
func places(r *web.Request, storeID int64) ([]place, error) {
	accounts, err := model.Query[models.SocialAccount]().WhereEq("store_id", storeID).WhereNe("account", "").OrderBy("network").OrderBy("name").Get(r)

	found := []place{}
	for _, account := range accounts {
		if info, n, ok := module.From(r).Network(account.Network); ok {
			found = append(found, place{account, info.Name, n.Traits()})
		}
	}

	return found, err
}

type plan struct {
	At string `json:"at"`
}

func Create(r *web.Request) *web.Response {
	accounts, err := places(r, store.Managed(r).ID)
	if err != nil {
		return web.Fail(err)
	}

	asked, err := r.Query[plan]()
	if err != nil {
		return web.Fail(err)
	}

	post := models.SocialPost{StoreID: store.Managed(r).ID, Status: models.PostDraft, Images: db.NewJSON([]models.SocialImage{}), Deliveries: []models.SocialDelivery{}}
	if at, err := time.Parse(time.RFC3339, asked.At); err == nil {
		post.ScheduledAt = &at
	}

	return inertia.Render("Admin/Marketing/Social/Post", inertia.Props{"post": post, "accounts": accounts, "problems": []string{}, "networks": names(r)})
}

func Show(r *web.Request) *web.Response {
	ctx, post, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	accounts, err := places(r, post.StoreID)
	if err != nil {
		return web.Fail(err)
	}

	problems := []string{}
	if post.Status == models.PostDraft {
		problems = social.Problems(ctx, post)
	}

	return inertia.Render("Admin/Marketing/Social/Post", inertia.Props{"post": post, "accounts": accounts, "problems": problems, "networks": names(r)})
}

// find returns a post, and a context that is about its store.
func find(r *web.Request) (context.Context, models.SocialPost, error) {
	post, err := model.FromRoute[models.SocialPost](r, "post")
	if err != nil {
		return nil, post, err
	}

	ctx, err := store.On(r, post.StoreID)
	if err != nil {
		return nil, post, err
	}

	return ctx, post, model.Load(ctx, &post, "deliveries")
}

type form struct {
	Text        string               `json:"text"`
	Link        string               `json:"link"`
	LinkTitle   string               `json:"link_title"`
	Images      []models.SocialImage `json:"images"`
	Accounts    []social.Target      `json:"accounts"`
	ScheduledAt *time.Time           `json:"scheduled_at"`
	// Action is empty to keep a draft, or "schedule" or "now".
	Action string `json:"action"`
}

// save keeps a draft and schedules it, or does neither.
func save(r *web.Request, ctx context.Context, id int64) (models.SocialPost, string, error) {
	f, err := r.JSON[form]()
	if err != nil {
		return models.SocialPost{}, "", err
	}

	post := models.SocialPost{
		ID: id, Text: f.Text, Link: f.Link, LinkTitle: f.LinkTitle, Images: db.NewJSON(f.Images), ScheduledAt: f.ScheduledAt,
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := social.Save(ctx, &post, f.Accounts); err != nil || f.Action == "" {
			return err
		}

		return social.Schedule(ctx, post.ID, f.Action == "now")
	})

	messages := map[string]string{"": "Draft saved.", "schedule": "Scheduled.", "now": "Slate is posting it now."}

	return post, messages[f.Action], err
}

func Store(r *web.Request) *web.Response {
	post, message, err := save(r, store.Managing(r), 0)

	return respond.Moved(r, err, page(post), message)
}

func Update(r *web.Request) *web.Response {
	ctx, found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	_, message, err := save(r, ctx, found.ID)

	return respond.Saved(r, err, message)
}

func Destroy(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.SocialPost](r, "post")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, social.Delete(r, post.ID), calendarPath, "Deleted from the calendar.")
}

// StoreCopy starts a new draft with what another post says.
func StoreCopy(r *web.Request) *web.Response {
	ctx, post, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	made, err := social.Copy(ctx, post)

	return respond.Moved(r, err, page(made), "This is a new draft.")
}

// DestroySchedule makes a post a draft again.
func DestroySchedule(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.SocialPost](r, "post")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, social.Unschedule(r, post.ID), "It's a draft again.")
}

// StoreRetry posts again where it didn't work.
func StoreRetry(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.SocialPost](r, "post")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, social.Retry(r, post.ID), "Slate is trying again.")
}

// ShowProduct suggests a post about a product.
func ShowProduct(r *web.Request) *web.Response {
	product, err := model.FromRoute[models.Product](r, "product")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Load(r, &product, "media.stored_image", "media.video.poster"); err != nil {
		return web.Fail(err)
	}

	link, err := marketing.ProductURL(store.Managing(r), product)
	if err != nil {
		return web.Fail(err)
	}

	pictures := []models.SocialImage{}
	for _, picture := range images.Of(product) {
		if picture.StoredImage != nil {
			pictures = append(pictures, models.SocialImage{URL: images.URL(*picture.StoredImage), Alt: picture.Alt})

			break
		}
	}

	return web.JSON(map[string]any{"title": product.Title, "link": link, "images": pictures})
}
