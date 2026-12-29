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
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func abandonedCarts(t testing.TB, ctx context.Context, audience string) models.MarketingFlow {
	t.Helper()

	return switchOn(t, ctx, models.FlowAbandonedCart, audience)
}

func switchOn(t testing.TB, ctx context.Context, kind, audience string) models.MarketingFlow {
	t.Helper()

	marketingSettings(t, ctx, db.Values{"postal_address": "1 Main St\nHudsonville, MI", "reply_to": "hello@corner.shop"})

	_, err := marketing.Flows(ctx)
	must(t, err)
	flow, err := model.Query[models.MarketingFlow]().WhereEq("store_id", store.From(ctx).ID).WhereEq("kind", kind).First(ctx)
	must(t, err)
	must(t, marketing.SaveFlow(ctx, flow, true, audience))
	must(t, model.Load(ctx, &flow, "steps"))

	return flow
}

func leave(client *laraveltest.Client, cart, email string, accepts bool) {
	client.PutJSON("/api/storefront/carts/"+cart+"/contact", obj{"email": email, "accepts_marketing": accepts}).AssertOK()
}

func lastMessage(t testing.TB, ctx context.Context) models.MarketingMessage {
	t.Helper()

	message, err := model.Query[models.MarketingMessage]().OrderByDesc("id").First(ctx)
	must(t, err)

	return message
}

func work(t testing.TB, client *laraveltest.Client, after time.Duration) {
	t.Helper()
	client.Travel(after)
	must(t, client.Tick("marketing"))
}

func TestAShopperIsRemindedOfTheirCartAndOrders(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	shirt := sell(t, ctx, "Shirt", 2500, 5)
	must(t, addDiscount(ctx, models.Discount{Kind: models.DiscountPercentage, Value: 1000, Active: true}, "BACK10"))
	flow := abandonedCarts(t, ctx, models.AudienceSubscribers)
	must(t, model.Update(ctx, &flow.Steps[0], db.Values{"discount_code": "BACK10"}))

	cart := newCart(t, client, shirt.ID, 2)
	leave(client, cart, "Shopper@Example.com", true)

	work(t, client, 59*time.Minute)
	sent.AssertSentTimes[marketing.Email](0)

	work(t, client, 2*time.Minute)
	must(t, client.Tick("marketing"))
	sent.AssertSentTimes[marketing.Email](1)

	message := lastMessage(t, client.Context())
	link := "/email/" + message.Token
	sent.AssertSent(func(_ marketing.Email, email *mail.Email) bool {
		return email.HasTo("shopper@example.com") && strings.Contains(email.HTML, "Shirt") && strings.Contains(email.HTML, "BACK10") &&
			strings.Contains(email.HTML, "Hudsonville, MI") && strings.Contains(email.Text, link+"/unsubscribe") &&
			email.Headers["List-Unsubscribe"] == "<http://localhost:8000/api/email/"+message.Token+"/unsubscribe>" &&
			email.Headers["List-Unsubscribe-Post"] == "List-Unsubscribe=One-Click"
	})

	client.WithoutRedirects().Get(link + "/cart").AssertRedirectContains("/checkout/" + cart)
	client.GetJSON("/api/storefront/carts/"+cart).AssertJSONPath("discount_code", "BACK10")

	pay(client, place(t, client, cart, 4500), "yes")
	client.Get("/checkout/orders/"+onlyOrder(t, client.Context()).Token).AssertProp("order.payment_status", "paid")
	must(t, client.Tick("deliver-events"))

	order := onlyOrder(t, client.Context())
	client.AssertDatabaseHas("marketing_messages", db.Values{"id": message.ID, "order_id": order.ID, "status": "sent"})

	// Having ordered, they don't get the second email...
	work(t, client, 24*time.Hour)
	sent.AssertSentTimes[marketing.Email](1)

	results, err := marketing.ResultsOf(client.Context(), flow.ID, date.Now(client.Context()).AddDate(0, 0, -30))
	must(t, err)
	if len(results) != 1 || results[0].Sent != 1 || results[0].Clicked != 1 || results[0].Orders != 1 || results[0].Sales != 4500 {
		t.Fatalf("results: %+v", results)
	}
}

