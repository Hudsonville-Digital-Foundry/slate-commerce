// Package flows holds the screens for emails that Slate sends by itself.
package flows

import (
	"context"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// covers says what a flow writes about once it is on.
var covers = map[string]string{
	models.FlowAbandonedCart: "It covers carts from now on.",
	models.FlowWelcome:       "Everyone who signs up from now on gets it.",
	models.FlowAfterPurchase: "It covers orders from now on.",
	models.FlowReviewRequest: "It covers orders that you send from now on.",
	models.FlowWinBack:       "It covers customers from the day that they've been away for long enough.",
	models.FlowBackInStock:   "Your storefront can take requests now.",
	models.FlowNewCopy:       "Your storefront can take requests now.",
	models.FlowBirthday:      "It covers birthdays from tomorrow on, and today's until nine in the morning.",
}

func Show(r *web.Request) *web.Response {
	ctx, flow, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	steps, err := model.Query[models.MarketingFlowStep]().WhereEq("marketing_flow_id", flow.ID).OrderBy("delay_minutes").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	results, err := marketing.ResultsOf(ctx, flow.ID, date.Now(r).AddDate(0, 0, -30))
	if err != nil {
		return web.Fail(err)
	}

	messages, err := model.Query[models.MarketingMessage]().WhereEq("marketing_flow_id", flow.ID).OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	codes, err := model.Query[models.DiscountCode]().WhereRelationEq("discount", "store_id", flow.StoreID).OrderBy("code").Limit(200).Pluck[string](r, "code")
	if err != nil {
		return web.Fail(err)
	}

	wanted := []marketing.Wanted{}
	if flow.Kind == models.FlowBackInStock {
		if wanted, err = marketing.MostWanted(ctx); err != nil {
			return web.Fail(err)
		}
	}
	if flow.Kind == models.FlowNewCopy {
		if wanted, err = marketing.MostWantedCopies(ctx); err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("Admin/Marketing/Flow", inertia.Props{
		"flow": flow, "steps": steps, "results": results, "messages": messages, "codes": codes, "wanted": wanted,
		"only_logged": marketing.OnlyLogged(r),
	})
}

type form struct {
	Active   bool   `json:"active"`
	Audience string `json:"audience"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Audience, rule.Required, rule.In(models.AudienceSubscribers, models.AudienceEveryone)))
}

func Update(r *web.Request) *web.Response {
	ctx, flow, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	message := "Saved."
	if f.Active != flow.Active {
		message = "Switched off. Emails that were waiting won't be sent."
		if f.Active {
			message = "Switched on. " + covers[flow.Kind]
		}
	}

	return respond.Saved(r, marketing.SaveFlow(ctx, flow, f.Active, f.Audience), message)
}

type stepForm struct {
	DelayMinutes  int    `json:"delay_minutes"`
	Subject       string `json:"subject"`
	PreviewText   string `json:"preview_text"`
	Heading       string `json:"heading"`
	Body          string `json:"body"`
	Button        string `json:"button"`
	DiscountCode  string `json:"discount_code"`
	ShowsProducts bool   `json:"shows_products"`
}

func (f *stepForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Subject, rule.Required, rule.Max(200), rule.Regex(`^[^\r\n]*$`)),
		rule.Field(&f.PreviewText, rule.Max(200)),
		rule.Field(&f.Heading, rule.Required, rule.Max(200)),
		rule.Field(&f.Body, rule.Max(5000)),
		rule.Field(&f.Button, rule.Required, rule.Max(60)),
		rule.Field(&f.DiscountCode, rule.Max(100)),
	)
}

func StoreStep(r *web.Request) *web.Response {
	ctx, flow, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return saveStep(r, ctx, flow, models.MarketingFlowStep{})
}

func UpdateStep(r *web.Request) *web.Response {
	ctx, step, err := findStep(r)
	if err != nil {
		return web.Fail(err)
	}

	return saveStep(r, ctx, *step.MarketingFlow, step)
}

func saveStep(r *web.Request, ctx context.Context, flow models.MarketingFlow, step models.MarketingFlowStep) *web.Response {
	f, err := r.Validate[stepForm]()
	if err != nil {
		return web.Fail(err)
	}

	step.DelayMinutes, step.Subject, step.PreviewText, step.Heading = f.DelayMinutes, f.Subject, f.PreviewText, f.Heading
	step.Body, step.Button, step.DiscountCode, step.ShowsProducts = f.Body, f.Button, f.DiscountCode, f.ShowsProducts

	return respond.Saved(r, marketing.SaveStep(ctx, flow, step), "Email saved.")
}

func DestroyStep(r *web.Request) *web.Response {
	ctx, step, err := findStep(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(ctx, &step), "Email deleted.")
}

// ShowPreview is the email itself, for a frame in the admin.
func ShowPreview(r *web.Request) *web.Response {
	ctx, step, err := findStep(r)
	if err != nil {
		return web.Fail(err)
	}

	firstName, _, _ := strings.Cut(models.CurrentUser(r).Name, " ")

	sample, err := marketing.Sample(ctx, step.MarketingFlow.Kind, step, firstName)
	if err != nil {
		return web.Fail(err)
	}

	email, err := mail.To(mail.Addr("preview@example.com")).Render(ctx, sample)
	if err != nil {
		return web.Fail(err)
	}

	return web.HTML(email.HTML)
}

func StoreTest(r *web.Request) *web.Response {
	ctx, step, err := findStep(r)
	if err != nil {
		return web.Fail(err)
	}

	to := models.CurrentUser(r)
	if err := marketing.SendSample(ctx, step.MarketingFlow.Kind, step, *to); err != nil {
		r.Report(err)

		return web.Invalid("test", "The email couldn't be sent: "+err.Error())
	}

	return respond.Saved(r, nil, "Sent a test to "+to.Email+".")
}

// find returns a flow, and a context that is about its store.
func find(r *web.Request) (context.Context, models.MarketingFlow, error) {
	flow, err := model.Query[models.MarketingFlow]().FromRouteBy(r, "flow", "id")
	if err != nil {
		return nil, flow, err
	}

	ctx, err := store.On(r, flow.StoreID)

	return ctx, flow, err
}

func findStep(r *web.Request) (context.Context, models.MarketingFlowStep, error) {
	step, err := model.Query[models.MarketingFlowStep]().With("marketing_flow").FromRouteBy(r, "step", "id")
	if err != nil {
		return nil, step, err
	}

	ctx, err := store.On(r, step.MarketingFlow.StoreID)

	return ctx, step, err
}
