package feature_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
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

	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func marketingSettings(t testing.TB, ctx context.Context, values db.Values) {
	t.Helper()

	_, _, err := model.UpdateOrCreate[models.MarketingSettings](ctx, db.Values{"store_id": store.From(ctx).ID}, values)
	must(t, err)
}

func subscribers(t testing.TB, ctx context.Context, emails ...string) {
	t.Helper()

	for _, email := range emails {
		must(t, marketing.Subscribe(ctx, email, marketing.SourceStaff, ""))
	}
}

func campaign(t testing.TB, ctx context.Context, blocks ...models.Block) models.MarketingCampaign {
	t.Helper()
	marketingSettings(t, ctx, db.Values{"postal_address": "1 Main St"})

	if len(blocks) == 0 {
		blocks = []models.Block{{Kind: models.BlockText, Text: "Hello"}}
	}

	made := models.MarketingCampaign{Name: "Spring", Subject: "Spring is here", Blocks: db.JSON[[]models.Block]{V: blocks}}
	must(t, marketing.SaveCampaign(ctx, &made))

	return made
}

func TestACampaignReachesSubscribersAndBringsOrders(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	shirt := sell(t, ctx, "Shirt", 2500, 5)
	subscribers(t, ctx, "shopper@example.com", "gone@example.com", "other@example.com")
	must(t, marketing.Unsubscribe(ctx, "gone@example.com", marketing.SourceEmail))
	_, err := db.Exec(ctx, "update customers set first_name = 'Robin' where email = 'shopper@example.com'")
	must(t, err)

	spring := campaign(
		t, ctx,
		models.Block{Kind: models.BlockHeading, Text: "Hi {first_name|there}"},
		models.Block{Kind: models.BlockProduct, ProductID: shirt.ProductID},
		models.Block{Kind: models.BlockButton, Text: "Shop", URL: "https://corner.shop/sale"},
	)
	at := date.Now(ctx).Add(time.Hour)
	must(t, marketing.Schedule(ctx, spring.ID, &at))

	work(t, client, 59*time.Minute)
	sent.AssertSentTimes[marketing.Newsletter](0)
	work(t, client, time.Minute)
	must(t, client.Tick("marketing"))
	sent.AssertSentTimes[marketing.Newsletter](2)
	client.AssertDatabaseHas("marketing_campaigns", db.Values{"id": spring.ID, "status": "sent", "recipients": 2})

	message, err := model.Query[models.MarketingMessage]().WhereEq("email", "shopper@example.com").First(client.Context())
	must(t, err)
	link := "/email/" + message.Token
	sent.AssertSent(func(_ marketing.Newsletter, email *mail.Email) bool {
		return email.HasTo("shopper@example.com") && strings.Contains(email.HTML, "Hi Robin") && strings.Contains(email.HTML, "Shirt") &&
			strings.Contains(email.HTML, link+"/products/"+strconv.FormatInt(shirt.ProductID, 10)) && strings.Contains(email.Text, link+"/unsubscribe") &&
			strings.Contains(email.HTML, "1 Main St") && email.Headers["List-Unsubscribe"] != ""
	})
	sent.AssertSent(func(_ marketing.Newsletter, email *mail.Email) bool {
		return email.HasTo("other@example.com") && strings.Contains(email.HTML, "Hi there")
	})

	browser := client.WithoutRedirects()
	browser.Get(link + "/products/" + strconv.FormatInt(shirt.ProductID, 10)).AssertRedirectContains("/products/shirt")
	// Emails from before the designer have this one...
	browser.Get(link + "/links/1").AssertRedirectContains("/products/shirt")
	browser.Get(link + "/links/2").AssertRedirect("https://corner.shop/sale")
	browser.Get(link + "/links/99").AssertRedirect("http://localhost:8000")

	client.Travel(24 * time.Hour)
	pay(client, place(t, client, newCart(t, client, shirt.ID, 1), 2500), "yes")
	client.Get("/checkout/orders/"+onlyOrder(t, client.Context()).Token).AssertProp("order.payment_status", "paid")
	must(t, client.Tick("deliver-events"))

	results, err := marketing.ResultsOfCampaigns(client.Context(), []int64{spring.ID})
	must(t, err)
	if len(results) != 1 || results[0].Sent != 2 || results[0].Clicked != 1 || results[0].Orders != 1 || results[0].Sales != 2500 {
		t.Fatalf("results: %+v", results)
	}
}

