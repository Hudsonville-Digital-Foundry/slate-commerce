package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/alerts"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

// pass lets some minutes go by, one at a time.
func (s *syncTest) pass(minutes int) {
	s.t.Helper()

	for range minutes {
		s.client.Travel(time.Minute)
		must(s.t, s.client.Tick("sync-1"))
		must(s.t, s.client.Tick("sync-outages"))
		deliverEvents(s.t, s.client)
	}
}

func TestStaffHearWhenASyncStopsAndWhenItWorksAgain(t *testing.T) {
	s := newSync(t)
	sent := mailtest.New(s.client)
	robin := colleague(s.client, models.RoleOwner, alerts.Sync)
	colleague(s.client, models.RoleFulfillment, alerts.Sync)
	colleague(s.client, models.RoleOwner, alerts.Orders)
	s.shopify.add("Mug", "MUG", "12.00", 5)
	shopify := s.connect("shopify")
	s.run()
	down := func(string) httpclienttest.Answer { return httpclienttest.FailedConnection() }

	// A hiccup is nobody's business...
	s.shopify.before = down
	s.pass(5)
	s.shopify.before = nil
	s.pass(30)
	s.healthy()
	sent.AssertNothingSent()

	s.shopify.before = down
	s.pass(12)
	sent.AssertNothingSent()
	s.pass(120)
	sent.AssertSentTimes[mails.Alert](1)
	sent.AssertSent(func(m mails.Alert, e *mail.Email) bool {
		return e.HasTo(robin.Email) && m.Title == shopify.Name+" stopped syncing" && strings.Contains(m.Text, "15 minutes") &&
			strings.HasSuffix(m.URL, "/admin/sync/connections/"+text(shopify.ID))
	})

	// Asking for another try isn't the same as working again...
	must(t, syncing.CheckNow(s.ctx, s.reload(shopify), false))
	must(t, s.client.Tick("sync-outages"))
	deliverEvents(t, s.client)
	sent.AssertSentTimes[mails.Alert](1)

	s.shopify.before = nil
	s.pass(5)
	s.healthy()
	sent.AssertSentTimes[mails.Alert](2)
	sent.AssertSent(func(m mails.Alert, _ *mail.Email) bool {
		return m.Title == shopify.Name+" is syncing again" && strings.Contains(m.Text, "2 hours")
	})

	// Whoever pauses it knows.
	s.shopify.before = down
	s.pass(5)
	must(t, syncing.Pause(s.ctx, s.reload(shopify), true))
	s.pass(30)
	sent.AssertSentTimes[mails.Alert](2)
}

func TestStaffHearRightAwayThatTheyHaveToSignInAgain(t *testing.T) {
	s := newSync(t)
	sent := mailtest.New(s.client)
	colleague(s.client, models.RoleOwner, alerts.Sync)
	s.lightspeed.add("Mug", "MUG", "12.00", 5)
	s.connect("lightspeed")
	s.run()

	s.lightspeed.refreshToken = "revoked"
	s.client.Travel(2 * time.Hour)
	s.pass(1)
	sent.AssertSentTimes[mails.Alert](1)
	sent.AssertSent(func(m mails.Alert, _ *mail.Email) bool { return strings.Contains(m.Text, "sign in again") })
}

func TestALongReadThatGetsFurtherIsNoOutage(t *testing.T) {
	s := newSync(t)
	sent := mailtest.New(s.client)
	colleague(s.client, models.RoleOwner, alerts.Sync)
	lightspeed := s.interruptLightspeed()
	must(t, s.client.Tick("sync-outages"))

	s.client.Travel(time.Minute)
	s.lightspeed.before = func(_, path string) httpclienttest.Answer {
		if strings.HasSuffix(path, "/Item.json") && len(s.lightspeed.reads) == 1 {
			s.want("failures while it is reading", s.reload(lightspeed).Failures, 0)
			s.client.Travel(time.Hour)
			must(t, s.client.Tick("sync-outages"))

			return httpclienttest.FailedConnection()
		}

		return nil
	}
	s.lightspeed.pageSize = 1
	must(t, s.client.Tick("sync-1"))
	s.want("failures", s.reload(lightspeed).Failures, 1)
	must(t, s.client.Tick("sync-outages"))
	deliverEvents(t, s.client)
	sent.AssertNothingSent()
}
