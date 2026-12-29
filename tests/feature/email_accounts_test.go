package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/mailers"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

var noMail = map[string]string{
	"MAIL_MAILER": "log", "SENDGRID_API_KEY": "", "RESEND_API_KEY": "", "MARKETING_SENDGRID_API_KEY": "", "MARKETING_RESEND_API_KEY": "",
	"MAIL_FROM_ADDRESS": "hello@bücher.example", "MAIL_FROM_NAME": "Corner Shop",
}

func TestAnOwnerSetsUpEmailInTheAdmin(t *testing.T) {
	client := tests.New(t, laraveltest.Env(noMail)).Freeze()
	ctx := client.Context()
	fake := httpclienttest.New(client).PreventStrayRequests().
		Respond("api.sendgrid.com/*", httpclienttest.JSON(nil).WithStatus(202)).Respond("api.resend.com/*", httpclienttest.JSON(obj{"id": "1"}))
	owner := signIn(client, models.RoleOwner)

	owner.Get("/admin/email").AssertProp("account.service", "log").AssertProp("account.saved", false)
	owner.PostJSON("/admin/email/tests", obj{}).AssertInvalid("test")

	form := obj{"service": "sendgrid", "sender": "orders@example.com", "key": "", "port": 587}
	owner.PutJSON("/admin/email", form).AssertInvalid("key")
	form["key"] = " SG.secret\n"
	owner.PutJSON("/admin/email", form).AssertRedirectContains("")
	page := owner.Get("/admin/email").AssertProp("account.service", "sendgrid").AssertProp("account.has_key", true).AssertProp("account.saved", true)
	if strings.Contains(page.Body, "SG.secret") {
		t.Error("the page shows the key")
	}
	kept, err := db.Select[string](ctx, "select settings from email_accounts")
	must(t, err)
	if len(kept) != 1 || strings.Contains(kept[0], "SG.secret") {
		t.Errorf("stored %q", kept)
	}

	owner.PostJSON("/admin/email/tests", obj{}).AssertRedirectContains("")
	sent := fake.Sent()[0]
	if body := string(sent.Body); sent.Header.Get("Authorization") != "Bearer SG.secret" || !strings.Contains(body, `"from":{"email":"orders@example.com","name":"Corner Shop"}`) {
		t.Errorf("sent %s", body)
	}

	// The key stays when only the sender changes, but it isn't one for another service
	form["key"], form["sender"] = "", "shop@example.com"
	owner.PutJSON("/admin/email", form).AssertRedirectContains("")
	form["service"] = "resend"
	owner.PutJSON("/admin/email", form).AssertInvalid("key")
	must(t, mail.To(mail.Addr("robin@example.com")).Send(ctx, mail.Message{Subject: "Hi", Text: "Hi"}))
	if sent := fake.Sent()[1]; sent.Header.Get("Authorization") != "Bearer SG.secret" || !strings.Contains(string(sent.Body), "shop@example.com") {
		t.Errorf("sent %s", sent.Body)
	}

	// Another store has its own name, and its own address if it wants
	other := models.Store{Name: "Soda Shop", URL: new("http://soda.example.com")}
	must(t, model.Create(ctx, &other))
	from := func() string {
		shop, err := store.Find(ctx, other.ID)
		must(t, err)
		must(t, mail.To(mail.Addr("robin@example.com")).Send(ctx, mail.Message{From: shop.Sender, Subject: "Hi", Text: "Hi"}))
		all := fake.Sent()

		return string(all[len(all)-1].Body)
	}
	if body := from(); !strings.Contains(body, `"from":{"email":"shop@example.com","name":"Soda Shop"}`) {
		t.Errorf("without an address: %s", body)
	}
	must(t, model.Update(ctx, &other, db.Values{"email": "hi@soda.example.com"}))
	if body := from(); !strings.Contains(body, `"from":{"email":"hi@soda.example.com","name":"Soda Shop"}`) {
		t.Errorf("with an address: %s", body)
	}
	must(t, model.Update(ctx, &other, db.Values{"email": "hello@bücher.example"}))
	if body := from(); !strings.Contains(body, `"from":{"email":"hello@xn--bcher-kva.example","name":"Soda Shop"}`) {
		t.Errorf("with the address from the server's settings: %s", body)
	}

	owner.DeleteJSON("/admin/email", obj{}).AssertRedirectContains("")
	owner.Get("/admin/email").AssertProp("account.service", "log").AssertProp("account.saved", false)
	if !marketing.OnlyLogged(ctx) {
		t.Error("it still sends")
	}
}