func TestStoppingACampaign(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	subscribers(t, ctx, "a@example.com")

	spring := campaign(t, ctx)
	at := date.Now(ctx).Add(time.Hour)
	must(t, marketing.Schedule(ctx, spring.ID, &at))
	if marketing.Schedule(ctx, spring.ID, &at) == nil || marketing.SaveCampaign(ctx, &spring) == nil {
		t.Fatal("a scheduled campaign was changed")
	}
	must(t, marketing.Cancel(ctx, spring.ID))
	work(t, client, 2*time.Hour)
	client.AssertDatabaseHas("marketing_campaigns", db.Values{"id": spring.ID, "status": "draft"})

	// A sale may be over when the server comes back...
	at = date.Now(client.Context()).Add(time.Hour)
	must(t, marketing.Schedule(client.Context(), spring.ID, &at))
	work(t, client, 26*time.Hour)
	client.AssertDatabaseHas("marketing_campaigns", db.Values{"id": spring.ID, "status": "draft"})
	client.AssertDatabaseMissing("marketing_campaigns", db.Values{"id": spring.ID, "problem": ""})
	sent.AssertSentTimes[marketing.Newsletter](0)
}

func TestABusyProviderPausesACampaign(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "resend", "RESEND_API_KEY": "re_1"})).Freeze()
	ctx := client.Context()
	calls := 0
	httpclienttest.New(client).PreventStrayRequests().Respond("api.resend.com/emails", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
		calls++
		if calls == 2 {
			return httpclienttest.JSON(obj{"message": "Too many requests"}).WithStatus(429)
		}

		return httpclienttest.JSON(obj{"id": "1"})
	}))
	subscribers(t, ctx, "a@example.com", "b@example.com", "c@example.com")
	spring := campaign(t, ctx)
	must(t, marketing.Schedule(ctx, spring.ID, nil))

	must(t, client.Tick("marketing"))
	if calls != 2 {
		t.Fatalf("calls: %d", calls)
	}
	client.AssertDatabaseHas("marketing_messages", db.Values{"email": "b@example.com", "status": "queued", "attempts": 0})
	client.AssertDatabaseHas("marketing_campaigns", db.Values{"id": spring.ID, "status": "sending"})

	work(t, client, 61*time.Second)
	if calls != 4 {
		t.Fatalf("calls: %d", calls)
	}
	client.AssertDatabaseHas("marketing_campaigns", db.Values{"id": spring.ID, "status": "sent"})

	copied := campaign(t, client.Context())
	must(t, marketing.Schedule(client.Context(), copied.ID, nil))
	calls = 0
	must(t, client.Tick("marketing"))
	must(t, marketing.Cancel(client.Context(), copied.ID))
	work(t, client, time.Hour)
	if calls != 2 {
		t.Fatalf("a stopped campaign went on: %d", calls)
	}
	client.AssertDatabaseHas("marketing_messages", db.Values{"marketing_campaign_id": copied.ID, "email": "c@example.com", "status": "skipped"})
}

