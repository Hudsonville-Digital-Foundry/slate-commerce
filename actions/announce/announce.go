// Package announce writes the first draft of an email or a social post about
// something on the website. Staff read it before anyone else does.
package announce

import (
	"context"
	"html"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/social"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	longestSubject = 200
	longestIntro   = 300
)

// news is what there is to tell about an article.
type news struct {
	Title    string
	Facts    string
	Intro    string
	Invite   string
	Link     string
	ImageURL string
	ImageAlt string
}

// Email drafts a campaign about an article. The context has to be about its
// store.
func Email(ctx context.Context, article models.Article) (models.MarketingCampaign, error) {
	n, err := newsOf(ctx, article)
	if err != nil {
		return models.MarketingCampaign{}, err
	}

	blocks := []models.Block{{Kind: models.BlockHeading, Text: n.Title}}
	if n.ImageURL != "" {
		blocks = append(blocks, models.Block{Kind: models.BlockImage, ImageURL: n.ImageURL, Text: n.ImageAlt, URL: n.Link})
	}
	for _, text := range []string{n.Facts, n.Intro} {
		if text != "" {
			blocks = append(blocks, models.Block{Kind: models.BlockText, Text: text})
		}
	}
	blocks = append(blocks, models.Block{Kind: models.BlockButton, Text: n.Invite, URL: n.Link})

	subject := cut(n.Title, longestSubject)
	campaign := models.MarketingCampaign{Name: subject, Subject: subject, Blocks: db.NewJSON(blocks)}

	return campaign, marketing.SaveCampaign(ctx, &campaign)
}

// Post drafts a post about an article for every account that is connected,
// planned for when the public can see it.
func Post(ctx context.Context, article models.Article) (models.SocialPost, error) {
	n, err := newsOf(ctx, article)
	if err != nil {
		return models.SocialPost{}, err
	}

	accounts, err := model.Query[models.SocialAccount]().WhereEq("store_id", store.From(ctx).ID).WhereNe("account", "").OrderBy("id").Get(ctx)
	if err != nil {
		return models.SocialPost{}, err
	}

	targets := make([]social.Target, len(accounts))
	for i, account := range accounts {
		targets[i] = social.Target{AccountID: account.ID}
	}

	said := slices.DeleteFunc([]string{n.Title, n.Facts, n.Intro}, func(text string) bool { return text == "" })
	post := models.SocialPost{Text: strings.Join(said, "\n\n"), Link: n.Link, LinkTitle: n.Title}
	if article.PublishedAt.After(date.Now(ctx)) {
		post.ScheduledAt = article.PublishedAt
	}

	// Networks only take pictures that Slate has itself...
	stored, err := images.Find(ctx, n.ImageURL)
	if err != nil {
		return post, err
	}
	if stored != nil {
		post.Images.V = []models.SocialImage{{URL: images.URL(*stored), Alt: n.ImageAlt}}
	}

	return post, social.Save(ctx, &post, targets)
}

// newsOf only reads what is published, so a draft can't slip out.
func newsOf(ctx context.Context, article models.Article) (news, error) {
	if article.PublishedRevisionID == nil {
		return news{}, &articles.Problem{Field: "article", Message: "Publish or schedule it first, so that the link works."}
	}

	text, err := model.Find[models.ArticleRevision](ctx, *article.PublishedRevisionID)
	if err != nil {
		return news{}, err
	}

	n := news{
		Title: text.Title, Intro: strings.TrimSpace(text.Summary), Invite: "Read more", Link: articles.Address(ctx, article),
		ImageURL: text.ImageURL, ImageAlt: text.ImageAlt,
	}
	if n.Intro == "" {
		n.Intro = opening(text.Body)
	}

	if article.Kind == models.ArticleEvent {
		n.Invite = "See the event"
		n.Facts, err = whenAndWhere(ctx, article)
	}

	return n, err
}

func whenAndWhere(ctx context.Context, article models.Article) (string, error) {
	event, err := events.Of(ctx, article.ID)
	if err != nil {
		return "", err
	}

	next, err := model.Query[models.EventDate]().WhereEq("event_id", event.ID).WhereNull("canceled_at").
		WhereRaw(models.UpcomingDateSQL, date.Now(ctx)).OrderBy("starts_at").OrderBy("id").First(ctx)
	if db.IsNotFound(err) {
		return "", &articles.Problem{Field: "article", Message: "This event has no dates left to tell people about."}
	}
	if err != nil {
		return "", err
	}

	facts := []string{when(event, next)}
	if place := strings.TrimPrefix(event.Place+", "+event.Address, ", "); place != "" {
		facts = append(facts, strings.TrimSuffix(place, ", "))
	}

	switch {
	case event.Admission != models.AdmissionTickets:
	case event.Price == 0:
		facts = append(facts, "Tickets are free")
	default:
		facts = append(facts, "Tickets: "+money.Format(event.Price, store.From(ctx).Currency))
	}

	return strings.Join(facts, "\n"), nil
}

// when is such as Friday, January 8, 6:00 PM to 9:00 PM, where the event is.
func when(event models.Event, d models.EventDate) string {
	const day, hour = "Monday, January 2", "3:04 PM"

	starts := d.StartsAt.In(event.Zone())
	text := starts.Format(day + ", " + hour)
	if d.EndsAt == nil {
		return text
	}

	ends := d.EndsAt.In(event.Zone())
	if starts.Format(time.DateOnly) == ends.Format(time.DateOnly) {
		return text + " to " + ends.Format(hour)
	}

	return text + " to " + ends.Format(day+", "+hour)
}

var (
	lineBreak = regexp.MustCompile(`<br\s*/?>`)
	paragraph = regexp.MustCompile(`(?s)<p[^>]*>(.*?)</p>`)
	tag       = regexp.MustCompile(`<[^>]*>`)
	gaps      = regexp.MustCompile(`\s+`)
)

// opening is the first paragraph that says something.
func opening(body string) string {
	for _, found := range paragraph.FindAllStringSubmatch(body, -1) {
		text := html.UnescapeString(tag.ReplaceAllString(lineBreak.ReplaceAllString(found[1], " "), ""))
		if text = strings.TrimSpace(gaps.ReplaceAllString(text, " ")); text != "" {
			return cut(text, longestIntro)
		}
	}

	return ""
}

// cut shortens a text between two words.
func cut(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}

	short := string(runes[:limit-1])
	if space := strings.LastIndex(short, " "); space > 0 {
		short = short[:space]
	}

	return strings.TrimRight(short, " ,.;:") + "…"
}
