package feature_test

import (
	"encoding/json"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// Someone can leave the marketing emails, and still has to hear about their
// order. Staff may shop at the store with the same address.
func TestLeavingMarketingStopsNoOtherEmail(t *testing.T) {
	for _, reason := range []string{models.SuppressedUnsubscribed, models.SuppressedComplained, models.SuppressedBounced} {
		t.Run(reason, func(t *testing.T) {
			client := tests.New(t)
			ctx := client.Context()
			sent := mailtest.New(client)
			const email = "shopper@example.com"

			if reason == models.SuppressedUnsubscribed {
				must(t, marketing.Unsubscribe(ctx, email, marketing.SourceEmail))
			} else {
				must(t, marketing.Suppress(ctx, email, reason))
			}

			order, _ := paidOrder(t, client, 5, 1)
			path := "/admin/orders/" + text(order.ID)
			manager := signIn(client, models.RoleManager).WithoutRedirects()
			manager.PostJSON(path+"/fulfillments", obj{}).AssertFound()
			manager.PostJSON(path+"/refunds", obj{"key": "1", "amount": 500}).AssertFound()

			enable(t, ctx, "repairs", nil)
			manager.PostJSON("/admin/repairs", ticket(t, ctx, customerByEmail(t, ctx, email).ID)).AssertFound()

			takeApplications(t, ctx, db.Values{"notify_email": email})
			apply(t, client, "shop@example.com")
			deliverEvents(t, client)
			askForCode(t, client, sent, email)

			sent.AssertSentTimes[mails.Order](3)
			sent.AssertSentTimes[mails.Repair](1)
			sent.AssertSent(func(_ mails.Application, e *mail.Email) bool { return e.HasTo(email) })
		})
	}
}

func TestMarketingCanHaveAMailAccountOfItsOwn(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"MAIL_MAILER": "resend", "RESEND_API_KEY": "re_main", "MARKETING_RESEND_API_KEY": "re_marketing", "MAIL_FROM_ADDRESS": "orders@example.com",
	})).Freeze()
	ctx := client.Context()
	_, there := secondStore(t, client)
	type email struct{ key, from string }
	sent := map[string][]email{}
	httpclienttest.New(client).PreventStrayRequests().Respond("api.resend.com/emails", httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
		var body struct {
			From string   `json:"from"`
			To   []string `json:"to"`
		}
		must(t, json.Unmarshal(r.Body, &body))
		sent[body.To[0]] = append(sent[body.To[0]], email{strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), body.From})

		return httpclienttest.JSON(obj{"id": "1"})
	}))
	want := func(to, key, from string) {
		t.Helper()
		if got := sent[to]; len(got) != 1 || got[0].key != key || !strings.Contains(got[0].from, from) {
			t.Errorf("%s got %+v, not one from %s with %s", to, got, from, key)
		}
		delete(sent, to)
	}

	manager := signIn(client.NewBrowser(), models.RoleManager).WithoutRedirects()
	manager.Get("/admin/marketing").AssertProp("own_account", true)
	settings := obj{
		"postal_address": "1 Main St", "consent_text": "News", "signup_form": true, "signup_text": "News", "product_path": "/products/{handle}",
	}
	manager.PutJSON("/admin/marketing/settings", merged(settings, obj{"sender": "news"})).AssertInvalid("sender")
	manager.PutJSON("/admin/marketing/settings", merged(settings, obj{"sender": "hello@news.example.com"})).AssertFound()

	// Only the first store has a sender for the second account...
	subscribers(t, ctx, "games@example.com")
	subscribers(t, there, "sodas@example.com")
	must(t, marketing.Schedule(ctx, campaign(t, ctx).ID, nil))
	must(t, marketing.Schedule(there, campaign(t, there).ID, nil))
	work(t, client, 0)
	want("games@example.com", "re_marketing", "hello@news.example.com")
	want("sodas@example.com", "re_main", "hello@sodas.example.com")

	client.PostJSON(api+"/signups", obj{"email": "new@example.com"}).AssertNoContent()
	want("new@example.com", "re_marketing", "hello@news.example.com")

	client.PostJSON(api+"/account/sign-ins", obj{"email": "games@example.com"}).AssertCreated()
	want("games@example.com", "re_main", "orders@example.com")
}
