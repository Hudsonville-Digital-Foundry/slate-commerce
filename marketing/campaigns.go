package marketing

import (
	"cmp"
	"context"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// SaveCampaign keeps a draft, which doesn't have to be finished.
func SaveCampaign(ctx context.Context, campaign *models.MarketingCampaign) error {
	blocks, err := prepare(ctx, campaign.Blocks.V)
	if err != nil {
		return err
	}
	campaign.Blocks.V = blocks

	if campaign.ID == 0 {
		campaign.StoreID, campaign.Status = store.From(ctx).ID, models.CampaignDraft

		return model.Create(ctx, campaign)
	}

	saved, err := model.Query[models.MarketingCampaign]().WhereEq("id", campaign.ID).WhereEq("status", models.CampaignDraft).
		Update(ctx, db.Values{
			"name": campaign.Name, "subject": campaign.Subject, "preview_text": campaign.PreviewText,
			"blocks": campaign.Blocks, "marketing_segment_id": campaign.MarketingSegmentID, "problem": "",
		})
	if err == nil && saved == 0 {
		return &Problem{"name", "This campaign can't be changed anymore."}
	}

	return err
}

// missing says what a campaign needs before it can be sent at a moment.
func missing(ctx context.Context, campaign models.MarketingCampaign, at time.Time) error {
	if campaign.Subject == "" {
		return &Problem{"subject", "Write a subject first."}
	}

	for _, text := range []string{campaign.Subject, campaign.PreviewText} {
		if blank := leftover(text); blank != "" {
			return &Problem{"subject", "Fill in " + blank + " first. It comes from the template."}
		}
	}

	if len(campaign.Blocks.V) == 0 {
		return &Problem{"blocks", "The email is still empty."}
	}

	for block := range every(campaign.Blocks.V) {
		if problem := unfinished(block); problem != "" {
			return &Problem{"blocks", problem}
		}

		if block.Kind != models.BlockDiscount {
			continue
		}

		code, err := workingAt(ctx, block.Code, at)
		if err != nil {
			return err
		}
		if code == "" {
			return &Problem{"blocks", "The code " + block.Code + " won't work when this goes out. Check the discount, or choose another code."}
		}
	}

	return nil
}

// Schedule sends a draft at a moment, or right away without one.
func Schedule(ctx context.Context, campaignID int64, at *time.Time) error {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return err
	}
	if settings.PostalAddress == "" {
		return &Problem{"campaign", "Add your store's postal address first, under Marketing, then Settings. Marketing emails have to show it."}
	}

	now := date.Now(ctx)
	if at == nil {
		at = &now
	} else if !at.After(now) {
		return &Problem{"scheduled_at", "Choose a time that is still to come."}
	}

	return change(ctx, campaignID, func(ctx context.Context, campaign models.MarketingCampaign) error {
		if campaign.Status != models.CampaignDraft {
			return &Problem{"campaign", "This campaign was already scheduled."}
		}

		if err := missing(ctx, campaign, *at); err != nil {
			return err
		}

		conditions, err := conditionsOf(ctx, campaign)
		if err != nil {
			return err
		}

		people, err := Count(ctx, conditions)
		if err != nil {
			return err
		}
		if people == 0 {
			return &Problem{"campaign", "Nobody would get this. Choose another segment, or wait until people subscribe."}
		}

		return model.Update(ctx, &campaign, db.Values{"status": models.CampaignScheduled, "scheduled_at": *at, "problem": ""})
	})
}

// Cancel makes a scheduled campaign a draft again. One that is being sent
// stops, and those who already got it did.
func Cancel(ctx context.Context, campaignID int64) error {
	return change(ctx, campaignID, func(ctx context.Context, campaign models.MarketingCampaign) error {
		switch campaign.Status {
		case models.CampaignScheduled:
			return model.Update(ctx, &campaign, db.Values{"status": models.CampaignDraft, "scheduled_at": nil})
		case models.CampaignSending:
			_, err := model.Query[models.MarketingMessage]().WhereEq("marketing_campaign_id", campaign.ID).WhereEq("status", models.MessageQueued).
				Update(ctx, db.Values{"status": models.MessageSkipped, "reason": canceled})
			if err != nil {
				return err
			}

			return model.Update(ctx, &campaign, db.Values{"status": models.CampaignCanceled, "finished_at": date.Now(ctx)})
		}

		return &Problem{"campaign", "There is nothing left to stop."}
	})
}

const canceled = "The campaign was stopped."

func change(ctx context.Context, campaignID int64, with func(context.Context, models.MarketingCampaign) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		campaign, err := model.Query[models.MarketingCampaign]().WhereEq("id", campaignID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}

		return with(ctx, campaign)
	})
}

func conditionsOf(ctx context.Context, campaign models.MarketingCampaign) ([]models.Condition, error) {
	if campaign.MarketingSegmentID == nil {
		return nil, nil
	}

	segment, err := model.Find[models.MarketingSegment](ctx, *campaign.MarketingSegmentID)

	return segment.Conditions.V, err
}

