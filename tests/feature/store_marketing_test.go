package feature_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func wants(t testing.TB, ctx context.Context, email string, want bool) {
	t.Helper()

	got, err := marketing.Subscribed(ctx, email)
	must(t, err)
	if got != want {
		t.Errorf("%s gets emails: %v, want %v", email, got, want)
	}
}

func TestPeopleAgreeToEachStoresEmails(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	second, there := secondStore(t, client)
	marketingSettings(t, there, db.Values{"signup_form": true, "signup_text": "News about sodas"})

	client.GetJSON(api+"/store").AssertJSONPath("signup_text", nil)
	client.PostJSON(api+"/signups", obj{"email": "robin@example.com"}).AssertInvalid("email")
	client.GetJSON(sodas+api+"/store").AssertJSONPath("signup_text", "News about sodas")
	client.PostJSON(sodas+api+"/signups", obj{"email": "robin@example.com"}).AssertNoContent()

	signup, err := model.Query[models.MarketingSignup]().First(ctx)
	must(t, err)
	sent.AssertSent(func(c marketing.Confirmation, email *mail.Email) bool {
		return c.Store == "Craft Sodas" && strings.Contains(email.Text, sodas+"/email-signup/"+signup.Token) &&
			email.From.Email == "hello@sodas.example.com" && email.ReplyTo[0].Email == "help@sodas.example.com"
	})
	client.Get(sodas+"/email-signup/"+signup.Token).AssertProp("store.name", "Craft Sodas")
	client.Post(sodas+"/email-signup/"+signup.Token, url.Values{})
	client.AssertDatabaseHas("marketing_consents", db.Values{"email": "robin@example.com", "store_id": second.ID, "source": "signup"})
	wants(t, there, "robin@example.com", true)
	wants(t, ctx, "robin@example.com", false)

	// Leaving one store's list says nothing about the other's...
	must(t, marketing.Subscribe(ctx, "robin@example.com", marketing.SourceAccount, ""))
	must(t, marketing.Unsubscribe(there, "robin@example.com", marketing.SourceEmail))
	wants(t, there, "robin@example.com", false)
	wants(t, ctx, "robin@example.com", true)

	robin := customer(t, client, "robin@example.com")
	robin.GetJSON(api+"/account").AssertJSONPath("accepts_marketing", true)
	robin.GetJSON(sodas+api+"/account").AssertJSONPath("accepts_marketing", false)
	robin.PutJSON(sodas+api+"/account", obj{"accepts_marketing": true}).AssertJSONPath("accepts_marketing", true)

	page := "/admin/customers/" + text(customerByEmail(t, ctx, "robin@example.com").ID)
	manager := signIn(client.NewBrowser(), models.RoleManager)
	manager.WithoutRedirects().PutJSON(page+"/subscription", obj{"store_id": models.FirstStore, "subscribed": false}).AssertFound()
	manager.PutJSON(page+"/subscription", obj{"store_id": 99, "subscribed": false}).AssertInvalid("store_id")
	manager.Get(page).AssertProp("subscriptions.0.suppression", "unsubscribed").AssertProp("subscriptions.0.subscribed", false).
		AssertProp("subscriptions.1.store", "Craft Sodas").AssertProp("subscriptions.1.subscribed", true)

	// ...but nobody who complained hears from any store, until they take it back
	// in one.
	must(t, marketing.Suppress(ctx, "robin@example.com", models.SuppressedComplained))
	wants(t, there, "robin@example.com", false)
	client.AssertDatabaseHas("marketing_consents", db.Values{"store_id": second.ID, "granted": false, "source": "complaint"})
	must(t, marketing.Subscribe(there, "robin@example.com", marketing.SourceAccount, ""))
	wants(t, there, "robin@example.com", true)
	reason, err := marketing.Suppression(ctx, "robin@example.com")
	must(t, err)
	if reason != models.SuppressedUnsubscribed {
		t.Errorf("in the first store they are %q", reason)
	}
}