func TestEmailInTheServerSettingsKeepsWorking(t *testing.T) {
	client := tests.New(t, laraveltest.Env(noMail), laraveltest.Env(map[string]string{
		"MAIL_MAILER": "sendgrid", "SENDGRID_API_KEY": "SG.server", "MARKETING_RESEND_API_KEY": "re_server",
	})).Freeze()
	ctx := client.Context()
	fake := httpclienttest.New(client).PreventStrayRequests().Respond("api.sendgrid.com/*", httpclienttest.JSON(nil).WithStatus(202))
	owner := signIn(client, models.RoleOwner)
	send := func() (string, string) {
		must(t, mail.To(mail.Addr("robin@example.com")).Send(ctx, mail.Message{Subject: "Hi", Text: "Hi"}))
		all := fake.Sent()

		return all[len(all)-1].Header.Get("Authorization"), string(all[len(all)-1].Body)
	}

	page := owner.Get("/admin/email").AssertProp("account.service", "sendgrid").AssertProp("account.saved", false).
		AssertProp("account.has_key", true).AssertProp("marketing.service", "resend")
	if strings.Contains(page.Body, "SG.server") || strings.Contains(page.Body, "re_server") {
		t.Error("the page shows a key")
	}
	if key, body := send(); key != "Bearer SG.server" || !strings.Contains(body, "hello@xn--bcher-kva.example") {
		t.Errorf("sent with %s: %s", key, body)
	}

	// Someone who only changes the sender doesn't need the key again
	owner.PutJSON("/admin/email", obj{"service": "sendgrid", "sender": "orders@example.com"}).AssertRedirectContains("")
	if key, body := send(); key != "Bearer SG.server" || !strings.Contains(body, "orders@example.com") {
		t.Errorf("sent with %s: %s", key, body)
	}

	// Without a second account in the admin, the one on the server is off too
	owner.PutJSON("/admin/email/marketing", obj{"service": ""}).AssertRedirectContains("")
	if own, err := marketing.HasAccount(ctx); err != nil || own {
		t.Errorf("marketing still has its own account: %v", err)
	}
}

func TestMarketingGetsASecondAccountInTheAdmin(t *testing.T) {
	client := tests.New(t, laraveltest.Env(noMail)).Freeze()
	ctx := client.Context()
	fake := httpclienttest.New(client).PreventStrayRequests().
		Respond("api.sendgrid.com/*", httpclienttest.JSON(nil).WithStatus(202)).Respond("api.resend.com/*", httpclienttest.JSON(obj{"id": "1"}))
	owner := signIn(client, models.RoleOwner)
	owner.PutJSON("/admin/email", obj{"service": "sendgrid", "sender": "orders@example.com", "key": "SG.1"}).AssertRedirectContains("")
	owner.PutJSON("/admin/email/marketing", obj{"service": "smtp", "key": "x"}).AssertInvalid("service")
	owner.PutJSON("/admin/email/marketing", obj{"service": "resend"}).AssertInvalid("key")
	owner.PutJSON("/admin/email/marketing", obj{"service": "resend", "key": "re_2"}).AssertRedirectContains("")

	subscribers(t, ctx, "a@example.com")
	made := campaign(t, ctx)
	marketingSettings(t, ctx, db.Values{"sender": "hello@news.example.com"})
	must(t, marketing.Schedule(ctx, made.ID, nil))
	work(t, client, 0)

	if sent := fake.Sent(); len(sent) != 1 || sent[0].Header.Get("Authorization") != "Bearer re_2" || !strings.Contains(string(sent[0].Body), "hello@news.example.com") {
		t.Fatalf("sent %d", len(sent))
	}
	owner.Get("/admin/marketing/settings").AssertProp("own_account", true)
	owner.Get("/admin/email").AssertProp("own_account", true).AssertProp("webhooks.0.service", "sendgrid").AssertProp("webhooks.1.service", "resend")

	owner.PutJSON("/admin/email/marketing", obj{"service": ""}).AssertRedirectContains("")
	client.AssertDatabaseMissing("email_accounts", db.Values{"purpose": "marketing"})
}