func TestSegments(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	shirt := sell(t, ctx, "Shirt", 2500, 50)
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	pay(client, place(t, client, newCart(t, client, shirt.ID, 2), 5000), "yes")
	client.Get("/checkout/orders/" + onlyOrder(t, ctx).Token)
	subscribers(t, ctx, "shopper@example.com", "never@example.com")
	_, err := db.Exec(ctx, `update customers set tags = '["VIP"]' where email = 'never@example.com'`)
	must(t, err)
	client.Travel(48 * time.Hour)

	for _, test := range []struct {
		field, operator, value string
		people                 int64
	}{
		{"orders", "at_least", "1", 1},
		{"orders", "at_most", "0", 1},
		{"spent", "at_least", "5000", 1},
		{"spent", "at_least", "5001", 0},
		{"last_order", "within", "3", 1},
		{"last_order", "before", "1", 1},
		{"last_order", "before", "3", 0},
		{"customer_since", "within", "3", 2},
		{"product", "is", text(shirt.ProductID), 1},
		{"product", "is_not", text(shirt.ProductID), 1},
		{"country", "is", "US", 1},
		{"country", "is_not", "us", 1},
		{"tag", "is", "vip", 1},
		{"tag", "is_not", "vip", 1},
	} {
		people, err := marketing.Count(client.Context(), []models.Condition{{Field: test.field, Operator: test.operator, Value: test.value}})
		must(t, err)
		if people != test.people {
			t.Errorf("%+v has %d people", test, people)
		}
	}

	for _, bad := range []models.Condition{{}, {Field: "orders", Operator: "is", Value: "1"}, {Field: "orders", Operator: "at_least", Value: "x"}, {Field: "country", Operator: "is", Value: "USA"}} {
		if _, err := marketing.Count(client.Context(), []models.Condition{bad}); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
}

func TestStaffWriteCampaigns(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	shirt := sell(t, ctx, "Shirt", 2500, 5)
	subscribers(t, ctx, "a@example.com")

	signIn(client.NewBrowser(), models.RoleFulfillment).Get("/admin/marketing/campaigns").AssertForbidden()
	manager := signIn(client, models.RoleManager)

	manager.PostJSON("/admin/marketing/segments", obj{"name": "Fans", "conditions": []obj{}}).AssertInvalid("conditions")
	conditions := []obj{{"field": "product", "operator": "is_not", "value": text(shirt.ProductID)}}
	manager.PostJSON("/admin/marketing/segments/counts", obj{"conditions": conditions}).AssertJSONPath("people", float64(1))
	manager.PostJSON("/admin/marketing/segments", obj{"name": "Fans", "conditions": conditions}).AssertRedirectContains("")
	manager.Get("/admin/marketing/segments").AssertOK().AssertInertia("Admin/Marketing/Segments").AssertProp("products."+text(shirt.ProductID), "Shirt")
	fans, err := model.Query[models.MarketingSegment]().First(ctx)
	must(t, err)

	manager.PostJSON("/admin/marketing/campaigns", obj{"name": "Sale", "blocks": []obj{{"kind": "heading"}}}).AssertRedirectContains("/admin/marketing/campaigns/")
	sale, err := model.Query[models.MarketingCampaign]().First(ctx)
	must(t, err)
	path := "/admin/marketing/campaigns/" + text(sale.ID)
	manager.Get(path).AssertOK().AssertInertia("Admin/Marketing/Campaign")

	form := obj{"name": "Sale", "subject": "All shirts", "marketing_segment_id": fans.ID, "blocks": []obj{{"kind": "button", "text": "Go", "url": "javascript:alert(1)"}}}
	manager.PutJSON(path, form).AssertInvalid("blocks")
	form["blocks"] = []obj{{"kind": "product", "product_id": shirt.ProductID}, {"kind": "heading"}}
	manager.PutJSON(path, form).AssertRedirectContains("")
	manager.PostJSON(path+"/schedule", obj{}).AssertInvalid("campaign")
	marketingSettings(t, ctx, db.Values{"postal_address": "1 Main St"})
	manager.PostJSON(path+"/schedule", obj{}).AssertInvalid("blocks")
	form["blocks"] = []obj{{"kind": "product", "product_id": shirt.ProductID}}
	manager.PutJSON(path, form).AssertRedirectContains("")
	manager.PostJSON(path+"/schedule", obj{"scheduled_at": "2020-01-01T00:00:00Z"}).AssertInvalid("scheduled_at")

	manager.PostJSON("/admin/marketing/previews", form).AssertOK().AssertSee("Shirt")
	manager.GetJSON("/admin/marketing/products?search=shi").AssertJSONPath("0.title", "Shirt")
	manager.Post(path+"/tests", nil).AssertRedirectContains("")
	sent.AssertSent(func(n marketing.Newsletter, _ *mail.Email) bool { return n.Subject == "Test: All shirts" })

	manager.Delete("/admin/marketing/segments/" + text(fans.ID)).AssertInvalid("segment")
	manager.PostJSON(path+"/schedule", obj{}).AssertRedirectContains("")
	must(t, client.Tick("marketing"))
	manager.Get(path).AssertOK().AssertInertia("Admin/Marketing/CampaignResults").AssertProp("campaign.status", "sent")
	manager.Delete(path).AssertInvalid("campaign")
	manager.GetJSON(path + "/preview").AssertOK().AssertSee("Shirt")
	manager.Post(path+"/copies", nil).AssertRedirectContains("/admin/marketing/campaigns/")
	client.AssertDatabaseHas("marketing_campaigns", db.Values{"name": "Copy of Sale", "status": "draft", "marketing_segment_id": fans.ID})
	manager.Get("/admin/marketing/campaigns").AssertOK().AssertInertia("Admin/Marketing/Campaigns")

	_, err = db.Exec(ctx, "delete from marketing_campaigns where status = 'draft'")
	must(t, err)
	manager.Delete("/admin/marketing/segments/" + text(fans.ID)).AssertRedirectContains("")
	client.AssertDatabaseEmpty("marketing_segments")
}

func TestSigningUpOnTheStorefront(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	form := obj{"email": "New@Example.com"}

	client.GetJSON("/api/storefront/store").AssertJSONPath("signup_text", nil)
	client.PostJSON("/api/storefront/signups", form).AssertInvalid("email")
	marketingSettings(t, ctx, db.Values{"signup_form": true, "signup_text": "News, please"})
	client.GetJSON("/api/storefront/store").AssertJSONPath("signup_text", "News, please")

	client.PostJSON("/api/storefront/signups", form).AssertNoContent()
	client.PostJSON("/api/storefront/signups", form).AssertNoContent()
	sent.AssertSentTimes[marketing.Confirmation](1)
	client.AssertDatabaseEmpty("customers")

	signup, err := model.Query[models.MarketingSignup]().First(ctx)
	must(t, err)
	page := "/email-signup/" + signup.Token
	client.Get(page).AssertOK().AssertInertia("Email/Signup").AssertProp("wording", "News, please").AssertProp("done", false)
	client.AssertDatabaseEmpty("customers")

	client.From(page).WithoutRedirects().Post(page, url.Values{}).AssertRedirect(page)
	client.AssertDatabaseHas("customers", db.Values{"email": "new@example.com", "accepts_marketing": true})
	client.AssertDatabaseHas("marketing_consents", db.Values{"email": "new@example.com", "source": "signup", "wording": "News, please"})

	// The old link doesn't undo that they unsubscribed...
	must(t, marketing.Unsubscribe(ctx, "new@example.com", marketing.SourceEmail))
	client.Post(page, url.Values{})
	client.AssertDatabaseHas("customers", db.Values{"email": "new@example.com", "accepts_marketing": false})

	// ...but signing up again does
	client.Travel(11 * time.Minute)
	client.PostJSON("/api/storefront/signups", form).AssertNoContent()
	sent.AssertSentTimes[marketing.Confirmation](2)
	client.Post(page, url.Values{})
	client.AssertDatabaseHas("customers", db.Values{"email": "new@example.com", "accepts_marketing": true})
	client.AssertDatabaseEmpty("email_suppressions")

	client.Travel(time.Hour)
	client.PostJSON("/api/storefront/signups", obj{"email": "late@example.com"}).AssertNoContent()
	late, err := model.Query[models.MarketingSignup]().WhereEq("email", "late@example.com").First(client.Context())
	must(t, err)
	client.Travel(8 * 24 * time.Hour)
	client.Get("/email-signup/"+late.Token).AssertProp("expired", true)
	client.Post("/email-signup/"+late.Token, url.Values{})
	client.AssertDatabaseMissing("customers", db.Values{"email": "late@example.com"})
	client.Travel(30 * 24 * time.Hour)
	must(t, marketing.Prune(client.Context()))
	client.AssertDatabaseCount("marketing_signups", 1)
}

func TestTheMailProviderReportsBounces(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	subscribers(t, ctx, "a@example.com", "b@example.com", "c@example.com")
	key := []byte("a secret of the store")
	secret := "whsec_" + base64.StdEncoding.EncodeToString(key)

	tell := func(at time.Time, body string) int {
		stamp := strconv.FormatInt(at.Unix(), 10)
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte("msg_1." + stamp + "." + body))

		return client.WithHeader("svix-id", "msg_1").WithHeader("svix-timestamp", stamp).
			WithHeader("svix-signature", "v1,bm9wZQ== v1,"+base64.StdEncoding.EncodeToString(mac.Sum(nil))).
			PostJSON("/api/webhooks/email/resend", json.RawMessage(body)).Status
	}
	now := date.Now(ctx)
	bounce := `{"type":"email.bounced","data":{"to":["a@example.com"],"bounce":{"type":"Permanent"}}}`

	if status := tell(now, bounce); status != 404 {
		t.Fatalf("without a secret: %d", status)
	}

	owner := signIn(client.NewBrowser(), models.RoleOwner)
	owner.PutJSON("/admin/email/webhook", obj{"webhook_secret": "nope"}).AssertInvalid("webhook_secret")
	// Whoever has two accounts enters the secrets of both...
	owner.PutJSON("/admin/email/webhook", obj{"webhook_secret": "whsec_b3RoZXI=  " + secret}).AssertRedirectContains("")

	if status := tell(now.Add(-10*time.Minute), bounce); status != 400 {
		t.Fatalf("an old webhook: %d", status)
	}
	client.PostJSON("/api/webhooks/email/resend", obj{}).AssertStatus(400)

	for _, body := range []string{
		bounce,
		`{"type":"email.bounced","data":{"to":["b@example.com"],"bounce":{"type":"Temporary"}}}`,
		`{"type":"email.complained","data":{"to":["C@example.com"]}}`,
		`{"type":"email.suppressed","data":{"to":["c@example.com"]}}`,
		`{"type":"email.delivered","data":{"to":["b@example.com"]}}`,
	} {
		if status := tell(now, body); status != 204 {
			t.Fatalf("%s: %d", body, status)
		}
	}
	client.AssertDatabaseCount("email_suppressions", 3)
	client.AssertDatabaseHas("email_suppressions", db.Values{"email": "a@example.com", "reason": "bounced"})
	client.AssertDatabaseHas("email_suppressions", db.Values{"email": "c@example.com", "reason": "complained"})
	client.AssertDatabaseHas("marketing_consents", db.Values{"email": "c@example.com", "granted": false, "source": "complaint"})

	// Staff can say that a mailbox works again, but not that someone didn't complain...
	for _, email := range []string{"a@example.com", "c@example.com"} {
		customer, err := model.Query[models.Customer]().WhereEq("email", email).First(ctx)
		must(t, err)
		owner.PutJSON("/admin/customers/"+text(customer.ID)+"/subscription", obj{"store_id": 1, "subscribed": true})
	}
	client.AssertDatabaseCount("email_suppressions", 2)
	client.AssertDatabaseHas("customers", db.Values{"email": "c@example.com", "accepts_marketing": false})

	// Their owner can, in their account
	must(t, marketing.Subscribe(ctx, "c@example.com", marketing.SourceAccount, ""))
	client.AssertDatabaseEmpty("email_suppressions")
}