func TestSignedInShoppersAreRemindedWithoutTypingTheirAddress(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	shirt := sell(t, ctx, "Shirt", 2500, 5)
	abandonedCarts(t, ctx, models.AudienceSubscribers)

	robin, sam := customer(t, client, "robin@example.com"), customer(t, client, "sam@example.com")
	must(t, marketing.Subscribe(ctx, "robin@example.com", marketing.SourceAccount, ""))

	for _, shopper := range []*laraveltest.Client{robin, sam} {
		shopper.PutJSON(api+"/carts/"+newCart(t, client, shirt.ID, 1)+"/customer", obj{}).AssertOK()
	}

	work(t, client, 61*time.Minute)
	sent.AssertSentTimes[marketing.Email](1)
	sent.AssertSent(func(_ marketing.Email, email *mail.Email) bool { return email.HasTo("robin@example.com") })
}

func TestOnlyWantedRemindersAreSent(t *testing.T) {
	for name, test := range map[string]struct {
		audience string
		prepare  func(t *testing.T, client *laraveltest.Client, cart string)
		sent     int
	}{
		"nobody agreed": {models.AudienceSubscribers, func(_ *testing.T, client *laraveltest.Client, cart string) {
			leave(client, cart, "a@example.com", false)
		}, 0},
		"everyone may be written to": {models.AudienceEveryone, func(_ *testing.T, client *laraveltest.Client, cart string) {
			leave(client, cart, "a@example.com", false)
		}, 1},
		"a customer agreed before": {models.AudienceSubscribers, func(t *testing.T, client *laraveltest.Client, cart string) {
			must(t, marketing.Subscribe(client.Context(), "a@example.com", marketing.SourceAccount, ""))
			leave(client, cart, "a@example.com", false)
		}, 1},
		"they unsubscribed": {models.AudienceEveryone, func(t *testing.T, client *laraveltest.Client, cart string) {
			must(t, marketing.Unsubscribe(client.Context(), "a@example.com", marketing.SourceStaff))
			leave(client, cart, "a@example.com", true)
		}, 0},
		"the cart is empty": {models.AudienceEveryone, func(_ *testing.T, client *laraveltest.Client, _ string) {
			empty := client.PostJSON("/api/storefront/carts", obj{}).JSON[obj]()["token"].(string)
			leave(client, empty, "a@example.com", true)
		}, 0},
		"only the newest cart counts": {models.AudienceEveryone, func(t *testing.T, client *laraveltest.Client, cart string) {
			leave(client, cart, "a@example.com", true)
			variant, err := model.Query[models.Variant]().First(client.Context())
			must(t, err)
			leave(client, newCart(t, client, variant.ID, 1), "a@example.com", true)
		}, 1},
		"it sold out": {models.AudienceEveryone, func(t *testing.T, client *laraveltest.Client, cart string) {
			leave(client, cart, "a@example.com", true)
			_, err := db.Exec(client.Context(), "update inventory_levels set on_hand = 0")
			must(t, err)
		}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t).Freeze()
			sent := mailtest.New(client)
			shirt := sell(t, client.Context(), "Shirt", 2500, 5)
			abandonedCarts(t, client.Context(), test.audience)

			test.prepare(t, client, newCart(t, client, shirt.ID, 1))
			work(t, client, 61*time.Minute)
			sent.AssertSentTimes[marketing.Email](test.sent)
		})
	}
}

func TestLateStepsAreLeftOut(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	shirt := sell(t, ctx, "Shirt", 2500, 5)
	leave(client, newCart(t, client, shirt.ID, 1), "early@example.com", true)
	client.Travel(time.Minute)
	abandonedCarts(t, client.Context(), models.AudienceEveryone)
	leave(client, newCart(t, client, shirt.ID, 1), "late@example.com", true)

	// Both steps are due after the server was off, and only the last one is sent...
	work(t, client, 24*time.Hour+time.Minute)
	sent.AssertSentTimes[marketing.Email](1)
	sent.AssertSent(func(m marketing.Email, email *mail.Email) bool {
		return email.HasTo("late@example.com") && m.Step.DelayMinutes == 1440
	})

	work(t, client, 72*time.Hour)
	sent.AssertSentTimes[marketing.Email](1)
}

