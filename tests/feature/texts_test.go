package feature_test

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
)

const (
	samsPhone = "+12605550102"
	textsPath = "/admin/marketing/texts"
)

// fakeTwilio plays Twilio's side of the store's number.
type fakeTwilio struct {
	*httpclienttest.Fake
	client  *laraveltest.Client
	status  int
	refusal int
	sent    []obj
	replies int
}

// newTwilio switches texts on, at noon where the store is.
func newTwilio(t testing.TB, client *laraveltest.Client) *fakeTwilio {
	t.Helper()
	f := &fakeTwilio{Fake: httpclienttest.New(client).PreventStrayRequests(), client: client, status: 201}

	f.Respond("api.twilio.com/2010-04-01/Accounts/AC1/IncomingPhoneNumbers.json*", httpclienttest.JSON(obj{"incoming_phone_numbers": []obj{{"sid": "PN1"}}})).
		Respond("api.twilio.com/2010-04-01/Accounts/AC1/Messages.json", httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
			f.sent = append(f.sent, r.Data())

			return httpclienttest.JSON(obj{"sid": "SM1", "code": f.refusal, "message": "No."}).WithStatus(f.status)
		}))

	enable(t, client.Context(), "twilio", module.Settings{"account": "AC1", "token": "secret", "number": "+1 (260) 555-0100"})
	atHour(t, client, 12)

	return f
}

// atHour goes to an hour of a day in summer in Indiana, and saves the settings.
func atHour(t testing.TB, client *laraveltest.Client, hour int) {
	t.Helper()
	zone, err := time.LoadLocation("America/Indiana/Indianapolis")
	must(t, err)
	client.TravelTo(time.Date(2030, 7, 4, hour, 0, 0, 0, zone))

	_, err = model.Query[models.TextSettings]().Update(client.Context(), db.Values{"time_zone": zone.String()})
	must(t, err)
}

