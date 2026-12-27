package feature_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const (
	updatesNumber = "+12605550109"
	codePhonePath = api + "/account/code-phone"
)

// offerUpdates switches on texts about orders and repairs, from one number or two.
func offerUpdates(t testing.TB, client *laraveltest.Client, second string) {
	t.Helper()
	_, err := model.Query[models.TextSettings]().WhereEq("store_id", models.FirstStore).
		Update(client.Context(), db.Values{"order_updates": true, "repair_updates": true, "updates_number": second})
	must(t, err)
}

// wantTold delivers what happened, and checks the texts about it.
func (f *fakeTwilio) wantTold(t testing.TB, parts ...string) {
	t.Helper()
	_, err := outbox.DeliverDue(f.client.Context())
	must(t, err)
	f.wantSent(t, parts...)
}

func TestShoppersGetTextsAboutAnOrder(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	twilio := newTwilio(t, client)
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 500)
	shirt := sell(t, ctx, "Shirt", 2500, 5)

	cart := newCart(t, client, shirt.ID, 1)
	client.Get("/checkout/"+cart).AssertOK().AssertProp("texts", "")
	offerUpdates(t, client, "")
	client.Get("/checkout/" + cart).AssertOK().AssertSee("Text me when this order")

	form := merged(checkoutForm(3000), obj{"text_phone": "555"})
	client.PostJSON("/checkout/"+cart, form).AssertInvalid("text_phone")
	form["text_phone"] = "(260) 555-0102"
	client.WithoutRedirects().PostJSON("/checkout/"+cart, form)
	order, err := model.Query[models.Order]().First(ctx)
	must(t, err)
	if order.TextPhone != samsPhone {
		t.Fatalf("the order texts %q", order.TextPhone)
	}
	client.AssertDatabaseHas("text_consents", db.Values{"phone": samsPhone, "kind": "updates", "source": "checkout", "granted": true})
	twilio.wantTold(t)

	// Someone who pays late at night waits for this...
	atHour(t, client, 23)
	_, err = model.Query[models.Order]().Update(ctx, db.Values{"payment_status": models.PaymentPaid, "status": models.OrderOpen})
	must(t, err)
	event := obj{"order_id": order.ID}
	must(t, outbox.Publish(ctx, outbox.OrderPaid, event))
	twilio.wantTold(t, "Corner Shop: order "+order.Number+" is confirmed. http://localhost:8000/checkout/orders/"+order.Token+" Reply STOP to stop.")
	twilio.wantTold(t)
	gets(t, client, samsPhone, false)

	must(t, outbox.Publish(ctx, outbox.OrderRefunded, obj{"order_id": order.ID, "amount": 500, "currency": "USD"}))
	twilio.wantTold(t, "we refunded 5.00 USD for order")

	// STOP ends these too, and START brings back only these...
	must(t, outbox.Publish(ctx, outbox.OrderFulfilled, event))
	twilio.texted(t, samsPhone, "STOP")
	twilio.wantTold(t)
	client.PostJSON("/checkout/"+newCart(t, client, shirt.ID, 1), form).AssertInvalid("text_phone")
	twilio.texted(t, samsPhone, "START")
	gets(t, client, samsPhone, false)
	must(t, outbox.Publish(ctx, outbox.OrderFulfilled, event))
	twilio.wantTold(t, "is on its way")
}

func TestASecondNumberOutlastsTheMarketing(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	twilio := newTwilio(t, client)
	enable(t, ctx, "repairs", nil)
	settings := obj{
		"keyword": "JOIN", "consent_text": "Reply STOP to stop.", "time_zone": "America/Indiana/Indianapolis", "from_hour": 10, "until_hour": 20,
		"birthday_text": "Hi!", "reward_text": "Hi!", "repair_updates": true, "updates_number": "+1 260 555 0100",
	}
	manager := signIn(client, models.RoleManager).WithoutRedirects()
	manager.PutJSON(textsPath+"/settings", settings).AssertInvalid("updates_number")
	settings["updates_number"] = updatesNumber
	manager.PutJSON(textsPath+"/settings", settings).AssertFound()

	sam := person(t, ctx, "sam@example.com")
	must(t, model.Update(ctx, &sam, db.Values{"email": nil}))
	form := merged(ticket(t, ctx, sam.ID), obj{"text_phone": "260-555-0102"})
	manager.PostJSON("/admin/repairs", form).AssertFound()
	repair := theRepair(t, ctx)
	path := "/admin/repairs/" + text(repair.ID)
	twilio.wantTold(t, "we have your Game console. See how it's going: http://localhost:8000/repairs/"+repair.Token)
	if from := twilio.sent[0]["From"]; from != updatesNumber {
		t.Fatalf("texted from %v", from)
	}

	twilio.texted(t, samsPhone, "JOIN")
	twilio.texted(t, samsPhone, "STOP")
	gets(t, client, samsPhone, false)
	manager.PutJSON(path+"/status", obj{"status": "estimated", "notify": true}).AssertFound()
	twilio.wantTold(t, "repairing your Game console costs 80.00 USD. Tell us whether we can start:")
	manager.PutJSON(path+"/status", obj{"status": "ready", "notify": false}).AssertFound()
	twilio.wantTold(t)

	// The other way around works too, and the repair can still be saved...
	twilio.texted(t, samsPhone, "START")
	twilio.textedTo(t, updatesNumber, samsPhone, "JOIN")
	twilio.textedTo(t, updatesNumber, samsPhone, "Stop please")
	gets(t, client, samsPhone, true)
	twilio.wantSent(t, "about your orders, your repairs, or signing in")
	manager.PutJSON(path, form).AssertFound()
	manager.PutJSON(path+"/status", obj{"status": "ready", "notify": true}).AssertFound()
	twilio.wantTold(t)
	manager.PostJSON("/admin/repairs", merged(form, obj{"key": "another"})).AssertInvalid("text_phone")

	// Staff who stop someone's texts mean all of them...
	twilio.textedTo(t, updatesNumber, samsPhone, "START")
	manager.PostJSON(textsPath+"/stops", obj{"phone": samsPhone}).AssertFound()
	gets(t, client, samsPhone, false)
	client.AssertDatabaseHas("text_stops", db.Values{"phone": samsPhone})

	manager.PutJSON(path, merged(form, obj{"text_phone": ""})).AssertFound()
	if phone := theRepair(t, ctx).TextPhone; phone != "" {
		t.Fatalf("the repair still texts %s", phone)
	}
}

