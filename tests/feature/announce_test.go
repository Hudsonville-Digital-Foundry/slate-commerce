package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func lastCampaign(t testing.TB, client *laraveltest.Client) models.MarketingCampaign {
	t.Helper()
	campaign, err := model.Query[models.MarketingCampaign]().OrderByDesc("id").First(client.Context())
	must(t, err)

	return campaign
}

func said(campaign models.MarketingCampaign) string {
	parts := []string{}
	for _, block := range campaign.Blocks.V {
		parts = append(parts, strings.TrimSpace(block.Kind+": "+block.Text+" "+block.URL))
	}

	return strings.Join(parts, "\n")
}

func TestAPostIsAnnouncedAsItWasPublished(t *testing.T) {
	client := tests.New(t).FreezeSecond()
	_, account := connectBluesky(t, client)
	manager := signIn(client, models.RoleManager).WithoutRedirects()
	form := post("Hello world", "<h2>Hi</h2><p> </p><p>We&#39;re <b>open</b>.</p><p>Second</p>", false)
	manager.PostJSON("/admin/website/articles", form).AssertFound()
	path := "/admin/website/articles/" + text(newest(t, client).ID)

	manager.PostJSON(path+"/campaigns", nil).AssertInvalid("article")
	manager.PostJSON(path+"/social-posts", nil).AssertInvalid("article")
	client.AssertDatabaseCount("marketing_campaigns", 0)
	client.AssertDatabaseCount("social_posts", 0)

	form["publish"], form["published_at"] = true, date.Now(client.Context()).Add(time.Hour)
	manager.PutJSON(path, form).AssertFound()
	manager.PutJSON(path, post("Secret plans", "<p>Secret</p>", false)).AssertFound()

	manager.PostJSON(path+"/campaigns", nil).AssertRedirectContains("/admin/marketing/campaigns/")
	campaign := lastCampaign(t, client)
	want := "heading: Hello world\ntext: We're open.\nbutton: Read more http://localhost:8000/blog/hello-world"
	if got := said(campaign); campaign.Status != models.CampaignDraft || campaign.Subject != "Hello world" || got != want {
		t.Errorf("the %s email %q says\n%s", campaign.Status, campaign.Subject, got)
	}

	// The social post is planned for when people can read it, and waits for staff too...
	manager.PostJSON(path+"/social-posts", nil).AssertRedirectContains(socialPath)
	made := lastPost(t, client)
	if made.Status != models.PostDraft || made.Text != "Hello world\n\nWe're open." || made.Link != "http://localhost:8000/blog/hello-world" ||
		made.ScheduledAt == nil || !made.ScheduledAt.Equal(date.Now(client.Context()).Add(time.Hour)) ||
		len(made.Deliveries) != 1 || *made.Deliveries[0].SocialAccountID != account.ID {
		t.Errorf("the post is %+v", made)
	}

	signIn(client, models.RoleFulfillment).PostJSON(path+"/campaigns", nil).AssertForbidden()
}

func TestAnEventIsAnnouncedWithItsNextDate(t *testing.T) {
	client := tests.New(t).Freeze()
	client.TravelTo(time.Date(2027, 1, 6, 23, 0, 0, 0, time.UTC))
	event := addEvent(t, client, "Draft night", obj{"admission": "tickets", "price": 500, "repeats": "weekly"})
	manager := signIn(client, models.RoleManager).WithoutRedirects()
	path := "/admin/website/articles/" + text(event.ArticleID)

	announced := func(want string) {
		t.Helper()
		manager.PostJSON(path+"/campaigns", nil).AssertFound()
		if got := said(lastCampaign(t, client)); !strings.Contains(got, want) {
			t.Errorf("the email says\n%s\nwithout\n%s", got, want)
		}
	}

	announced("text: Friday, January 8, 6:00 PM to 10:00 PM\nBack room, 1 Main St\nTickets: 5.00 USD\ntext: Bring a deck\nbutton: See the event http://localhost:8000/events/draft-night")
	manager.PostJSON("/admin/events/dates/"+text(event.Dates[0].ID)+"/cancellation", nil).AssertFound()
	announced("Friday, January 15, 6:00 PM")

	once := addEvent(t, client, "One time", nil)
	client.Travel(100 * time.Hour)
	signIn(client, models.RoleManager).PostJSON("/admin/website/articles/"+text(once.ArticleID)+"/social-posts", nil).AssertInvalid("article")
}
