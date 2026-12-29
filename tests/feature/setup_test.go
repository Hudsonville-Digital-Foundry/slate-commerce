package feature_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func setupLink(t testing.TB, client *laraveltest.Client) string {
	t.Helper()
	link := strings.TrimSpace(client.Command("setup:link").AssertSuccessful().Stdout)

	path, ours := strings.CutPrefix(link, "http://localhost:8000")
	if !ours || strings.Contains(path, "\n") {
		t.Fatalf("the installer can't use %q", link)
	}

	return path
}

func TestTheFirstOwnerMakesAnAccountWithTheLinkFromTheServer(t *testing.T) {
	client := tests.New(t)
	client.Get("/login").AssertInertia("Login").AssertProp("unclaimed", true)
	account := obj{"name": "Kit", "email": "Kit@Example.com", "password": strongPassword}

	// Whoever finds the store first can't take it...
	guess := "/admin/first-account/guess"
	client.Get(guess).AssertOK().AssertInertia("FirstAccount").AssertProp("works", false).AssertProp("taken", false)
	client.PostJSON(guess, account).AssertInvalid("name")

	old := setupLink(t, client)
	link := setupLink(t, client)
	client.PostJSON(old, account).AssertInvalid("name")
	client.Get(link).AssertProp("works", true)
	client.PostJSON(link, obj{"name": "Kit", "email": "kit@example.com", "password": "short"}).AssertInvalid("password")
	client.WithoutRedirects().PostJSON(link, account).AssertRedirect("/admin/setup")

	owner := staffByEmail(t, client, "kit@example.com")
	if owner.Role != models.RoleOwner || owner.NewsSeen == nil {
		t.Fatalf("role %q, news seen: %v", owner.Role, owner.NewsSeen)
	}
	client.Get("/admin").AssertInertia("Admin/Dashboard")

	// It works once...
	stranger := client.NewBrowser()
	stranger.Get(link).AssertProp("works", false).AssertProp("taken", true)
	stranger.PostJSON(link, obj{"name": "Sam", "email": "sam@example.com", "password": strongPassword}).AssertInvalid("name")
	stranger.Get("/login").AssertProp("unclaimed", false)
	client.Command("setup:link").AssertFailed()
	assertSignsIn(t, client, owner.Email)
}

func TestTheServerKnowsTheLinkFromACommand(t *testing.T) {
	client := tests.New(t)
	setupLink(t, client)

	if kept, err := db.Table("cache").WhereLike("key", "%first-owner", true).Count(client.Context()); err != nil || kept != 1 {
		t.Fatalf("%d links in the database, %v", kept, err)
	}
}

func TestTheLinkForTheFirstOwnerRunsOut(t *testing.T) {
	client := tests.New(t)
	link := setupLink(t, client)

	client.Travel(25 * time.Hour)
	client.Get(link).AssertProp("works", false)
	client.PostJSON(link, obj{"name": "Kit", "email": "kit@example.com", "password": strongPassword}).AssertInvalid("name")
}

type setupStep struct {
	ID     string `json:"id"`
	Done   bool   `json:"done"`
	Waived bool   `json:"waived"`
	Mine   bool   `json:"mine"`
}

// steps returns what Home still lists, and whether each step is open.
func steps(t testing.TB, browser *laraveltest.Client) map[string]setupStep {
	t.Helper()

	found := map[string]setupStep{}
	for _, step := range browser.Get("/admin").AssertOK().Prop[[]setupStep]("setup") {
		found[step.ID] = step
	}

	return found
}