// startCampaigns plans an email to everyone who is in a campaign's segment
// when its time comes.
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

	campaign, err := model.Query[models.MarketingCampaign]().WhereEq("status", models.CampaignScheduled).WhereLe("scheduled_at", now).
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
			"problem": "Slate was off when this had to go out, more than a day ago, so nobody got it. Check it and choose a new time.",
		})
	}

	if ctx, err = store.On(ctx, campaign.StoreID); err != nil {
		return false, err
	}

	conditions, err := conditionsOf(ctx, campaign)
	if err != nil {
		return false, err
	}

	who, err := audience(ctx, conditions)
	if err != nil {
		return false, err
	}

	result, err := db.Exec(ctx, `
		insert into marketing_messages (store_id, token, email, marketing_campaign_id, status, next_attempt_at, created_at, updated_at)
		select ?, replace(gen_random_uuid()::text, '-', ''), c.email, ?, 'queued', ?, ?, ? `+who.sql+`
		order by c.id on conflict (marketing_campaign_id, email) do nothing`,
		append([]any{campaign.StoreID, campaign.ID, now, now, now}, who.args...)...)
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
		update marketing_campaigns c set status = 'sent', finished_at = ?, updated_at = ? where c.status = 'sending'
		and not exists (select 1 from marketing_messages m where m.marketing_campaign_id = c.id and m.status = 'queued')`, now, now)

	return err
}

func campaignEmail(ctx context.Context, message models.MarketingMessage) (email mail.Mailable, unwanted string, err error) {
	if message.MarketingCampaign == nil || message.MarketingCampaign.Status != models.CampaignSending {
		return nil, canceled, nil
	}

	subscribed, err := Subscribed(ctx, message.Email)
	if err != nil || !subscribed {
		return nil, notAnymore, err
	}

	names, err := model.Query[models.Customer]().WhereEq("email", message.Email).Pluck[string](ctx, "first_name")
	if err != nil {
		return nil, "", err
	}

	newsletter, err := layOut(ctx, *message.MarketingCampaign, reader{
		firstName: strings.Join(names, ""), email: message.Email, follow: linksOf(ctx, message),
		product: func(product models.Product) string {
			return link(ctx, message) + "/products/" + strconv.FormatInt(product.ID, 10)
		},
	})
	newsletter.UnsubscribeURL = link(ctx, message) + "/unsubscribe"
	newsletter.oneClick = oneClick(ctx, message)

	return newsletter, "", err
}

// Draft is what a campaign looks like, with links that count nothing.
func Draft(ctx context.Context, campaign models.MarketingCampaign, firstName string) (Newsletter, error) {
	return draft(ctx, campaign, reader{firstName: firstName})
}

// Design is a draft for the designer. It says which part is which, and what
// those that aren't finished still need.
func Design(ctx context.Context, campaign models.MarketingCampaign, firstName string) (Newsletter, error) {
	return draft(ctx, campaign, reader{firstName: firstName, designs: true})
}

func draft(ctx context.Context, campaign models.MarketingCampaign, to reader) (Newsletter, error) {
	blocks, err := prepare(ctx, campaign.Blocks.V)
	if err != nil {
		return Newsletter{}, err
	}
	campaign.Blocks.V = blocks

	settings, err := LoadSettings(ctx)
	if err != nil {
		return Newsletter{}, err
	}

	to.follow = func(address string) string { return address }
	to.product = func(product models.Product) string { return productURL(ctx, settings, product) }

	newsletter, err := layOut(ctx, campaign, to)
	newsletter.UnsubscribeURL = store.From(ctx).SiteURL

	return newsletter, err
}

// SendDraft emails a campaign to a member of staff.
func SendDraft(ctx context.Context, campaign models.MarketingCampaign, to models.User) error {
	firstName, _, _ := strings.Cut(to.Name, " ")

	newsletter, err := Draft(ctx, campaign, firstName)
	if err != nil {
		return err
	}

	newsletter.Subject = "Test: " + newsletter.Subject

	mailer, err := mailTo(ctx, to.Email)
	if err != nil {
		return err
	}

	return mailer.Send(ctx, newsletter)
}

// productsByID leaves out products that aren't for sale anymore.
func productsByID(ctx context.Context, ids []int64) (map[int64]models.Product, error) {
	products := map[int64]models.Product{}
	if len(ids) == 0 {
		return products, nil
	}

	found, err := models.OnSale(store.From(ctx).ID).WhereIn("id", ids).
		With("variants", "media.stored_image", "media.video.poster").Get(ctx)
	for _, product := range found {
		if len(product.Variants) > 0 {
			products[product.ID] = product
		}
	}

	return products, err
}

// termsFor looks up what the store asks for products.
func termsFor(ctx context.Context, products map[int64]models.Product) (pricing.Terms, error) {
	ids := []int64{}
	for _, product := range products {
		for _, variant := range product.Variants {
			ids = append(ids, variant.ID)
		}
	}

	return pricing.For(ctx, nil, ids)
}

func priceOf(product models.Product, terms pricing.Terms, currency string) string {
	prices := make([]int64, len(product.Variants))
	for i, variant := range product.Variants {
		prices[i] = terms.Price(variant, 1)
	}

	lowest := slices.Min(prices)
	if lowest != slices.Max(prices) {
		return "From " + money.Show(lowest, currency)
	}

	return money.Show(lowest, currency)
}

// ProductURL is where the storefront shows a product.
func ProductURL(ctx context.Context, product models.Product) (string, error) {
	settings, err := LoadSettings(ctx)

	return productURL(ctx, settings, product), err
}

func productURL(ctx context.Context, settings models.MarketingSettings, product models.Product) string {
	return store.From(ctx).SiteURL + strings.ReplaceAll(settings.ProductPath, "{handle}", url.PathEscape(product.Handle))
}

var firstNames = regexp.MustCompile(`\{first_name(?:\|([^{}]*))?\}`)

// Greet fills in {first_name}, or what follows the line in {first_name|there}
// for people whose name isn't known.
func Greet(text, firstName string) string {
	return firstNames.ReplaceAllStringFunc(text, func(found string) string {
		return cmp.Or(firstName, firstNames.FindStringSubmatch(found)[1])
	})
}
