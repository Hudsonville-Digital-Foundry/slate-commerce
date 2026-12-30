// Package campaigns holds the screens for emails that go to many people once.
package campaigns

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/branding"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func Index(r *web.Request) *web.Response {
	found, err := model.Query[models.MarketingCampaign]().WhereEq("store_id", store.Managed(r).ID).With("marketing_segment").OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	ids := []int64{}
	for _, campaign := range found.Items() {
		ids = append(ids, campaign.ID)
	}

	results, err := marketing.ResultsOfCampaigns(r, ids)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Marketing/Campaigns", inertia.Props{"campaigns": found, "results": results})
}

func Show(r *web.Request) *web.Response {
	ctx, campaign, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	segments, err := model.Query[models.MarketingSegment]().WhereEq("store_id", campaign.StoreID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	if campaign.Status != models.CampaignDraft && campaign.Status != models.CampaignScheduled {
		return showResults(r, campaign)
	}

	products, err := namesOf(r, campaign.Blocks.V)
	if err != nil {
		return web.Fail(err)
	}

	codes, err := model.Query[models.DiscountCode]().WhereRelationEq("discount", "store_id", campaign.StoreID).OrderBy("code").Limit(200).Pluck[string](r, "code")
	if err != nil {
		return web.Fail(err)
	}

	look, err := branding.ForEmail(ctx)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Marketing/Campaign", inertia.Props{
		"campaign": campaign, "segments": segments, "products": products, "codes": codes, "only_logged": marketing.OnlyLogged(r),
		"site":   store.From(ctx).SiteURL,
		"colors": map[string]string{"page": look.Page, "soft": look.Around, "button": look.Button, "header": look.Header},
	})
}

// earlier is an email that staff can start another one from.
type earlier struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Subject   string    `json:"subject"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Create offers templates and earlier emails to start from.
func Create(r *web.Request) *web.Response {
	ctx := store.Managing(r)

	templates, err := marketing.Templates(ctx)
	if err != nil {
		return web.Fail(err)
	}

	found, err := model.Query[models.MarketingCampaign]().WhereEq("store_id", store.From(ctx).ID).OrderByDesc("updated_at").Limit(6).Get(ctx)
	if err != nil {
		return web.Fail(err)
	}

	campaigns := make([]earlier, len(found))
	for i, campaign := range found {
		campaigns[i] = earlier{ID: campaign.ID, Name: campaign.Name, Subject: campaign.Subject, UpdatedAt: campaign.UpdatedAt}
	}

	return inertia.Render("Admin/Marketing/NewCampaign", inertia.Props{"templates": templates, "campaigns": campaigns})
}

// ShowTemplate shows a template with the store's look and products.
func ShowTemplate(r *web.Request) *web.Response {
	ctx := store.Managing(r)

	template, err := templateOf(ctx, r.PathValue("template"))
	if err != nil {
		return web.Fail(err)
	}

	draft, err := marketing.Design(ctx, template.Campaign(), "Alex")
	if err != nil {
		return web.Fail(err)
	}

	return render(ctx, draft)
}

func templateOf(ctx context.Context, id string) (marketing.Template, error) {
	templates, err := marketing.Templates(ctx)
	if err != nil {
		return marketing.Template{}, err
	}

	for _, template := range templates {
		if template.ID == id {
			return template, nil
		}
	}

	return marketing.Template{}, &db.NotFoundError{}
}

func showResults(r *web.Request, campaign models.MarketingCampaign) *web.Response {
	if err := model.Load(r, &campaign, "marketing_segment"); err != nil {
		return web.Fail(err)
	}

	results, err := marketing.ResultsOfCampaigns(r, []int64{campaign.ID})
	if err != nil {
		return web.Fail(err)
	}

	states, err := db.Select[struct {
		Status string `json:"status"`
		Count  int64  `json:"count"`
	}](r, "select status, count(*) as count from marketing_messages where marketing_campaign_id = ? group by status", campaign.ID)
	if err != nil {
		return web.Fail(err)
	}

	messages, err := model.Query[models.MarketingMessage]().WhereEq("marketing_campaign_id", campaign.ID).OrderBy("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Marketing/CampaignResults", inertia.Props{
		"campaign": campaign, "results": results, "states": states, "messages": messages, "only_logged": marketing.OnlyLogged(r),
	})
}

type form struct {
	Name               string         `json:"name"`
	Subject            string         `json:"subject"`
	PreviewText        string         `json:"preview_text"`
	Blocks             []models.Block `json:"blocks"`
	MarketingSegmentID *int64         `json:"marketing_segment_id"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(200)),
		rule.Field(&f.Subject, rule.Max(200), rule.Regex(`^[^\r\n]*$`)),
		rule.Field(&f.PreviewText, rule.Max(200)),
	)
}

