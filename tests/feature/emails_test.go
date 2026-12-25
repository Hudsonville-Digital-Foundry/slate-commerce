package feature_test

import (
	"testing"

	"go.laravel.com/db"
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
