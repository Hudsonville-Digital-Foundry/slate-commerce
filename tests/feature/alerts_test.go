package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/alerts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// colleague works at the store and wants the alerts that are named.
func colleague(client *laraveltest.Client, role string, wanted ...string) models.User {
	return client.Create(factories.User, func(u *models.User) { u.Role, u.Alerts = role, new(db.NewJSON(wanted)) })
}

func TestStaffChooseTheirAlerts(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "wholesale", nil)
	owner := client.Create(factories.User)
	client.ActingAs(&owner).Get("/admin/account").AssertInertia("Admin/Account").AssertProp("chosen", []any{"orders", "sync", "backups"}).AssertPropCount("offered", 5)

	robin := client.Create(factories.User, func(u *models.User) { u.Role = models.RoleFulfillment })
	mine := client.ActingAs(&robin)
	mine.Get("/admin/account").AssertProp("chosen", []any{}).AssertPropCount("offered", 2)

	// Fulfillment staff can't open applications, and nobody knows of the last one...
	mine.WithoutRedirects().PutJSON("/admin/account/alerts", obj{"alerts": []string{"low_stock", "applications", "gossip"}}).AssertFound()
	client.Refresh(&robin)
	client.ActingAs(&robin).Get("/admin/account").AssertProp("chosen", []any{"low_stock"})

	enable(t, ctx, "repairs", nil)
	client.ActingAs(&robin).Get("/admin/account").AssertPropCount("offered", 3)
}

func TestStaffHearAboutANewOrder(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	robin, quiet := colleague(client, models.RoleFulfillment, alerts.Orders), colleague(client, models.RoleOwner)
	invited := client.Create(factories.User, func(u *models.User) { u.InvitedAt = new(time.Now()) })

	// An unsubscribe is about marketing, and never about work...
	must(t, marketing.Unsubscribe(ctx, robin.Email, marketing.SourceEmail))
	order, _ := paidOrder(t, client, 5, 1)
	deliverEvents(t, client)

	sent.AssertSentTimes[mails.Alert](1)
	sent.AssertSent(func(m mails.Alert, e *mail.Email) bool {
		return e.HasTo(robin.Email) && !e.HasTo(quiet.Email) && !e.HasTo(invited.Email) &&
			strings.Contains(e.Subject, order.Number) && strings.HasSuffix(m.URL, "/admin/orders/"+text(order.ID)) && len(m.Lines) == 1
	})
}

func TestOneBadAddressHoldsUpNobodyElse(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	bad, good := colleague(client, models.RoleOwner, alerts.Orders), colleague(client, models.RoleOwner, alerts.Orders)
	must(t, model.Update(ctx, &bad, db.Values{"email": "not an address"}))

	paidOrder(t, client, 5, 1)
	deliverEvents(t, client)
	client.Travel(time.Minute)
	deliverEvents(t, client)
	reached := 0
	for _, alert := range sent.Sent[mails.Alert]() {
		if alert.Email.HasTo(good.Email) {
			reached++
		}
	}
	if reached != 1 {
		t.Fatalf("the good address got %d emails", reached)
	}

	waiting, err := db.SelectOne[int64](ctx, "select count(*) from outbox_deliveries where subscriber = ? and status = 'pending' and attempts > 0", "alert:"+text(bad.ID))
	must(t, err)
	if waiting != 1 {
		t.Fatalf("%d emails wait for the bad address", waiting)
	}
}

func TestLowStockComesInOneEmail(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	robin := colleague(client, models.RoleFulfillment, alerts.LowStock)
	mug, shirt, plenty := sell(t, ctx, "Mug", 500, 5), sell(t, ctx, "Shirt", 500, 4), sell(t, ctx, "Pen", 500, 50)
	single := sell(t, ctx, "Rare card", 500, 1)
	count := func(v models.Variant, left int64) {
		must(t, inventory.SetOnHand(ctx, left, inventory.Movement{VariantID: v.ID, LocationID: mainLocation(t, ctx), Key: v.SKU + text(left)}))
	}

	count(mug, 4)
	count(mug, 3)
	count(mug, 2)
	count(shirt, 0)
	count(plenty, 10)
	count(single, 0)
	deliverEvents(t, client)
	must(t, client.Tick("low-stock"))
	deliverEvents(t, client)
	sent.AssertNothingSent()

	client.Travel(20 * time.Minute)
	must(t, client.Tick("low-stock"))
	deliverEvents(t, client)
	sent.AssertSentTimes[mails.Alert](1)
	sent.AssertSent(func(m mails.Alert, e *mail.Email) bool {
		return e.HasTo(robin.Email) && len(m.Lines) == 2 && m.Lines[0].Value == "Sold out" && m.Lines[1].Value == "2 left"
	})

	// Selling the rest of what is low already isn't news, but running low again is...
	count(mug, 1)
	count(shirt, 20)
	count(shirt, 3)
	deliverEvents(t, client)
	client.Travel(20 * time.Minute)
	must(t, client.Tick("low-stock"))
	deliverEvents(t, client)
	sent.AssertSentTimes[mails.Alert](2)
	sent.AssertSent(func(m mails.Alert, _ *mail.Email) bool { return m.Title == "Shirt is almost gone" })
}

func TestStaffHearAboutRepairs(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "repairs", nil)
	sent := mailtest.New(client)
	desk, bench := colleague(client, models.RoleFulfillment, alerts.Repairs), colleague(client, models.RoleFulfillment, alerts.Repairs)
	shopper := models.Customer{Email: new("shopper@example.com"), FirstName: "Sam"}
	must(t, model.Create(ctx, &shopper))
	atDesk := client.ActingAs(&desk).WithoutRedirects()
	atDesk.PostJSON("/admin/repairs", ticket(t, ctx, shopper.ID)).AssertFound()
	deliverEvents(t, client)

	// Whoever took it in knows already...
	sent.AssertSentTimes[mails.Alert](1)
	sent.AssertSent(func(m mails.Alert, e *mail.Email) bool {
		return e.HasTo(bench.Email) && strings.Contains(m.Title, "Game console")
	})

	repair := theRepair(t, ctx)
	atDesk.PutJSON("/admin/repairs/"+text(repair.ID)+"/status", obj{"status": "estimated"}).AssertFound()
	must(t, repairs.Answer(ctx, repair.ID, true, theRepair(t, ctx).Total()))
	deliverEvents(t, client)
	sent.AssertSentTimes[mails.Alert](3)
	sent.AssertSent(func(m mails.Alert, e *mail.Email) bool {
		return e.HasTo(desk.Email) && strings.HasSuffix(m.Title, "was approved")
	})
}

func TestStaffHearAboutApplications(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	manager, listed := colleague(client, models.RoleManager, alerts.Applications), colleague(client, models.RoleOwner, alerts.Applications)
	colleague(client, models.RoleFulfillment, alerts.Applications)
	takeApplications(t, ctx, db.Values{"notify_email": listed.Email})
	apply(t, client, "shop@example.com")
	deliverEvents(t, client)

	// The address in the wholesale settings has its own email about this...
	sent.AssertSentTimes[mails.Application](1)
	sent.AssertSentTimes[mails.Alert](1)
	sent.AssertSent(func(_ mails.Alert, e *mail.Email) bool { return e.HasTo(manager.Email) })
}