func TestDesigningACampaign(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	mug, bowl := sell(t, ctx, "Mug", 900, 5), sell(t, ctx, "Bowl", 1200, 5)
	subscribers(t, ctx, "shopper@example.com")
	_, err := db.Exec(ctx, "update customers set first_name = 'R<b>' where email = 'shopper@example.com'")
	must(t, err)

	made := campaign(
		t, ctx,
		models.Block{ID: "a", Kind: models.BlockText, HTML: `<p onclick="x()">Hi <strong>{first_name|there}</strong><script>x()</script>, <a href="/sale">look</a> or <a href="mailto:us@example.com">write</a></p>`},
		models.Block{ID: "b", Kind: models.BlockProduct, ProductIDs: []int64{bowl.ProductID, mug.ProductID}, PerRow: 3, Button: "Buy it"},
		models.Block{ID: "c", Kind: models.BlockColumns, Tone: models.ToneButton, Columns: [][]models.Block{
			{{ID: "d", Kind: models.BlockHeading, Text: "Left"}},
			{{ID: "e", Kind: models.BlockButton, Text: "Right", URL: "https://corner.shop/right"}},
		}},
		models.Block{ID: "f", Kind: models.BlockProduct, Source: models.ProductsNewest, Count: 1},
	)
	must(t, marketing.Schedule(ctx, made.ID, nil))
	must(t, client.Tick("marketing"))

	message, err := model.Query[models.MarketingMessage]().WhereEq("email", "shopper@example.com").First(ctx)
	must(t, err)
	link := "/email/" + message.Token
	sent.AssertSent(func(_ marketing.Newsletter, email *mail.Email) bool {
		for _, wanted := range []string{
			"R&lt;b&gt;</strong>", link + "/links/4", "mailto:us@example.com", "Buy it", "Left", link + "/links/5", link + "/products/" + strconv.FormatInt(mug.ProductID, 10),
		} {
			if !strings.Contains(email.HTML, wanted) {
				t.Errorf("the email has no %q", wanted)
			}
		}
		// Dark mode must not change a button on a background that stays...
		if strings.Contains(email.HTML, `class="button-cell"`) {
			t.Error("the button in the columns changes its color without its background")
		}
		for _, unwanted := range []string{"onclick", "x()", "data-block", "data-column"} {
			if strings.Contains(email.HTML, unwanted) {
				t.Errorf("the email has %q", unwanted)
			}
		}

		return strings.Index(email.HTML, "Bowl") < strings.Index(email.HTML, "Mug") && strings.Count(email.HTML, "Bowl") == 2
	})

	browser := client.WithoutRedirects()
	browser.Get(link + "/links/4").AssertRedirect("http://localhost:8000/sale")
	browser.Get(link + "/links/5").AssertRedirect("https://corner.shop/right")
	browser.Get(link + "/links/6").AssertRedirect("http://localhost:8000")
}