func TestAReminderThatFailsIsTriedAgain(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "resend", "RESEND_API_KEY": "re_1"})).Freeze()
	keys := []string{}
	statuses := []int{500, 429, 200, 422}
	httpclienttest.New(client).PreventStrayRequests().Respond("api.resend.com/emails", httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
		keys = append(keys, r.Header.Get("Idempotency-Key"))

		return httpclienttest.JSON(obj{"id": "1", "message": "An answer"}).WithStatus(statuses[len(keys)-1])
	}))
	shirt := sell(t, client.Context(), "Shirt", 2500, 5)
	abandonedCarts(t, client.Context(), models.AudienceEveryone)
	leave(client, newCart(t, client, shirt.ID, 1), "a@example.com", true)

	work(t, client, 61*time.Minute)
	client.AssertDatabaseHas("marketing_messages", db.Values{"status": "waiting", "attempts": 1})
	work(t, client, 30*time.Second)
	client.AssertDatabaseHas("marketing_messages", db.Values{"status": "waiting", "attempts": 1})
	// Being too fast isn't the email's fault...
	work(t, client, time.Minute)
	client.AssertDatabaseHas("marketing_messages", db.Values{"status": "waiting", "attempts": 1})
	work(t, client, 6*time.Minute)
	client.AssertDatabaseHas("marketing_messages", db.Values{"status": "sent", "attempts": 2, "reason": ""})

	// Resend uses the key to deliver an email only once...
	if len(keys) != 3 || keys[0] == "" || keys[0] != keys[1] || keys[1] != keys[2] {
		t.Fatalf("keys: %v", keys)
	}

	leave(client, newCart(t, client, shirt.ID, 1), "refused@example.com", true)
	work(t, client, 61*time.Minute)
	client.AssertDatabaseHas("marketing_messages", db.Values{"email": "refused@example.com", "status": "failed", "attempts": 1})
}

func TestUnsubscribing(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	mailtest.New(client)
	shirt := sell(t, ctx, "Shirt", 2500, 5)
	abandonedCarts(t, ctx, models.AudienceEveryone)
	must(t, marketing.Subscribe(ctx, "a@example.com", marketing.SourceCheckout, "News, please"))
	leave(client, newCart(t, client, shirt.ID, 1), "a@example.com", true)
	work(t, client, 61*time.Minute)
	page := "/email/" + lastMessage(t, client.Context()).Token + "/unsubscribe"

	// Programs that check links open them, which mustn't unsubscribe anyone...
	client.Get(page).AssertOK().AssertInertia("Email/Unsubscribe").AssertProp("email", "a•••@example.com").AssertProp("done", false)
	client.AssertDatabaseHas("customers", db.Values{"email": "a@example.com", "accepts_marketing": true})

	client.PostJSON("/api"+page, obj{}).AssertNoContent()
	client.PostJSON("/api"+page, obj{}).AssertNoContent()
	client.AssertDatabaseHas("customers", db.Values{"email": "a@example.com", "accepts_marketing": false})
	client.AssertDatabaseHas("carts", db.Values{"email": "a@example.com", "accepts_marketing": false})
	client.AssertDatabaseCount("marketing_consents", 2)
	client.Get(page).AssertProp("done", true)

	work(t, client, 24*time.Hour)
	client.AssertDatabaseCount("marketing_messages", 1)

	must(t, marketing.Subscribe(client.Context(), "a@example.com", marketing.SourceAccount, ""))
	client.AssertDatabaseEmpty("email_suppressions")
	client.From(page).WithoutRedirects().Post(page, url.Values{}).AssertRedirect(page)
	client.AssertDatabaseCount("email_suppressions", 1)
	client.Get("/email/nope/unsubscribe").AssertNotFound()
}

