package texts

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// audience is who gets a campaign, as subscriptions named s. Numbers whose
// customer isn't known only get campaigns for everyone.
func audience(ctx context.Context, segmentID *int64) (sql string, args []any, err error) {
	storeID := store.From(ctx).ID
	if segmentID == nil {
		return " from text_subscriptions s where s.store_id = ? and s.granted", []any{storeID}, nil
	}

	segment, err := model.Find[models.MarketingSegment](ctx, *segmentID)
	if err != nil {
		return "", nil, err
	}

	conditions, args, err := marketing.Matching(ctx, segment.Conditions.V)

	return " from text_subscriptions s join customers c on c.id = s.customer_id where s.store_id = ? and s.granted" + conditions, append([]any{storeID}, args...), err
}

// Count is how many people would get a campaign now.
func Count(ctx context.Context, segmentID *int64) (int64, error) {
	who, args, err := audience(ctx, segmentID)
	if err != nil {
		return 0, err
	}

	return db.SelectOne[int64](ctx, "select count(*)"+who, args...)
}

// Campaigns are those of the store that ctx is about.
func Campaigns(ctx context.Context) *model.Builder[models.TextCampaign] {
	return model.Query[models.TextCampaign]().WhereEq("store_id", store.From(ctx).ID)
}

// SaveCampaign adds a draft or changes one.
func SaveCampaign(ctx context.Context, campaign models.TextCampaign) error {
	if err := checkBody("body", campaign.Body); err != nil {
		return err
	}

	if campaign.ID == 0 {
		return model.Create(ctx, &models.TextCampaign{
			StoreID: store.From(ctx).ID, Name: campaign.Name, Body: campaign.Body, MarketingSegmentID: campaign.MarketingSegmentID, Status: models.CampaignDraft,
		})
	}

	return change(ctx, campaign.ID, func(ctx context.Context, saved models.TextCampaign) error {
		if saved.Status != models.CampaignDraft {
			return &Problem{"name", "This text can't be changed anymore."}
		}

		return model.Update(ctx, &saved, db.Values{
			"name": campaign.Name, "body": campaign.Body, "marketing_segment_id": campaign.MarketingSegmentID, "problem": "",
		})
	})
}

// DeleteCampaign only takes drafts, because the others are proof of what went
// out.
func DeleteCampaign(ctx context.Context, id int64) error {
	return change(ctx, id, func(ctx context.Context, campaign models.TextCampaign) error {
		if campaign.Status != models.CampaignDraft {
			return &Problem{"campaign", "Only drafts can be deleted."}
		}

		return model.Delete(ctx, &campaign)
	})
}

// Schedule sends a draft at a moment, or as soon as possible without one.
func Schedule(ctx context.Context, id int64, at *time.Time) error {
	provider, err := Service(ctx)
	if err != nil {
		return err
	}
	if provider == nil {
		return &Problem{"campaign", "Switch on a text service under Modules first."}
	}

	settings, err := LoadSettings(ctx)
	if err != nil {
		return err
	}
	if settings.TimeZone == "" {
		return &Problem{"campaign", "Save your time zone in the settings first, so that nobody gets a text at night."}
	}

	now := date.Now(ctx)
	if at == nil {
		at = &now
	} else if !at.After(now) {
		return &Problem{"scheduled_at", "Choose a time that is still to come."}
	}

	return change(ctx, id, func(ctx context.Context, campaign models.TextCampaign) error {
		if campaign.Status != models.CampaignDraft {
			return &Problem{"campaign", "This text was already scheduled."}
		}

		people, err := Count(ctx, campaign.MarketingSegmentID)
		if err != nil {
			return err
		}
		if people == 0 {
			return &Problem{"campaign", "Nobody would get this. Choose another segment, or wait until people join."}
		}

		return model.Update(ctx, &campaign, db.Values{"status": models.CampaignScheduled, "scheduled_at": *at, "problem": ""})
	})
}

// Cancel makes a scheduled campaign a draft again. One that is being sent
// stops, and those who already got it did.
func Cancel(ctx context.Context, id int64) error {
	return change(ctx, id, func(ctx context.Context, campaign models.TextCampaign) error {
		switch campaign.Status {
		case models.CampaignScheduled:
			return model.Update(ctx, &campaign, db.Values{"status": models.CampaignDraft, "scheduled_at": nil})
		case models.CampaignSending:
			_, err := model.Query[models.TextMessage]().WhereEq("text_campaign_id", campaign.ID).WhereEq("status", models.TextWaiting).
				Update(ctx, db.Values{"status": models.TextSkipped, "reason": "The campaign was stopped."})
			if err != nil {
				return err
			}

			return model.Update(ctx, &campaign, db.Values{"status": models.CampaignCanceled, "finished_at": date.Now(ctx)})
		}

		return &Problem{"campaign", "There's nothing left to stop."}
	})
}

func change(ctx context.Context, id int64, with func(context.Context, models.TextCampaign) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		campaign, err := Campaigns(ctx).LockForUpdate().Find(ctx, id)
		if err != nil {
			return err
		}

		return with(ctx, campaign)
	})
}

func startCampaigns(ctx context.Context) error {
	for {
		started, err := db.TransactionValue(ctx, startCampaign)
		if err != nil || !started {
			return err
		}
	}
}

func startCampaign(ctx context.Context) (bool, error) {
	now := date.Now(ctx)

	campaign, err := Campaigns(ctx).WhereEq("status", models.CampaignScheduled).WhereLe("scheduled_at", now).
		OrderBy("scheduled_at").LockForUpdate().SkipLocked().First(ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	// News about a sale may be wrong by now...
	if campaign.ScheduledAt.Before(now.Add(-latest)) {
		return true, model.Update(ctx, &campaign, db.Values{
			"status": models.CampaignDraft, "scheduled_at": nil,
			"problem": "Slate couldn't send this when it had to go out, more than a day ago, so nobody got it. Check it and choose a new time.",
		})
	}

	who, args, err := audience(ctx, campaign.MarketingSegmentID)
	if err != nil {
		return false, err
	}

	result, err := db.Exec(ctx, `
		insert into text_messages (store_id, key, phone, kind, body, text_campaign_id, next_attempt_at, expires_at, created_at, updated_at)
		select s.store_id, 'campaign:' || ?::bigint || ':' || s.id, s.phone, ?, ?, ?::bigint, ?::timestamptz, ?::timestamptz, ?::timestamptz, ?::timestamptz`+who+`
		on conflict (store_id, key) do nothing`,
		append([]any{campaign.ID, models.TextNews, campaign.Body, campaign.ID, now, now.Add(latest), now, now}, args...)...)
	if err != nil {
		return false, err
	}

	recipients, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return true, model.Update(ctx, &campaign, db.Values{"status": models.CampaignSending, "started_at": now, "recipients": recipients})
}

func finishCampaigns(ctx context.Context) error {
	now := date.Now(ctx)

	_, err := db.Exec(ctx, `
		update text_campaigns c set status = 'sent', finished_at = ?, updated_at = ? where c.status = 'sending'
		and not exists (select 1 from text_messages m where m.text_campaign_id = c.id and m.status in ('waiting', 'sending'))`, now, now)

	return err
}