func TestHomeShowsWhatANewStoreStillNeeds(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	manager := signIn(client.NewBrowser(), models.RoleManager)

	now := steps(t, manager)
	for id, step := range now {
		if step.Done || step.Waived {
			t.Errorf("%s is done in a new store", id)
		}
	}
	if !now["delivery"].Mine || now["payments"].Mine || now["email"].Mine {
		t.Fatalf("a manager gets the wrong steps: %v", now)
	}

	// Shoppers can't see a draft...
	draft := productForm()
	draft["status"] = models.ProductDraft
	manager.PostJSON("/admin/products", draft)
	if steps(t, manager)["products"].Done {
		t.Fatal("a draft counts as a product")
	}

	sell(t, ctx, "Mug", 1000, 5)
	manager.PostJSON("/admin/settings/shipping-rates", obj{"name": "Standard", "amount": 500, "countries": []string{"US"}, "active": true})
	manager.PostJSON("/admin/settings/tax-rates", obj{"name": "Sales tax", "country": "US", "region": "MI", "rate_ppm": 60_000})
	now = steps(t, manager)
	if !now["products"].Done || !now["delivery"].Done || !now["tax"].Done || now["payments"].Done || now["order"].Done {
		t.Fatalf("got %v", now)
	}

	enable(t, ctx, "test_payments", nil)
	must(t, model.Create(ctx, &models.Order{Number: "1001", Status: models.OrderOpen, Source: models.SourceOnline, PaymentStatus: models.PaymentPaid, FulfillmentStatus: models.Unfulfilled, Currency: "USD", PlacedAt: time.Now()}))
	owner := signIn(client.NewBrowser(), models.RoleOwner)
	owner.PutJSON("/admin/stores/1", obj{"name": "Robin's Mugs", "site_url": "https://www.example.com"})
	now = steps(t, owner)
	if !now["payments"].Done || !now["order"].Done || !now["store"].Done || !now["site"].Done || now["email"].Done {
		t.Fatalf("got %v", now)
	}

	signIn(client.NewBrowser(), models.RoleFulfillment).Get("/admin").AssertPropMissing("setup")
}

func TestTestKeysKeepALiveStoreFromBeingReady(t *testing.T) {
	client := production(t, "https://example.com")
	ctx := client.Context()
	newStripeTax(client).Respond("api.stripe.com/v1/checkout/sessions?*", httpclienttest.JSON(obj{"data": []obj{}}))
	owner := signIn(client, models.RoleOwner)
	if live, asked := steps(t, owner)["live"]; !asked || live.Done {
		t.Fatalf("got %v", live)
	}

	must(t, module.From(ctx).Configure(ctx, "stripe", false, module.Settings{"secret_key": "sk_live_1", "webhook_secret": "whsec_1"}))
	if steps(t, owner)["live"].Done {
		t.Fatal("a payment module that is off counts")
	}

	enable(t, ctx, "stripe", module.Settings{"secret_key": "sk_live_1", "webhook_secret": "whsec_1"})
	if !steps(t, owner)["live"].Done {
		t.Fatal("live keys don't count")
	}

	enable(t, ctx, "stripe_tax", module.Settings{"secret_key": "sk_test_1"})
	if steps(t, owner)["live"].Done {
		t.Fatal("a test key for tax counts as live")
	}
	owner.Get("/admin/setup/live").AssertInertia("Admin/Setup").AssertProp("test_tax.0.id", "stripe_tax")
}

func TestSomeoneTellsSlateNotToWaitForAStep(t *testing.T) {
	client := tests.New(t)
	owner := signIn(client.NewBrowser(), models.RoleOwner)
	manager := signIn(client.NewBrowser(), models.RoleManager)

	manager.PutJSON("/admin/setup/tax/waiver", obj{})
	manager.PutJSON("/admin/setup/tax/waiver", obj{})
	if tax := steps(t, owner)["tax"]; !tax.Waived || tax.Done {
		t.Fatalf("got %v", tax)
	}

	manager.PutJSON("/admin/setup/backups/waiver", obj{}).AssertNotFound()
	manager.PutJSON("/admin/setup/nonsense/waiver", obj{}).AssertNotFound()
	signIn(client.NewBrowser(), models.RoleFulfillment).PutJSON("/admin/setup/tax/waiver", obj{}).AssertForbidden()

	owner.DeleteJSON("/admin/setup/tax/waiver")
	if steps(t, owner)["tax"].Waived {
		t.Fatal("still waived")
	}
}

