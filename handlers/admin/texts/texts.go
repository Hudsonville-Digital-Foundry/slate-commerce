// Package texts is where staff write text messages.
package texts

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
)

// service is what sends the texts.
type service struct {
	Name       string `json:"name"`
	Number     string `json:"number"`
	WebhookURL string `json:"webhook_url"`
}

func Index(r *web.Request) *web.Response {
	info, provider, err := module.From(r).Texts(r)
	if err != nil {
		return web.Fail(err)
	}

	var sender *service
	if provider != nil {
		number, err := provider.Number(r)
		if err != nil {
			return web.Fail(err)
		}

		sender = &service{info.Name, number, texts.WebhookURL(r, info.ID)}
	}

	settings, err := texts.LoadSettings(r)
	if err != nil {
		return web.Fail(err)
	}

	subscribers, err := texts.Subscribers(r)
	if err != nil {
		return web.Fail(err)
	}

	campaigns, err := model.Query[models.TextCampaign]().OrderByDesc("id").Limit(50).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	segments, err := model.Query[models.MarketingSegment]().WhereEq("store_id", models.FirstStore).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	messages, err := model.Query[models.TextMessage]().OrderByDesc("id").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	replies, err := model.Query[models.TextReply]().OrderByDesc("id").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Marketing/Texts", inertia.Props{
		"service": sender, "settings": settings, "wording": texts.Wording(r, settings), "subscribers": subscribers,
		"campaigns": append([]models.TextCampaign{}, campaigns...), "segments": append([]models.MarketingSegment{}, segments...),
		"messages": append([]models.TextMessage{}, messages...), "replies": append([]models.TextReply{}, replies...),
	})
}

type settingsForm struct {
	Keyword      string `json:"keyword"`
	ConsentText  string `json:"consent_text"`
	TimeZone     string `json:"time_zone"`
	FromHour     int    `json:"from_hour"`
	UntilHour    int    `json:"until_hour"`
	Birthdays    bool   `json:"birthdays"`
	BirthdayText string `json:"birthday_text"`
	Rewards      bool   `json:"rewards"`
	RewardText   string `json:"reward_text"`
}

func (f *settingsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Keyword, rule.Required, rule.Max(20)),
		rule.Field(&f.ConsentText, rule.Required, rule.Max(1000)),
		rule.Field(&f.TimeZone, rule.Required, rule.Max(100)),
	)
}

func UpdateSettings(r *web.Request) *web.Response {
	f, err := r.Validate[settingsForm]()
	if err != nil {
		return web.Fail(err)
	}

	on := func(is bool) *time.Time {
		if !is {
			return nil
		}

		now := date.Now(r)

		return &now
	}

	return respond.Saved(r, texts.SaveSettings(r, models.TextSettings{
		Keyword: f.Keyword, ConsentText: f.ConsentText, TimeZone: f.TimeZone, FromHour: f.FromHour, UntilHour: f.UntilHour,
		BirthdaySince: on(f.Birthdays), BirthdayText: f.BirthdayText, RewardSince: on(f.Rewards), RewardText: f.RewardText,
	}), "Settings saved.")
}

type stopForm struct {
	Phone string `json:"phone"`
}

func (f *stopForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Phone, rule.Required, rule.Max(30)))
}

// StoreStop is for people who ask the store itself to end their texts.
func StoreStop(r *web.Request) *web.Response {
	f, err := r.Validate[stopForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, texts.Stop(r, f.Phone, texts.SourceStaff), "Done. This number won't get any more texts.")
}

type campaignForm struct {
	Name               string `json:"name"`
	Body               string `json:"body"`
	MarketingSegmentID *int64 `json:"marketing_segment_id"`
}

func (f *campaignForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.MarketingSegmentID, rule.Exists("marketing_segments", "id")),
	)
}

func StoreCampaign(r *web.Request) *web.Response { return save(r, 0) }

func UpdateCampaign(r *web.Request) *web.Response {
	campaign, err := model.FromRoute[models.TextCampaign](r, "campaign")
	if err != nil {
		return web.Fail(err)
	}

	return save(r, campaign.ID)
}

func save(r *web.Request, id int64) *web.Response {
	f, err := r.Validate[campaignForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, texts.SaveCampaign(r, models.TextCampaign{
		ID: id, Name: f.Name, Body: f.Body, MarketingSegmentID: f.MarketingSegmentID,
	}), "Saved as a draft. It hasn't gone out to anyone yet.")
}

func DestroyCampaign(r *web.Request) *web.Response {
	campaign, err := model.FromRoute[models.TextCampaign](r, "campaign")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, texts.DeleteCampaign(r, campaign.ID), "Deleted.")
}

type scheduleForm struct {
	ScheduledAt *time.Time `json:"scheduled_at"`
}

func StoreSchedule(r *web.Request) *web.Response {
	campaign, err := model.FromRoute[models.TextCampaign](r, "campaign")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[scheduleForm]()
	if err != nil {
		return web.Fail(err)
	}

	message := "It goes out within a minute, or in the morning if it's late now."
	if f.ScheduledAt != nil {
		message = "Scheduled."
	}

	return respond.Saved(r, texts.Schedule(r, campaign.ID, f.ScheduledAt), message)
}

func DestroySchedule(r *web.Request) *web.Response {
	campaign, err := model.FromRoute[models.TextCampaign](r, "campaign")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, texts.Cancel(r, campaign.ID), "Stopped.")
}