func TestImportedCustomersAgreedToOneStore(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	_, there := secondStore(t, client)
	file := "First Name,Last Name,Email,Accepts Email Marketing\nRobin,Smith,robin@example.com,yes\n"

	_, err := importer.Run(there, importer.Customers, "customers.csv", strings.NewReader(file))
	must(t, err)
	wants(t, there, "robin@example.com", true)
	wants(t, ctx, "robin@example.com", false)
}

func TestACampaignOnlyReachesItsStore(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	second, there := secondStore(t, client)
	half := priceList(t, ctx, models.PriceList{Name: "Half", PercentOff: 5000})
	must(t, model.Update(ctx, &second, db.Values{"price_list_id": half.ID}))
	cola, puzzle := sell(t, there, "Cola", 300, 5), sell(t, ctx, "Puzzle", 2000, 5)
	offerIn(t, ctx, cola, models.FirstStore, second.ID)
	subscribers(t, ctx, "gamer@example.com")
	subscribers(t, there, "drinker@example.com")
	marketingSettings(t, there, db.Values{"postal_address": "2 Soda St", "product_path": "/drinks/{handle}"})

	manager := signIn(client.NewBrowser(), models.RoleManager).WithoutRedirects().WithHeader("X-Store", text(second.ID))
	manager.PostJSON("/admin/marketing/segments", obj{"name": "New", "conditions": []obj{{"field": "customer_since", "operator": "within", "value": "9"}}}).AssertFound()
	segment, err := model.Query[models.MarketingSegment]().First(ctx)
	must(t, err)
	manager.PostJSON("/admin/marketing/campaigns", obj{
		"name": "Summer", "subject": "Cold sodas", "marketing_segment_id": segment.ID,
		"blocks": []obj{{"kind": "product", "product_id": cola.ProductID}, {"kind": "product", "product_id": puzzle.ProductID}},
	}).AssertFound()
	made, err := model.Query[models.MarketingCampaign]().First(ctx)
	must(t, err)
	if segment.StoreID != second.ID || made.StoreID != second.ID {
		t.Fatalf("the segment is in store %d, and the campaign in store %d", segment.StoreID, made.StoreID)
	}

	// It stays the second store's campaign, whichever store staff work on now...
	at := "/admin/marketing/campaigns/" + text(made.ID)
	manager.WithHeader("X-Store", "1").PostJSON(at+"/schedule", obj{}).AssertFound()
	manager.Get("/admin/marketing/campaigns?store=1").AssertPropCount("campaigns.data", 0)
	manager.Get("/admin/marketing?store=1").AssertProp("subscribers", 1).AssertProp("segments", 0)
	manager.Get("/admin/marketing/settings?store=1").AssertProp("settings.postal_address", "")
	manager.Get("/admin/marketing?store="+text(second.ID)).AssertProp("segments", 1)
	manager.Get("/admin/marketing/settings").AssertProp("settings.postal_address", "2 Soda St")

	// The preview looks like the store that sends it...
	manager.GetJSON(at + "/preview").AssertOK().AssertSee(second.Name).AssertDontSee(store.First(client.Context()).Name)

	work(t, client, 0)
	sent.AssertSentTimes[marketing.Newsletter](1)
	message := lastMessage(t, client.Context())
	sent.AssertSent(func(n marketing.Newsletter, email *mail.Email) bool {
		return email.HasTo("drinker@example.com") && email.From.Email == "hello@sodas.example.com" && n.Store == "Craft Sodas" &&
			strings.Contains(email.HTML, "2 Soda St") && strings.Contains(email.HTML, "$1.50") && !strings.Contains(email.HTML, "Puzzle") &&
			email.Headers["List-Unsubscribe"] == "<"+sodas+"/api/email/"+message.Token+"/unsubscribe>"
	})
	client.WithoutRedirects().Get(sodas + "/email/" + message.Token + "/links/0").AssertRedirect(sodas + "/drinks/cola")

	// Someone may open the link at the other address...
	must(t, marketing.Subscribe(ctx, "drinker@example.com", marketing.SourceAccount, ""))
	client.PostJSON("/api/email/"+message.Token+"/unsubscribe", obj{}).AssertNoContent()
	wants(t, there, "drinker@example.com", false)
	wants(t, ctx, "drinker@example.com", true)
}