func TestAStoreIsNotReadyWhileSomeoneElseHasWorkLeft(t *testing.T) {
	client := tests.New(t)
	owner := signIn(client.NewBrowser(), models.RoleOwner)
	some := signInAllowed(t, client.NewBrowser(), access.ManageModules, access.ManageSystem, access.ManageEmail, access.PublishSite)

	for _, step := range some.Get("/admin/setup/finish").Prop[[]setupStep]("steps") {
		some.PutJSON("/admin/setup/"+step.ID+"/waiver", obj{})
	}
	some.Get("/admin/setup/finish").AssertProp("ready", false)

	for id := range steps(t, owner) {
		owner.PutJSON("/admin/setup/"+id+"/waiver", obj{})
	}
	some.Get("/admin/setup/finish").AssertProp("ready", true)
}

func TestEachStoreHasItsOwnSteps(t *testing.T) {
	client := tests.New(t)
	second, _ := secondStore(t, client)
	owner := signIn(client, models.RoleOwner)
	owner.PutJSON("/admin/setup/delivery/waiver", obj{})

	owner.Get("/admin?store=" + text(second.ID))
	now := steps(t, owner)
	if _, asked := now["store"]; asked || now["delivery"].Waived {
		t.Fatalf("got %v", now)
	}
}

func TestTheSetupWalksThroughEveryStep(t *testing.T) {
	client := tests.New(t)
	owner := signIn(client, models.RoleOwner)

	owner.WithoutRedirects().Get("/admin/setup").AssertRedirect("/admin/setup/kinds")
	page := owner.Get("/admin/setup/kinds").AssertOK().AssertInertia("Admin/Setup")
	for _, step := range page.Prop[[]setupStep]("steps") {
		owner.Get("/admin/setup/"+step.ID).AssertOK().AssertProp("step", step.ID)
	}
	owner.Get("/admin/setup/finish").AssertOK()
	owner.Get("/admin/setup/nonsense").AssertNotFound()

	// It picks up at the first thing that's open...
	owner.PutJSON("/admin/setup/store/waiver", obj{})
	owner.WithoutRedirects().Get("/admin/setup").AssertRedirect("/admin/setup/email")

	manager := signIn(client.NewBrowser(), models.RoleManager)
	manager.WithoutRedirects().Get("/admin/setup").AssertRedirect("/admin/setup/products")
	manager.Get("/admin/setup/payments").AssertNotFound()
	manager.Get("/admin/setup/kinds").AssertNotFound()
	packer := client.Create(factories.User, func(u *models.User) { u.Role = models.RoleFulfillment })
	client.NewBrowser().ActingAs(&packer).Get("/admin/setup").AssertForbidden()
}

func TestTheKindOfShopSwitchesOnItsModules(t *testing.T) {
	client := tests.New(t)
	owner := signIn(client, models.RoleOwner).WithoutRedirects()

	owner.PostJSON("/admin/setup/kinds", obj{"kinds": []string{}}).AssertRedirect("/admin/setup/store")
	owner.PostJSON("/admin/setup/kinds", obj{"kinds": []string{"core"}}).AssertInvalid("kinds")
	owner.PostJSON("/admin/setup/kinds", obj{"kinds": []string{"repairs", "wholesale"}}).AssertRedirect("/admin/setup/store")

	desks, err := module.From(client.Context()).Desks(client.Context())
	must(t, err)
	if !slices.Contains(desks, "repairs") || !slices.Contains(desks, "wholesale") || slices.Contains(desks, "singles") {
		t.Fatalf("got %v", desks)
	}

	signIn(client.NewBrowser(), models.RoleManager).PostJSON("/admin/setup/kinds", obj{"kinds": []string{"repairs"}}).AssertForbidden()
}