func TestAMailServerInTheAdmin(t *testing.T) {
	server := newMailServer(t)
	client := tests.New(t, laraveltest.Env(noMail), laraveltest.FakeDisk("local"))
	owner := signIn(client, models.RoleOwner)
	form := obj{"service": "smtp", "sender": "orders@example.com", "host": "127.0.0.1", "port": server.port, "username": "shop", "unencrypted": true}

	owner.PutJSON("/admin/email", form).AssertInvalid("password")
	form["password"] = "p$ss"
	owner.PutJSON("/admin/email", form).AssertRedirectContains("")
	form["password"] = ""
	owner.PutJSON("/admin/email", form).AssertRedirectContains("")
	owner.PostJSON("/admin/email/tests", obj{}).AssertRedirectContains("")
	if len(server.received) != 1 || server.received[0].password != "p$ss" || server.received[0].from != "orders@example.com" {
		t.Fatalf("got %+v", server.received)
	}

	// The password doesn't go to a server that someone else may own
	form["host"] = "mail.example.net"
	owner.PutJSON("/admin/email", form).AssertInvalid("password")
	for field, wrong := range map[string]any{"host": "smtp.example.com:587", "port": 0, "sender": "nobody", "service": "log"} {
		bad := obj{"service": "smtp", "sender": "orders@example.com", "host": "127.0.0.1", "port": 25}
		bad[field] = wrong
		owner.PutJSON("/admin/email", bad).AssertInvalid(field)
	}

	server.refusal = "550 5.7.1 Relaying denied"
	if reason := owner.PostJSON("/admin/email/tests", obj{}).AssertInvalid("test").Body; !strings.Contains(reason, "Relaying denied") || strings.Contains(reason, "smtp:") {
		t.Errorf("got %s", reason)
	}
	server.refusal = ""

	client.Command("pause").AssertSuccessful()
	if reason := owner.PostJSON("/admin/email/tests", obj{}).AssertInvalid("test").Body; !strings.Contains(reason, "paused") {
		t.Errorf("paused: %s", reason)
	}
}

func TestAWrongKeyIsExplained(t *testing.T) {
	client := tests.New(t, laraveltest.Env(noMail))
	httpclienttest.New(client).Respond("api.sendgrid.com/*", httpclienttest.JSON(obj{"errors": []obj{{"message": "The provided authorization grant is invalid"}}}).WithStatus(401))
	owner := signIn(client, models.RoleOwner)
	owner.PutJSON("/admin/email", obj{"service": "sendgrid", "sender": "orders@example.com", "key": "SG.1"}).AssertRedirectContains("")

	if reason := owner.PostJSON("/admin/email/tests", obj{}).AssertInvalid("test").Body; !strings.Contains(reason, "SendGrid didn't accept the API key") {
		t.Errorf("got %s", reason)
	}
}

func TestOnlyThoseWhoMayChangeWhatSendsEmail(t *testing.T) {
	client := tests.New(t)
	signIn(client.NewBrowser(), models.RoleManager).Get("/admin/email").AssertForbidden()
	signInAllowed(t, client.NewBrowser(), access.ManageModules).Get("/admin/email").AssertForbidden()
	signInAllowed(t, client.NewBrowser(), access.ManageEmail).Get("/admin/email").AssertOK()

	if err := mailers.SaveMain(client.Context(), mailers.Account{Service: "ses", Sender: "a@example.com"}); err == nil {
		t.Error("chose a service that the form doesn't have")
	}
}