func TestEachStoreHasItsOwnAutomaticEmails(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	second, there := secondStore(t, client)
	cola := sell(t, there, "Cola", 300, 0)
	offerIn(t, ctx, cola, models.FirstStore, second.ID)
	must(t, addDiscount(ctx, models.Discount{Kind: models.DiscountPercentage, Value: 1000, Active: true}, "GAMES10"))

	signIn(client.NewBrowser(), models.RoleManager).Get("/admin/marketing?store="+text(second.ID)).
		AssertPropCount("flows", 8).AssertProp("flows.0.kind", "abandoned_cart").AssertProp("flows.0.active", false)
	welcome := switchOn(t, there, models.FlowWelcome, models.AudienceSubscribers)
	switchOn(t, there, models.FlowBackInStock, models.AudienceSubscribers)
	carts := switchOn(t, there, models.FlowAbandonedCart, models.AudienceSubscribers)

	step := welcome.Steps[0]
	step.DiscountCode = "GAMES10"
	if err := marketing.SaveStep(there, welcome, step); err == nil {
		t.Error("an email can offer the code of another store")
	}

	client.GetJSON(api+"/store").AssertJSONPath("stock_alerts", false)
	client.PostJSON(api+"/stock-alerts", obj{"email": "robin@example.com", "variant_id": cola.ID}).AssertInvalid("email")
	client.PostJSON(sodas+api+"/stock-alerts", obj{"email": "robin@example.com", "variant_id": cola.ID}).AssertNoContent()
	restock(t, client, cola.ID, 9, "delivery")

	client.Travel(time.Minute)
	must(t, marketing.Subscribe(client.Context(), "gamer@example.com", marketing.SourceSignup, ""))
	there, err := store.On(client.Context(), second.ID)
	must(t, err)
	must(t, marketing.Subscribe(there, "robin@example.com", marketing.SourceSignup, ""))
	work(t, client, time.Minute)

	sent.AssertSentTimes[marketing.Email](2)
	for _, subject := range []string{"Thanks for signing up", "Cola is back in stock"} {
		sent.AssertSent(func(m marketing.Email, email *mail.Email) bool {
			return m.Subject == subject && email.HasTo("robin@example.com") && m.Store == "Craft Sodas" && email.From.Email == "hello@sodas.example.com"
		})
	}

	// A cart in one store is only that store's business
	for _, host := range []string{"", sodas} {
		cart := client.PostJSON(host+api+"/carts", obj{}).AssertCreated().JSON[obj]()["token"].(string)
		client.PostJSON(host+api+"/carts/"+cart+"/items", obj{"variant_id": cola.ID, "quantity": 1}).AssertOK()
		client.PutJSON(host+api+"/carts/"+cart+"/contact", obj{"email": "cart@example.com", "accepts_marketing": true}).AssertOK()
	}
	work(t, client, time.Duration(carts.Steps[0].DelayMinutes+1)*time.Minute)
	sent.AssertSentTimes[marketing.Email](3)
	message := lastMessage(t, client.Context())
	if message.StoreID != second.ID || message.Email != "cart@example.com" {
		t.Errorf("the reminder is from store %d to %s", message.StoreID, message.Email)
	}
	client.WithoutRedirects().Get(sodas + "/email/" + message.Token + "/go").AssertRedirectContains(sodas + "/checkout/")
}