func TestPartsThatEmailsCantHave(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	columns := func(blocks ...models.Block) models.Block {
		return models.Block{Kind: models.BlockColumns, Columns: [][]models.Block{blocks, {}}}
	}

	for name, blocks := range map[string][]models.Block{
		"unknown":           {{Kind: "video"}},
		"columns inside":    {columns(columns())},
		"one column":        {{Kind: models.BlockColumns, Columns: [][]models.Block{{}}}},
		"script as a link":  {{Kind: models.BlockButton, URL: "javascript:alert(1)"}},
		"link in a column":  {columns(models.Block{Kind: models.BlockButton, URL: "nope"})},
		"color":             {{Kind: models.BlockText, Tone: models.ToneOwn, Color: "red;"}},
		"too many products": {{Kind: models.BlockProduct, Source: models.ProductsNewest, Count: 13}},
		"too many parts":    {columns(slices.Repeat([]models.Block{{Kind: models.BlockDivider}}, 50)...)},
	} {
		made := models.MarketingCampaign{Name: "Spring", Blocks: db.JSON[[]models.Block]{V: blocks}}
		if marketing.SaveCampaign(ctx, &made) == nil {
			t.Errorf("%s was saved", name)
		}
	}
}

func TestStartingFromATemplate(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	manager := signIn(client.NewBrowser(), models.RoleManager)
	marketingSettings(t, ctx, db.Values{"postal_address": "1 Main St"})
	subscribers(t, ctx, "shopper@example.com")

	templates, err := marketing.Templates(ctx)
	must(t, err)
	manager.Get("/admin/marketing/campaigns/create").AssertOK().AssertInertia("Admin/Marketing/NewCampaign")
	for _, template := range templates {
		// Also in a store that sells nothing yet...
		manager.Get("/admin/marketing/templates/" + template.ID).AssertOK().AssertSee("data-block")
		manager.Post("/admin/marketing/templates/"+template.ID+"/campaigns", nil).AssertRedirectContains("/admin/marketing/campaigns/")
	}
	manager.Get("/admin/marketing/templates/nope").AssertNotFound()

	sell(t, ctx, "Mug", 900, 5)
	manager.Get("/admin/marketing/templates/new").AssertOK().AssertSee("Mug")

	refused := func(name, problem string) models.MarketingCampaign {
		t.Helper()
		found, err := model.Query[models.MarketingCampaign]().WhereEq("name", name).First(ctx)
		must(t, err)
		if err := marketing.Schedule(ctx, found.ID, nil); err == nil || !strings.Contains(err.Error(), problem) {
			t.Fatalf("%s: %v", name, err)
		}

		return found
	}

	refused("A letter", "[Write like you'd talk")
	sale := refused("Sale", "Choose a discount code")
	for i := range sale.Blocks.V {
		sale.Blocks.V[i].Code = "NOPE"
	}
	must(t, marketing.SaveCampaign(ctx, &sale))
	refused("Sale", "NOPE")

	fresh, err := model.Query[models.MarketingCampaign]().WhereEq("name", "New in the shop").First(ctx)
	must(t, err)
	must(t, marketing.Schedule(ctx, fresh.ID, nil))

	brackets := campaign(t, ctx, models.Block{Kind: models.BlockText, Text: "[Members only] is fine"})
	must(t, marketing.Schedule(ctx, brackets.ID, nil))
}
