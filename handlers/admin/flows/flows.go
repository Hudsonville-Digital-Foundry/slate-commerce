// Package flows holds the screens for emails that Slate sends by itself.
package flows

import (
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	maxSteps = 10
	// Carts are kept for 60 days, and nobody wants to hear about one that long.
	longestDelay = 30 * 24 * 60
)

func Show(r *web.Request) *web.Response {
	flow, err := model.Query[models.MarketingFlow]().FromRouteBy(r, "flow", "id")
	if err != nil {
		return web.Fail(err)
	}

	steps, err := model.Query[models.MarketingFlowStep]().WhereEq("marketing_flow_id", flow.ID).OrderBy("delay_minutes").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	results, err := marketing.ResultsOf(r, flow.ID, date.Now(r).AddDate(0, 0, -30))
	if err != nil {
		return web.Fail(err)
	}

	messages, err := model.Query[models.MarketingMessage]().WhereEq("marketing_flow_id", flow.ID).OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	codes, err := model.Query[models.DiscountCode]().OrderBy("code").Limit(200).Pluck[string](r, "code")
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Marketing/Flow", inertia.Props{
		"flow": flow, "steps": steps, "results": results, "messages": messages, "codes": codes,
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
	flow, err := model.Query[models.MarketingFlow]().FromRouteBy(r, "flow", "id")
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
			message = "Switched on. It covers carts from now on."
		}
	}

	return respond.Saved(r, marketing.SaveFlow(r, flow, f.Active, f.Audience), message)
}

type stepForm struct {
	DelayMinutes int    `json:"delay_minutes"`
	Subject      string `json:"subject"`
	PreviewText  string `json:"preview_text"`
	Heading      string `json:"heading"`
	Body         string `json:"body"`
	Button       string `json:"button"`
	DiscountCode string `json:"discount_code"`
}

func (f *stepForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.DelayMinutes, rule.Between(15, longestDelay)),
		rule.Field(&f.Subject, rule.Required, rule.Max(200), rule.Regex(`^[^\r\n]*$`)),
		rule.Field(&f.PreviewText, rule.Max(200)),
		rule.Field(&f.Heading, rule.Required, rule.Max(200)),
		rule.Field(&f.Body, rule.Max(5000)),
		rule.Field(&f.Button, rule.Required, rule.Max(60)),
		rule.Field(&f.DiscountCode, rule.Max(100)),
	)
}

func StoreStep(r *web.Request) *web.Response {
	flow, err := model.Query[models.MarketingFlow]().FromRouteBy(r, "flow", "id")
	if err != nil {
		return web.Fail(err)
	}

	count, err := model.Query[models.MarketingFlowStep]().WhereEq("marketing_flow_id", flow.ID).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if count >= maxSteps {
		return web.Invalid("subject", "This can send up to 10 emails.")
	}

	return saveStep(r, models.MarketingFlowStep{MarketingFlowID: flow.ID})
}

func UpdateStep(r *web.Request) *web.Response {
	step, err := findStep(r)
	if err != nil {
		return web.Fail(err)
	}

	return saveStep(r, step)
}

func saveStep(r *web.Request, step models.MarketingFlowStep) *web.Response {
	f, err := r.Validate[stepForm]()
	if err != nil {
		return web.Fail(err)
	}

	code := checkout.NormalizeCode(f.DiscountCode)
	if code != "" {
		exists, err := model.Query[models.DiscountCode]().WhereEq("code", code).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			return web.Invalid("discount_code", "There is no discount with this code. Add it under Discounts first.")
		}
	}

	step.DelayMinutes, step.Subject, step.PreviewText, step.Heading = f.DelayMinutes, f.Subject, f.PreviewText, f.Heading
	step.Body, step.Button, step.DiscountCode = f.Body, f.Button, code

	return respond.Saved(r, models.Save(r, step.ID, &step), "Email saved.")
}

func DestroyStep(r *web.Request) *web.Response {
	step, err := findStep(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &step), "Email deleted.")
}

// ShowPreview is the email itself, for a frame in the admin.
func ShowPreview(r *web.Request) *web.Response {
	step, err := findStep(r)
	if err != nil {
		return web.Fail(err)
	}

	sample, err := marketing.Sample(r, step)
	if err != nil {
		return web.Fail(err)
	}

	email, err := mail.To(mail.Addr("preview@example.com")).Render(r, sample)
	if err != nil {
		return web.Fail(err)
	}

	return web.HTML(email.HTML)
}

func StoreTest(r *web.Request) *web.Response {
	step, err := findStep(r)
	if err != nil {
		return web.Fail(err)
	}

	to := models.CurrentUser(r).Email
	if err := marketing.SendSample(r, step, to); err != nil {
		r.Report(err)

		return web.Invalid("test", "The email couldn't be sent: "+err.Error())
	}

	return respond.Saved(r, nil, "Sent a test to "+to+".")
}

func findStep(r *web.Request) (models.MarketingFlowStep, error) {
	return model.Query[models.MarketingFlowStep]().FromRouteBy(r, "step", "id")
}
