package marketing

import (
	"cmp"
	"context"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	maxBlocks = 50
	maxText   = 10_000
	// blockWidth is twice the width of an email, for sharp screens.
	blockWidth = 1040
)

// Newsletter is a campaign, filled in for one person.
type Newsletter struct {
	Subject        string
	PreviewText    string
	Blocks         []Shown
	UnsubscribeURL string
	Store          string
	PostalAddress  string

	envelope
}

// Shown is a block with everything that the email needs of it.
type Shown struct {
	Kind     string
	Text     string
	URL      string
	ImageURL string
	Price    string
}

func (n Newsletter) Build() mail.Message {
	return n.address(mail.Message{Subject: n.Subject, View: "mails.marketing-campaign", Data: n})
}

// SaveCampaign keeps a draft, which doesn't have to be finished.
func SaveCampaign(ctx context.Context, campaign *models.MarketingCampaign) error {
	if len(campaign.Blocks.V) > maxBlocks {
		return &Problem{"blocks", "An email can have up to 50 parts."}
	}

	for _, block := range campaign.Blocks.V {
		if problem := checkBlock(ctx, block); problem != "" {
			return &Problem{"blocks", problem}
		}
	}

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

// checkBlock says what is wrong with a block, apart from what is still missing.
func checkBlock(ctx context.Context, block models.Block) string {
	kinds := []string{
		models.BlockHeading, models.BlockText, models.BlockImage, models.BlockButton, models.BlockProduct, models.BlockDivider,
	}

	switch {
	case !slices.Contains(kinds, block.Kind):
		return "Choose what to add."
	case len(block.Text) > maxText:
		return "A text is too long."
	case block.URL != "" && !isWebAddress(block.URL):
		return "Links have to start with https://"
	}

	if block.ImageURL != "" && !isWebAddress(block.ImageURL) {
		if _, ours := images.Name(ctx, block.ImageURL); !ours {
			return "Upload the image again."
		}
	}

	return ""
}

func isWebAddress(address string) bool {
	parsed, err := url.Parse(address)

	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != ""
}

// missing says what a campaign needs before it can be sent.
func missing(ctx context.Context, campaign models.MarketingCampaign) *Problem {
	if campaign.Subject == "" {
		return &Problem{"subject", "Write a subject first."}
	}

	if len(campaign.Blocks.V) == 0 {
		return &Problem{"blocks", "The email is still empty."}
	}

	for _, block := range campaign.Blocks.V {
		if problem := checkBlock(ctx, block); problem != "" {
			return &Problem{"blocks", problem}
		}

		switch block.Kind {
		case models.BlockHeading, models.BlockText:
			if strings.TrimSpace(block.Text) == "" {
				return &Problem{"blocks", "A heading or text is still empty."}
			}
		case models.BlockImage:
			if block.ImageURL == "" {
				return &Problem{"blocks", "Upload an image, or remove its part."}
			}
		case models.BlockButton:
			if strings.TrimSpace(block.Text) == "" || block.URL == "" {
				return &Problem{"blocks", "A button needs a text and a link."}
			}
		case models.BlockProduct:
			if block.ProductID == 0 {
				return &Problem{"blocks", "Choose a product, or remove its part."}
			}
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

		if problem := missing(ctx, campaign); problem != nil {
			return problem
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

	newsletter, err := layOut(ctx, *message.MarketingCampaign, strings.Join(names, ""), func(block int, _ string) string {
		return linkTo(ctx, message, block)
	})
	newsletter.UnsubscribeURL = link(ctx, message) + "/unsubscribe"
	newsletter.oneClick = oneClick(ctx, message)

	return newsletter, "", err
}

// Draft is what a campaign looks like, with links that count nothing.
func Draft(ctx context.Context, campaign models.MarketingCampaign, firstName string) (Newsletter, error) {
	newsletter, err := layOut(ctx, campaign, firstName, func(_ int, address string) string { return address })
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

// layOut fills in a campaign. It leaves out blocks that aren't finished, and
// products that aren't for sale anymore.
func layOut(ctx context.Context, campaign models.MarketingCampaign, firstName string, follow func(block int, address string) string) (Newsletter, error) {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return Newsletter{}, err
	}

	products, err := productsIn(ctx, campaign.Blocks.V)
	if err != nil {
		return Newsletter{}, err
	}

	terms, err := termsFor(ctx, products)
	if err != nil {
		return Newsletter{}, err
	}

	around, err := envelopeOf(ctx, settings)
	if err != nil {
		return Newsletter{}, err
	}

	shop := store.From(ctx)
	newsletter := Newsletter{
		Subject: Greet(campaign.Subject, firstName), PreviewText: Greet(campaign.PreviewText, firstName),
		Store: shop.Name, PostalAddress: settings.PostalAddress, envelope: around,
	}

	for i, block := range campaign.Blocks.V {
		shown := Shown{Kind: block.Kind, Text: Greet(block.Text, firstName), ImageURL: shop.Absolute(block.ImageURL)}
		address := block.URL

		switch block.Kind {
		case models.BlockHeading, models.BlockText:
			if shown.Text == "" {
				continue
			}
		case models.BlockImage:
			if block.ImageURL == "" {
				continue
			}
		case models.BlockButton:
			if shown.Text == "" {
				continue
			}
		case models.BlockProduct:
			product, ok := products[block.ProductID]
			if !ok {
				continue
			}

			shown.Text, shown.Price = product.Title, priceOf(product, terms, shop.Currency)
			if pictures := images.Of(product); len(pictures) > 0 {
				shown.ImageURL = shop.Absolute(images.AtLeast(ctx, pictures[0], blockWidth))
			}

			address = productURL(ctx, settings, product)
		}

		if address != "" {
			shown.URL = follow(i, address)
		}

		newsletter.Blocks = append(newsletter.Blocks, shown)
	}

	return newsletter, nil
}

func productsIn(ctx context.Context, blocks []models.Block) (map[int64]models.Product, error) {
	ids := []int64{}
	for _, block := range blocks {
		if block.Kind == models.BlockProduct && block.ProductID != 0 {
			ids = append(ids, block.ProductID)
		}
	}

	return productsByID(ctx, ids)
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
		return "From " + money.Format(lowest, currency)
	}

	return money.Format(lowest, currency)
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