// post sends a webhook the way that Twilio signs it.
func (f *fakeTwilio) post(t testing.TB, query string, form url.Values, token string) *webtest.Response {
	t.Helper()
	signed := texts.WebhookURL(f.client.Context(), "twilio") + query
	for _, key := range slices.Sorted(maps.Keys(form)) {
		signed += key + form.Get(key)
	}
	mac := hmac.New(sha1.New, []byte(token))
	mac.Write([]byte(signed))

	return f.client.WithHeader("X-Twilio-Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil))).
		Post("/api/webhooks/texts/twilio"+query, form)
}

func (f *fakeTwilio) texted(t testing.TB, from, body string) {
	t.Helper()
	f.textedTo(t, "+12605550100", from, body)
}

func (f *fakeTwilio) textedTo(t testing.TB, number, from, body string) {
	t.Helper()
	f.replies++
	f.post(t, "", url.Values{"MessageSid": {"SM" + text(int64(f.replies))}, "From": {from}, "To": {number}, "Body": {body}}, "secret").AssertStatus(204)
}

// wantSent sends what is due, and checks the texts that went out for it.
func (f *fakeTwilio) wantSent(t testing.TB, parts ...string) {
	t.Helper()
	f.sent = nil
	must(t, f.client.Tick("texts"))

	bodies := []string{}
	for _, sent := range f.sent {
		bodies = append(bodies, sent["Body"].(string))
	}
	if len(bodies) != len(parts) {
		t.Fatalf("sent %d texts, not %d: %q", len(bodies), len(parts), bodies)
	}
	for i, part := range parts {
		if !strings.Contains(bodies[i], part) {
			t.Fatalf("%q isn't in %q", part, bodies[i])
		}
	}
}

func gets(t testing.TB, client *laraveltest.Client, phone string, want bool) models.TextSubscription {
	t.Helper()
	found, err := model.Query[models.TextSubscription]().WhereEq("store_id", models.FirstStore).WhereEq("phone", phone).First(client.Context())
	if !db.IsNotFound(err) {
		must(t, err)
	}
	if found.Granted != want {
		t.Fatalf("%s gets texts: %v", phone, found.Granted)
	}

	return found
}

func TestPeopleJoinAndStopByText(t *testing.T) {
	client := tests.New(t)
	twilio := newTwilio(t, client)

	twilio.post(t, "", url.Values{"MessageSid": {"SM0"}, "From": {samsPhone}, "Body": {"JOIN"}}, "wrong").AssertStatus(400)
	twilio.texted(t, samsPhone, "Do you have dice?")
	twilio.texted(t, samsPhone, "START")
	gets(t, client, samsPhone, false)

	// The counter's sign gets an answer at any time...
	atHour(t, client, 23)
	twilio.texted(t, samsPhone, " join. ")
	gets(t, client, samsPhone, true)
	twilio.wantSent(t, "you get our texts now")
	if to := twilio.sent[0]["To"]; to != samsPhone {
		t.Fatalf("texted %v", to)
	}

	twilio.texted(t, samsPhone, "JOIN")
	twilio.wantSent(t)

	// Twilio answers STOP, but not someone's own words...
	twilio.texted(t, samsPhone, "STOP")
	gets(t, client, samsPhone, false)
	twilio.wantSent(t)
	twilio.texted(t, samsPhone, "START")
	gets(t, client, samsPhone, true)
	twilio.texted(t, samsPhone, "Stop texting me!")
	gets(t, client, samsPhone, false)
	twilio.wantSent(t, "You get no more texts")

	consents, err := model.Query[models.TextConsent]().WhereEq("kind", models.ConsentMarketing).OrderBy("id").Get(client.Context())
	must(t, err)
	if len(consents) != 4 || !consents[0].Granted || !strings.Contains(consents[0].Wording, "By texting JOIN") || consents[1].Granted {
		t.Fatalf("the record of consent: %+v", consents)
	}
}

func TestStopIsHeardWhileTheModuleIsOff(t *testing.T) {
	client := tests.New(t)
	twilio := newTwilio(t, client)
	twilio.texted(t, samsPhone, "JOIN")

	_, err := model.Query[models.ModuleInstall]().WhereEq("module", "twilio").Update(client.Context(), db.Values{"enabled": false})
	must(t, err)
	twilio.wantSent(t)
	twilio.texted(t, samsPhone, "STOP")
	gets(t, client, samsPhone, false)
}

func TestStopEndsWhatIsStillWaiting(t *testing.T) {
	client := tests.New(t)
	twilio := newTwilio(t, client)
	shopper := customer(t, client.NewBrowser(), "sam@example.com")

	shopper.PostJSON(api+"/account/texts", obj{"phone": samsPhone}).AssertOK()
	twilio.texted(t, samsPhone, "STOP")
	twilio.wantSent(t)

	twilio.texted(t, "+12605550103", "JOIN")
	twilio.texted(t, "+12605550103", "STOP")
	twilio.wantSent(t)
}

func TestStaffSeeWhoGetsTexts(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	second, there := secondStore(t, client)
	twilio := newTwilio(t, client)
	sam := person(t, ctx, "sam@example.com")
	must(t, model.Update(ctx, &sam, db.Values{"phone": "(260) 555-0102"}))
	page := "/admin/customers/" + text(sam.ID)
	staff := signIn(client, models.RoleManager)
	staff.Get(page).AssertProp("phones", []any{}).AssertProp("texting", true)

	// A number that stopped before Slate knew whose it is counts too...
	must(t, texts.Stop(there, samsPhone, texts.SourceStaff))
	twilio.texted(t, samsPhone, "JOIN")
	staff.Get(page).AssertProp("phones.0.store_id", models.FirstStore).AssertProp("phones.0.status", texts.Joined).AssertProp("phones.0.phone", samsPhone).
		AssertProp("phones.1.store_id", second.ID).AssertProp("phones.1.status", texts.Stopped)

	twilio.texted(t, samsPhone, "STOP")
	staff.Get(page).AssertProp("phones.0.status", texts.Stopped)

	other := customer(t, client.NewBrowser(), "alex@example.com")
	other.PostJSON(api+"/account/texts", obj{"phone": "+12605550103"}).AssertOK()
	alex, err := model.Query[models.Customer]().WhereEq("email", "alex@example.com").First(ctx)
	must(t, err)
	staff.Get("/admin/customers/"+text(alex.ID)).AssertProp("phones.0.status", texts.Invited)
}

func TestCustomersConfirmTheirNumberByText(t *testing.T) {
	client := tests.New(t)
	sam := person(t, client.Context(), "sam@example.com")
	path := api + "/account/texts"
	customer(t, client.NewBrowser(), *sam.Email).GetJSON(path).AssertNotFound()

	twilio := newTwilio(t, client)
	shopper := customer(t, client.NewBrowser(), *sam.Email)
	shopper.GetJSON(path).AssertOK().AssertJSONPath("status", "none").AssertJSONPath("number", "+12605550100")
	shopper.PostJSON(path, obj{"phone": "555-0102"}).AssertInvalid("phone")
	shopper.PostJSON(path, obj{"phone": "(260) 555-0102"}).AssertOK().AssertJSONPath("status", "invited").AssertJSONPath("phone", samsPhone)
	twilio.wantSent(t, "reply JOIN")
	gets(t, client, samsPhone, false)

	// Nobody can have the same phone texted over and over...
	shopper.PostJSON(path, obj{"phone": samsPhone}).AssertInvalid("phone")

	twilio.texted(t, samsPhone, "Join")
	shopper.GetJSON(path).AssertJSONPath("status", "joined")
	if s := gets(t, client, samsPhone, true); s.CustomerID == nil || *s.CustomerID != sam.ID {
		t.Fatalf("the number belongs to %v", s.CustomerID)
	}

	shopper.DeleteJSON(path).AssertOK().AssertJSONPath("status", "stopped")
	gets(t, client, samsPhone, false)
}

func TestTypingSomeonesNumberChangesNothingForThem(t *testing.T) {
	client := tests.New(t)
	twilio := newTwilio(t, client)
	twilio.texted(t, samsPhone, "JOIN")
	stranger := customer(t, client.NewBrowser(), "stranger@example.com")
	path := api + "/account/texts"

	stranger.PostJSON(path, obj{"phone": samsPhone}).AssertOK().AssertJSONPath("status", "invited")
	stranger.DeleteJSON(path).AssertOK().AssertJSONPath("status", "none")
	if s := gets(t, client, samsPhone, true); s.CustomerID != nil {
		t.Fatal("the number went to a stranger")
	}
}

func TestBirthdayAndRewardTexts(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	twilio := newTwilio(t, client)
	startRewards(t, ctx, 1)
	offer(t, ctx, "5 dollars off", 100, 500)
	offer(t, ctx, "A free booster", 200, 0)

	sam := models.Customer{Email: new("sam@example.com"), FirstName: "Sam", Phone: "260-555-0102", Birthday: "07-04"}
	must(t, model.Create(ctx, &sam))
	must(t, rewards.Adjust(ctx, sam.ID, 150, "Before", "before", nil))
	client.Travel(time.Minute)
	twilio.texted(t, samsPhone, "JOIN")
	twilio.wantSent(t, "you get our texts now")

	settings := obj{
		"keyword": "JOIN", "consent_text": "Reply STOP to stop.", "time_zone": "America/Indiana/Indianapolis", "from_hour": 10, "until_hour": 20,
		"birthdays": true, "birthday_text": "Happy birthday, {first_name|friend}!", "rewards": true, "reward_text": "{points} points buy {reward}.",
	}
	manager := signIn(client, models.RoleManager).WithoutRedirects()
	manager.PutJSON(textsPath+"/settings", merged(settings, obj{"keyword": "Stop"})).AssertInvalid("keyword")
	manager.PutJSON(textsPath+"/settings", merged(settings, obj{"until_hour": 23})).AssertInvalid("from_hour")
	manager.PutJSON(textsPath+"/settings", settings).AssertFound()
	signIn(client, models.RoleFulfillment).Get(textsPath).AssertForbidden()

	// Points from before they joined are no news...
	twilio.wantSent(t, "Happy birthday, Sam! Reply STOP to stop.")
	twilio.wantSent(t)

	client.Travel(time.Minute)
	must(t, rewards.Adjust(ctx, sam.ID, 100, "More", "more", nil))
	client.Travel(10 * time.Hour)
	twilio.wantSent(t)
	client.Travel(14 * time.Hour)
	twilio.wantSent(t, "250 points buy A free booster.")
	twilio.wantSent(t)
}

func TestATextToEveryoneWhoJoined(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	twilio := newTwilio(t, client)
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	manager.PostJSON(textsPath+"/campaigns", obj{"name": "Release", "body": ""}).AssertInvalid("body")
	manager.PostJSON(textsPath+"/campaigns", obj{"name": "Release", "body": "The new set is here."}).AssertFound()
	campaign := func() models.TextCampaign {
		found, err := model.Query[models.TextCampaign]().First(ctx)
		must(t, err)

		return found
	}
	path := textsPath + "/campaigns/" + text(campaign().ID)
	manager.PostJSON(path+"/schedule", obj{}).AssertInvalid("campaign")

	for _, phone := range []string{samsPhone, "+12605550103", "+12605550104"} {
		twilio.texted(t, phone, "JOIN")
	}
	twilio.texted(t, "+12605550104", "STOP")
	// Those answers are not what this is about...
	must(t, client.Tick("texts"))

	manager.PostJSON(path+"/schedule", obj{}).AssertFound()
	manager.PutJSON(path, obj{"name": "Release", "body": "Too late."}).AssertInvalid("name")

	client.Travel(9 * time.Hour)
	twilio.wantSent(t)
	client.Travel(13*time.Hour + time.Minute)
	twilio.wantSent(t, "The new set is here. Reply STOP to stop.", "The new set is here.")
	if c := campaign(); c.Status != models.CampaignSent || c.Recipients != 2 {
		t.Fatalf("%s to %d people", c.Status, c.Recipients)
	}

	// Twilio tells later that a text didn't arrive...
	last, err := model.Query[models.TextMessage]().WhereEq("phone", samsPhone).OrderByDesc("id").First(ctx)
	must(t, err)
	twilio.post(t, "?message="+text(last.ID), url.Values{"MessageSid": {"SM1"}, "MessageStatus": {"undelivered"}, "ErrorCode": {"30034"}}, "secret").AssertStatus(204)
	manager.Get(textsPath).AssertOK().AssertSee("registered")
}

func TestATextNeverGoesOutTwice(t *testing.T) {
	client := tests.New(t)
	twilio := newTwilio(t, client)

	// An answer that got lost could mean that the text arrived...
	twilio.status = 503
	twilio.texted(t, samsPhone, "JOIN")
	twilio.wantSent(t, "you get our texts")
	client.Travel(10 * time.Minute)
	twilio.wantSent(t)

	// A busy service surely didn't send it...
	twilio.status = 429
	twilio.texted(t, "+12605550103", "JOIN")
	if err := client.Tick("texts"); err == nil {
		t.Fatal("a busy service went unnoticed")
	}
	twilio.status = 201
	client.Travel(2 * time.Minute)
	twilio.wantSent(t, "you get our texts")

	// Someone whom the service blocks doesn't get texts...
	twilio.status, twilio.refusal = 400, 21610
	twilio.texted(t, "+12605550105", "JOIN")
	twilio.wantSent(t, "you get our texts")
	gets(t, client, "+12605550105", false)
}

func TestEachStoreTextsFromItsOwnNumber(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	second, there := secondStore(t, client)
	twilio := newTwilio(t, client)
	shopper := customer(t, client.NewBrowser(), "sam@example.com")
	path := sodas + api + "/account/texts"
	shopper.GetJSON(path).AssertNotFound()

	const number = "+12605550200"
	settings := obj{
		"number": number, "keyword": "SODA", "consent_text": "{store} texts you. Reply STOP to stop.", "time_zone": "America/Indiana/Indianapolis",
		"from_hour": 10, "until_hour": 20, "birthday_text": "Hi!", "rewards": true, "reward_text": "{points} points buy {reward}.",
	}
	manager := signIn(client, models.RoleManager).WithHeader("X-Store", text(second.ID)).WithoutRedirects()
	manager.PutJSON(textsPath+"/settings", merged(settings, obj{"number": "(260) 555-0100"})).AssertInvalid("number")
	manager.PutJSON(textsPath+"/settings", settings).AssertFound()
	third := models.Store{Name: "Third", URL: new("http://third.example.com")}
	must(t, model.Create(ctx, &third))
	manager.WithHeader("X-Store", text(third.ID)).PutJSON(textsPath+"/settings", settings).AssertInvalid("number")
	shopper.GetJSON(path).AssertOK().AssertJSONPath("number", number).AssertJSONPath("keyword", "SODA")
	shopper.GetJSON(api+"/account/texts").AssertJSONPath("number", "+12605550100")

	// The same phone joins both, and leaves only one...
	twilio.texted(t, samsPhone, "JOIN")
	twilio.textedTo(t, number, samsPhone, "JOIN")
	twilio.wantSent(t, "you get our texts now")
	twilio.textedTo(t, number, samsPhone, "SODA")
	twilio.wantSent(t, "Craft Sodas: you get our texts now")
	if from := twilio.sent[0]["From"]; from != number {
		t.Fatalf("texted from %v", from)
	}
	twilio.texted(t, samsPhone, "STOP")
	gets(t, client, samsPhone, false)
	if n, err := texts.Subscribers(there); err != nil || n != 1 {
		t.Fatalf("%d people get the second store's texts: %v", n, err)
	}

	segments := map[int64]int64{}
	for _, id := range []int64{models.FirstStore, second.ID} {
		segment := models.MarketingSegment{StoreID: id, Name: "In store " + text(id)}
		must(t, model.Create(ctx, &segment))
		segments[id] = segment.ID
	}
	toRegulars := obj{"name": "Regulars", "body": "New cola.", "marketing_segment_id": segments[second.ID]}
	manager.PostJSON(textsPath+"/campaigns", merged(toRegulars, obj{"marketing_segment_id": segments[models.FirstStore]})).AssertInvalid("marketing_segment_id")
	manager.PostJSON(textsPath+"/campaigns", toRegulars).AssertFound()
	regulars, err := model.Query[models.TextCampaign]().First(ctx)
	must(t, err)
	manager.DeleteJSON(textsPath + "/campaigns/" + text(regulars.ID)).AssertFound()

	manager.PostJSON(textsPath+"/campaigns", obj{"name": "Cola", "body": "New cola."}).AssertFound()
	campaign, err := model.Query[models.TextCampaign]().First(ctx)
	must(t, err)
	signIn(client, models.RoleManager).PostJSON(textsPath+"/campaigns/"+text(campaign.ID)+"/schedule", obj{}).AssertNotFound()
	manager.PostJSON(textsPath+"/campaigns/"+text(campaign.ID)+"/schedule", obj{}).AssertFound()
	twilio.wantSent(t, "Craft Sodas: New cola. Reply STOP to stop.")

	last, err := model.Query[models.TextMessage]().OrderByDesc("id").First(ctx)
	must(t, err)
	twilio.post(t, "?message="+text(last.ID), url.Values{"MessageSid": {"SM1"}, "MessageStatus": {"undelivered"}, "ErrorCode": {"21610"}}, "secret").AssertStatus(204)
	if n, err := texts.Subscribers(there); err != nil || n != 0 {
		t.Fatalf("%d people still get the second store's texts: %v", n, err)
	}
	manager.Get(textsPath+"?store="+text(second.ID)).AssertPropCount("segments", 1).AssertProp("segments.0.id", segments[second.ID])
}

func TestPhoneNumbers(t *testing.T) {
	for typed, want := range map[string]string{
		"(260) 555-0102": samsPhone, "1-260-555-0102": samsPhone, "+1 260 555 0102": samsPhone, "+44 7700 900123": "+447700900123",
		"555-0102": "", "": "", "160-555-0102": "", "+0123456789": "",
	} {
		if got := texts.ParsePhone(typed); got != want {
			t.Errorf("%q is %q, not %q", typed, got, want)
		}
	}
}

func merged(all ...obj) obj {
	whole := obj{}
	for _, each := range all {
		maps.Copy(whole, each)
	}

	return whole
}