var sixDigits = regexp.MustCompile(`\b\d{6}\b`)

// code is the one in the last text that went out.
func (f *fakeTwilio) code(t testing.TB) string {
	t.Helper()
	if len(f.sent) == 0 {
		t.Fatal("no text went out")
	}

	return sixDigits.FindString(f.sent[len(f.sent)-1]["Body"].(string))
}

func TestCustomersSignInWithACodeByText(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	robin := customer(t, client, "robin@example.com")
	robin.GetJSON(codePhonePath).AssertNotFound()
	client.PostJSON(api+"/account/sign-ins", obj{"email": "robin@example.com"}).AssertCreated().AssertJSONPath("can_text", false)

	twilio := newTwilio(t, client)
	robin = customer(t, client, "robin@example.com")
	robin.GetJSON(codePhonePath).AssertOK().AssertJSONPath("phone", "").AssertJSONPath("sent", false)
	robin.PostJSON(codePhonePath, obj{"phone": "555"}).AssertInvalid("phone")
	robin.PostJSON(codePhonePath, obj{"phone": samsPhone}).AssertOK().AssertJSONPath("sent", true).AssertJSONPath("phone", "")
	robin.PutJSON(codePhonePath, obj{"code": "nope"}).AssertInvalid("code")

	// Until the number is confirmed, codes only go by email...
	byText := obj{"email": "robin@example.com", "by_text": true}
	confirmation := twilio.code(t)
	client.PostJSON(api+"/account/sign-ins", byText).AssertCreated().AssertJSONPath("can_text", true)
	if len(twilio.sent) != 1 {
		t.Fatal("a code went to a number that nobody confirmed")
	}
	robin.PutJSON(codePhonePath, obj{"code": confirmation}).AssertOK().AssertJSONPath("phone", samsPhone)
	robin.PutJSON(codePhonePath, obj{"code": confirmation}).AssertInvalid("code")

	mailed := func() int { return len(sent.Sent[mails.SignIn]()) }
	before := mailed()
	token := client.PostJSON(api+"/account/sign-ins", byText).AssertCreated().JSON[obj]()["token"]
	client.PostJSON(api+"/account/sessions", obj{"token": token, "code": twilio.code(t)}).AssertCreated().AssertJSONPath("account.email", "robin@example.com")
	if mailed() != before {
		t.Fatal("the code was emailed too")
	}

	// Staff see that a code went out, but not which one...
	messages, err := model.Query[models.TextMessage]().Get(ctx)
	must(t, err)
	for _, m := range messages {
		if m.Status != models.TextSent || sixDigits.MatchString(m.Body) {
			t.Fatalf("%s: %q", m.Status, m.Body)
		}
	}

	// A phone that can't get it doesn't lock anyone out...
	twilio.status, twilio.refusal = 400, 21610
	client.PostJSON(api+"/account/sign-ins", byText).AssertCreated()
	if mailed() != before+1 {
		t.Fatal("nobody got the code")
	}
	client.AssertDatabaseHas("text_stops", db.Values{"phone": samsPhone})

	robin.DeleteJSON(codePhonePath).AssertOK().AssertJSONPath("phone", "")
}

func TestNobodyCanFloodAPhoneWithCodes(t *testing.T) {
	client := tests.New(t)
	twilio := newTwilio(t, client)

	for _, email := range []string{"a@example.com", "b@example.com"} {
		someone := customer(t, client, email)
		for range 5 {
			someone.PostJSON(codePhonePath, obj{"phone": samsPhone})
		}
		client.Travel(time.Minute)
	}
	if n := len(twilio.sent); n != 6 {
		t.Fatalf("%d codes went to one phone", n)
	}

	robin := customer(t, client, "robin@example.com")
	robin.PostJSON(codePhonePath, obj{"phone": "+12605550103"}).AssertOK()
	code := twilio.code(t)
	for range 5 {
		robin.PutJSON(codePhonePath, obj{"code": strings.Repeat("x", 6)}).AssertInvalid("code")
	}
	robin.PutJSON(codePhonePath, obj{"code": code}).AssertInvalid("code")
	client.Travel(16 * time.Minute)
	must(t, client.Tick("prune"))
	client.AssertDatabaseCount("text_codes", 0)
}