func TestEachStorePostsOnItsOwnAccounts(t *testing.T) {
	client := tests.New(t).Freeze().WithoutRedirects()
	second, _ := secondStore(t, client)
	fake, games := connectBluesky(t, client, httpclienttest.JSON(obj{"uri": "at://did:plc:1/app.bsky.feed.post/1"}))
	owner := signIn(client, models.RoleOwner).WithHeader("X-Store", text(second.ID))

	// The same account can be connected to both...
	owner.PostJSON(socialPath+"/accounts", obj{"network": "bluesky", "settings": obj{"handle": "shop.bsky.social", "password": "app-password"}}).AssertFound()
	account, err := model.Query[models.SocialAccount]().WhereEq("store_id", second.ID).First(client.Context())
	must(t, err)

	post := obj{"text": "Cold sodas", "link": sodas + "/products/cola", "action": "now", "accounts": []obj{{"id": games.ID}}}
	owner.PostJSON(socialPath+"/posts", post).AssertInvalid("accounts")
	post["accounts"] = []obj{{"id": account.ID}}
	owner.PostJSON(socialPath+"/posts", post).AssertFound()

	month := date.Now(client.Context()).UTC().Format("2006-01")
	owner.Get(socialPath+"?month="+month+"&store=1").AssertPropCount("posts", 0).AssertPropCount("accounts", 1)
	owner.Get(socialPath+"?month="+month+"&store="+text(second.ID)).AssertPropCount("posts", 1).AssertPropCount("accounts", 1)

	goSocial(t, client, 0)
	client.AssertDatabaseHas("social_posts", db.Values{"store_id": second.ID, "status": "posted"})
	if sent := sentTo(fake, "putRecord"); len(sent) != 1 || !strings.Contains(string(sent[0].Body), "utm_source=bluesky") {
		t.Error("the link to the second store doesn't say where visitors came from")
	}
}

func TestAStoreWithOnlySwitchedOffEmailsCanBeDeleted(t *testing.T) {
	client := tests.New(t)
	second, _ := secondStore(t, client)
	owner := signIn(client, models.RoleOwner).WithoutRedirects()

	owner.Get("/admin/marketing?store=" + text(second.ID)).AssertOK()
	owner.DeleteJSON("/admin/stores/" + text(second.ID)).AssertFound()
	client.AssertDatabaseCount("marketing_flows", 7)
}

func TestAWaitingCampaignChecksEveryoneAgainBeforeSending(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "resend", "RESEND_API_KEY": "re_1"})).Freeze()
	ctx := client.Context()
	busy, delivered := true, 0
	httpclienttest.New(client).PreventStrayRequests().Respond("api.resend.com/emails", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
		if busy {
			return httpclienttest.JSON(obj{"message": "Too many requests"}).WithStatus(429)
		}
		delivered++

		return httpclienttest.JSON(obj{"id": "1"})
	}))
	_, there := secondStore(t, client)
	emails := []string{"stays@example.com", "leaves@example.com", "bounces@example.com", "complains@example.com", "imported@example.com"}
	subscribers(t, ctx, emails...)
	subscribers(t, there, emails...)
	made := campaign(t, there)
	must(t, marketing.Schedule(there, made.ID, nil))

	// It is on its way when the provider asks to wait, and then people change
	// their minds...
	work(t, client, 0)
	busy = false
	client.AssertDatabaseCount("marketing_messages", len(emails))
	must(t, marketing.Unsubscribe(there, "leaves@example.com", marketing.SourceEmail))
	must(t, marketing.Suppress(ctx, "bounces@example.com", models.SuppressedBounced))
	must(t, marketing.Suppress(ctx, "complains@example.com", models.SuppressedComplained))
	_, err := marketing.SetAgreed(there, "imported@example.com", false)
	must(t, err)
	must(t, marketing.Unsubscribe(ctx, "stays@example.com", marketing.SourceEmail))

	work(t, client, 2*time.Minute)
	if delivered != 1 {
		t.Errorf("%d emails went out", delivered)
	}
	client.AssertDatabaseHas("marketing_messages", db.Values{"email": "stays@example.com", "status": "sent"})
	for _, email := range emails[1:] {
		client.AssertDatabaseHas("marketing_messages", db.Values{"email": email, "status": "skipped"})
	}
}