func (f *form) campaign(id int64) models.MarketingCampaign {
	return models.MarketingCampaign{
		ID: id, Name: f.Name, Subject: f.Subject, PreviewText: f.PreviewText,
		Blocks: db.JSON[[]models.Block]{V: append([]models.Block{}, f.Blocks...)}, MarketingSegmentID: f.MarketingSegmentID,
	}
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	campaign := f.campaign(0)
	err = marketing.SaveCampaign(store.Managing(r), &campaign)

	return respond.Moved(r, err, page(campaign), "Draft made.")
}

// StoreFromTemplate starts a new draft from a template.
func StoreFromTemplate(r *web.Request) *web.Response {
	ctx := store.Managing(r)

	template, err := templateOf(ctx, r.PathValue("template"))
	if err != nil {
		return web.Fail(err)
	}

	campaign := template.Campaign()
	err = marketing.SaveCampaign(ctx, &campaign)

	return respond.Moved(r, err, page(campaign), "Draft made.")
}

func Update(r *web.Request) *web.Response {
	ctx, found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	if f.MarketingSegmentID != nil {
		exists, err := model.Query[models.MarketingSegment]().WhereEq("id", *f.MarketingSegmentID).WhereEq("store_id", found.StoreID).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			return web.Invalid("marketing_segment_id", "Choose who gets it.")
		}
	}

	campaign := f.campaign(found.ID)

	return respond.Saved(r, marketing.SaveCampaign(ctx, &campaign), "Campaign saved.")
}

func Destroy(r *web.Request) *web.Response {
	_, campaign, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	deleted, err := model.Query[models.MarketingCampaign]().WhereEq("id", campaign.ID).WhereEq("status", models.CampaignDraft).Delete(r)
	if err == nil && deleted == 0 {
		err = &marketing.Problem{Field: "campaign", Message: "Only drafts can be deleted."}
	}

	return respond.Moved(r, err, "/admin/marketing/campaigns", "Draft deleted.")
}

// StoreCopy starts a new draft from a campaign.
func StoreCopy(r *web.Request) *web.Response {
	ctx, original, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	name := []rune("Copy of " + original.Name)
	copied := models.MarketingCampaign{
		Name: string(name[:min(200, len(name))]), Subject: original.Subject, PreviewText: original.PreviewText,
		Blocks: original.Blocks, MarketingSegmentID: original.MarketingSegmentID,
	}
	err = marketing.SaveCampaign(ctx, &copied)

	return respond.Moved(r, err, page(copied), "Draft made.")
}

type schedule struct {
	ScheduledAt *time.Time `json:"scheduled_at"`
}

// StoreSchedule sends a campaign at a moment, or now without one.
func StoreSchedule(r *web.Request) *web.Response {
	ctx, campaign, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	s, err := r.Bind[schedule]()
	if err != nil {
		return web.Fail(err)
	}

	message := "Scheduled."
	if s.ScheduledAt == nil {
		message = "It goes out within a minute."
	}

	return respond.Saved(r, marketing.Schedule(ctx, campaign.ID, s.ScheduledAt), message)
}