func TestAgreeingAtCheckout(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	shirt := sell(t, ctx, "Shirt", 2500, 5)
	cart := newCart(t, client, shirt.ID, 1)
	client.Get("/checkout/"+cart).AssertProp("consent", "").AssertProp("reminds", false)

	manager := signIn(client.NewBrowser(), models.RoleManager)
	manager.PutJSON("/admin/marketing/settings", obj{"postal_address": "1 Main St", "ask_at_checkout": true, "consent_text": "Yes to news", "signup_text": "News", "product_path": "/products/{handle}"}).AssertRedirectContains("")
	client.Get("/checkout/"+cart).AssertProp("consent", "Yes to news")

	form := checkoutForm(2500)
	form["accepts_marketing"] = true
	res := client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+cart, form)
	page := strings.TrimPrefix(res.Header.Get("X-Inertia-Location"), "http://localhost:8000")

	// Someone else's address could be typed here, so it takes a payment to count...
	client.AssertDatabaseEmpty("marketing_consents")
	pay(client, page, "yes")
	client.Get("/checkout/orders/"+onlyOrder(t, client.Context()).Token).AssertProp("order.payment_status", "paid")
	must(t, client.Tick("deliver-events"))
	client.AssertDatabaseHas("customers", db.Values{"email": "shopper@example.com", "accepts_marketing": true})
	client.AssertDatabaseHas("marketing_consents", db.Values{"email": "shopper@example.com", "granted": true, "source": "checkout", "wording": "Yes to news"})
}

func TestPostalAddressIsOnlyNeededToSendMarketing(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	manager := signIn(client, models.RoleManager)
	settings := obj{"postal_address": " ", "consent_text": "News", "signup_text": "News", "product_path": "/kits/{handle}/"}
	save := func(change obj) *webtest.Response {
		return manager.PutJSON("/admin/marketing/settings", merged(settings, change))
	}

	save(nil).AssertRedirectContains("")
	client.AssertDatabaseHas("marketing_settings", db.Values{"store_id": 1, "postal_address": "", "product_path": "/kits/{handle}/"})
	save(obj{"signup_form": true}).AssertInvalid("postal_address")

	subscribers(t, ctx, "ann@example.com")
	draft := campaign(t, ctx)
	save(nil).AssertRedirectContains("")
	if err := marketing.Schedule(ctx, draft.ID, nil); err == nil {
		t.Error("a campaign was scheduled without a postal address")
	}

	save(obj{"postal_address": "1 Main St"}).AssertRedirectContains("")
	must(t, marketing.Schedule(ctx, draft.ID, nil))
	save(nil).AssertInvalid("postal_address")
	must(t, marketing.Cancel(ctx, draft.ID))
	save(nil).AssertRedirectContains("")

	abandonedCarts(t, ctx, models.AudienceSubscribers)
	save(nil).AssertInvalid("postal_address")
}

func TestStaffManageReminders(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	sell(t, ctx, "Shirt", 2500, 5)
	flow, err := model.Query[models.MarketingFlow]().With("steps").OrderBy("id").First(ctx)
	must(t, err)
	path, step := "/admin/marketing/flows/"+text(flow.ID), "/admin/marketing/steps/"+text(flow.Steps[0].ID)

	signIn(client.NewBrowser(), models.RoleFulfillment).Get("/admin/marketing").AssertForbidden()

	manager := signIn(client, models.RoleManager)
	manager.Get("/admin/marketing").AssertOK().AssertInertia("Admin/Marketing/Index").AssertProp("only_logged", true)
	manager.PutJSON(path, obj{"active": true, "audience": "everyone"}).AssertInvalid("active")
	abandonedCarts(t, ctx, models.AudienceSubscribers)
	manager.Get(path).AssertOK().AssertProp("flow.active", true)

	change := obj{"delay_minutes": 120, "subject": "Come back", "heading": "Hi", "button": "Go"}
	manager.PutJSON(step, change).AssertRedirectContains("")
	client.AssertDatabaseHas("marketing_flow_steps", db.Values{"id": flow.Steps[0].ID, "subject": "Come back", "delay_minutes": 120})
	manager.PutJSON(step, obj{"delay_minutes": 120, "subject": "", "heading": "Hi", "button": "Go"}).AssertInvalid("subject")
	manager.PutJSON(step, obj{"delay_minutes": 1, "subject": "Hi", "heading": "Hi", "button": "Go"}).AssertInvalid("delay_minutes")
	change["discount_code"] = "nope"
	manager.PostJSON(path+"/steps", change).AssertInvalid("discount_code")

	manager.Get(step + "/preview").AssertOK().AssertSee("Shirt")
	manager.Post(step+"/tests", nil).AssertRedirectContains("")
	sent.AssertSent(func(m marketing.Email, _ *mail.Email) bool { return m.Subject == "Test: Come back" })

	manager.Delete(step).AssertRedirectContains("")
	client.AssertDatabaseMissing("marketing_flow_steps", db.Values{"id": flow.Steps[0].ID})
}
