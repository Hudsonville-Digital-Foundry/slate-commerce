package feature_test

import (
	"context"
	"errors"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/bootstrap"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
	"github.com/hudsonville-digital-foundry/slate-commerce/texting"
)

func TestNothingLeavesAPausedStore(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("local"), laraveltest.Env(map[string]string{"MAIL_MAILER": "resend", "RESEND_API_KEY": "re_1"}))
	fake := httpclienttest.New(client).Respond("api.resend.com/*", httpclienttest.JSON(obj{"id": "1"}))
	askForCode := func() *webtest.Response {
		return client.PostJSON(api+"/account/sign-ins", obj{"email": "robin@example.com"})
	}

	client.Command("pause").AssertSuccessful()
	askForCode().AssertStatus(503)
	if sent := fake.Sent(); len(sent) != 0 {
		t.Fatalf("sent: %v", sent[0].URL)
	}

	client.Command("resume").AssertSuccessful()
	askForCode().AssertCreated()
	if sent := fake.Sent(); len(sent) != 1 {
		t.Fatalf("sent %d requests", len(sent))
	}
}

func TestAPausedStoreSendsNoTexts(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("local"))
	twilio := newTwilio(t, client)
	twilio.texted(t, samsPhone, "JOIN")

	client.Command("pause").AssertSuccessful()
	twilio.wantSent(t)

	provider, found := module.From(client.Context()).Texter("twilio")
	if !found {
		t.Fatal("twilio isn't there")
	}
	if err := provider.Send(client.Context(), texting.Text{To: samsPhone, Body: "Hello"}); !errors.Is(err, pause.Err) {
		t.Fatalf("got %v", err)
	}

	client.Command("resume").AssertSuccessful()
	twilio.wantSent(t, "you get our texts now")
}

// A new tick has to go through pause.Quiet, unless it only looks at Slate itself.
func TestBackgroundWorkWaitsWhileTheStoreIsPaused(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("local"))
	client.Command("pause").AssertSuccessful()

	app, err := laravel.New(bootstrap.Options())
	must(t, err)
	t.Cleanup(func() { _ = app.Close() })

	// Work that isn't paused can't use the database, and says so...
	ctx, cancel := context.WithCancel(client.Context())
	cancel()

	for _, tick := range app.Ticks() {
		if tick.Name == "monitor" {
			continue
		}
		if err := tick.Run(ctx); err != nil {
			t.Errorf("%s runs in a paused store: %v", tick.Name, err)
		}
	}

	client.Command("resume").AssertSuccessful()
	for _, tick := range app.Ticks() {
		if tick.Name == "deliver-events" && tick.Run(ctx) == nil {
			t.Error("a tick that runs without a database doesn't show that it was paused")
		}
	}
}

func TestTheOwnerSwitchesARestoredStoreOn(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("local")).WithoutRedirects()
	ctx, now := client.Context(), date.Now(client.Context())
	must(t, client.Disk("local").Put(ctx, "paused", []byte("2027-01-01T02:00:00Z\n")))
	must(t, model.Create(ctx, &models.MarketingCampaign{StoreID: models.FirstStore, Name: "Sale", Status: models.CampaignScheduled, ScheduledAt: new(now.Add(-time.Hour))}))

	manager, owner := signIn(client.NewBrowser(), models.RoleManager), signIn(client, models.RoleOwner)

	manager.Get("/admin").AssertProp("paused", true)
	manager.Get("/admin/pause").AssertForbidden()
	manager.Delete("/admin/pause").AssertForbidden()

	owner.Get("/admin/pause").AssertInertia("Admin/Pause").AssertProp("backup_from", "2027-01-01T02:00:00Z").
		AssertProp("waiting.0.name", "Marketing emails").AssertProp("waiting.0.waiting", 1)
	owner.Delete("/admin/pause").AssertRedirect("/admin")
	owner.Get("/admin").AssertProp("paused", false)
	owner.Get("/admin/pause").AssertRedirect("/admin")
}

func TestAPausedStoreLeavesTheBucketAlone(t *testing.T) {
	bucket := newBucket(t)
	client := tests.New(t, laraveltest.FakeDisk("public", "local"), laraveltest.Env(bucket.settings()))
	manager := signIn(client, models.RoleManager)
	picture := upload(manager, photo(t, 300, 300, 0)).AssertSuccessful().JSON[obj]()["url"].(string)
	before := len(bucket.names())

	client.Command("pause").AssertSuccessful()
	client.Command("images:process").AssertFailed()
	upload(manager, photo(t, 400, 300, 0)).AssertSuccessful()
	if after := len(bucket.names()); after != before {
		t.Fatalf("the bucket went from %d files to %d", before, after)
	}

	client.Get(picture).AssertOK()
}