func DestroySchedule(r *web.Request) *web.Response {
	ctx, campaign, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, marketing.Cancel(ctx, campaign.ID), "Stopped.")
}

// StorePreview shows what a form would look like as an email, for the designer.
func StorePreview(r *web.Request) *web.Response {
	f, err := r.Bind[form]()
	if err != nil {
		return web.Fail(err)
	}

	ctx := store.Managing(r)

	draft, err := marketing.Design(ctx, f.campaign(0), "Alex")
	if problem, ok := errors.AsType[*marketing.Problem](err); ok {
		return web.Invalid(problem.Field, problem.Message)
	}
	if err != nil {
		return web.Fail(err)
	}

	return render(ctx, draft)
}

// ShowPreview shows a saved campaign.
func ShowPreview(r *web.Request) *web.Response {
	ctx, campaign, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	draft, err := marketing.Draft(ctx, campaign, "Alex")
	if err != nil {
		return web.Fail(err)
	}

	return render(ctx, draft)
}

func render(ctx context.Context, draft marketing.Newsletter) *web.Response {
	email, err := mail.To(mail.Addr("preview@example.com")).Render(ctx, draft)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]string{"html": email.HTML})
}

func StoreTest(r *web.Request) *web.Response {
	ctx, campaign, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	if campaign.Subject == "" {
		return web.Invalid("subject", "Write a subject first.")
	}

	user := models.CurrentUser(r)
	if err := marketing.SendDraft(ctx, campaign, *user); err != nil {
		r.Report(err)

		return web.Invalid("campaign", "The email couldn't be sent: "+err.Error())
	}

	return respond.Saved(r, nil, "Sent a test to "+user.Email+".")
}

// choice is a product that staff can put in an email.
type choice struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	ThumbnailURL string `json:"thumbnail_url"`
}

type search struct {
	Search string `json:"search"`
}

func IndexProducts(r *web.Request) *web.Response {
	s, err := r.Query[search]()
	if err != nil {
		return web.Fail(err)
	}

	query := models.OnSale(store.Managed(r).ID).With("media.stored_image", "media.video.poster").OrderBy("title").Limit(20)
	if s.Search != "" {
		query = query.WhereContains("title", s.Search)
	}

	found, err := query.Get(r)
	if err != nil {
		return problems.Fail(err)
	}

	return web.JSON(describe(r, found))
}

func describe(r *web.Request, products []models.Product) []choice {
	choices := make([]choice, len(products))
	for i, product := range products {
		choices[i] = choice{ID: product.ID, Title: product.Title}
		if pictures := images.Of(product); len(pictures) > 0 {
			choices[i].ThumbnailURL = images.Thumbnail(r, pictures[0])
		}
	}

	return choices
}

func namesOf(r *web.Request, blocks []models.Block) ([]choice, error) {
	ids := []int64{}
	for _, block := range blocks {
		ids = append(ids, block.Products()...)
		for _, nested := range slices.Concat(block.Columns...) {
			ids = append(ids, nested.Products()...)
		}
	}
	if len(ids) == 0 {
		return []choice{}, nil
	}

	found, err := model.Query[models.Product]().WhereIn("id", ids).With("media.stored_image", "media.video.poster").Get(r)

	return describe(r, found), err
}

// find returns a campaign, and a context that is about its store.
func find(r *web.Request) (context.Context, models.MarketingCampaign, error) {
	campaign, err := model.Query[models.MarketingCampaign]().FromRouteBy(r, "campaign", "id")
	if err != nil {
		return nil, campaign, err
	}

	ctx, err := store.On(r, campaign.StoreID)

	return ctx, campaign, err
}

func page(campaign models.MarketingCampaign) string {
	return "/admin/marketing/campaigns/" + strconv.FormatInt(campaign.ID, 10)
}
