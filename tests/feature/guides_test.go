package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func TestStaffWriteGuidesAndFindThemForARepair(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	drive := sell(t, ctx, "Disc drive", 1500, 5)
	staff := signIn(client, models.RoleFulfillment)
	form := obj{
		"title": "Replace the disc drive", "body": `<h2>Open it</h2><p onclick="x()">Four screws.</p><script>x()</script>`, "device": "Game console",
		"fault": "disc stuck", "labor_title": "Swap the drive", "labor_price": 4000, "labor_minutes": 45, "note": "The drive costs us 7 dollars",
		"parts": []obj{{"variant_id": drive.ID, "quantity": 1}},
	}

	staff.PostJSON("/admin/guides", form).AssertNotFound()
	enable(t, ctx, "repairs", nil)
	staff.PostJSON("/admin/guides", obj{"device": "Game console"}).AssertInvalid("title")
	staff.PostJSON("/admin/guides", obj{"title": "X", "parts": []obj{{"variant_id": 999, "quantity": 1}}}).AssertInvalid("parts.0.quantity")
	client.AssertDatabaseCount("articles", 0)
	staff.WithoutRedirects().PostJSON("/admin/guides", form).AssertFound()

	guide, err := model.Query[models.RepairGuide]().First(ctx)
	must(t, err)
	path := "/admin/guides/" + text(guide.ID)
	staff.Get(path).AssertOK().AssertInertia("Admin/Guides/Show").
		AssertProp("guide.article.current_revision.body", "<h2>Open it</h2><p>Four screws.</p>").AssertProp("guide.parts.0.variant_id", drive.ID)
	staff.Get(path + "/edit").AssertOK().AssertInertia("Admin/Guides/Edit")

	// A colleague's version is a new one, and the text before it stays...
	manager := signIn(client, models.RoleManager)
	form["body"], form["parts"] = "<p>Six screws.</p>", []obj{}
	manager.WithoutRedirects().PutJSON(path, form).AssertFound()
	manager.Get(path).AssertProp("history.0.body", "<p>Six screws.</p>").AssertProp("history.1.body", "<h2>Open it</h2><p>Four screws.</p>").
		AssertProp("guide.parts", []any{})

	staff.Get("/admin/guides?search=six+screws").AssertOK().AssertProp("guides.total", 1)
	staff.Get("/admin/guides?search=four+screws").AssertProp("guides.total", 0)

	staff.Get("/admin/guides/matches?device=console&problem=The+disc+is+stuck").AssertOK().AssertJSONPath("guides.0.id", guide.ID)
	staff.Get("/admin/guides/matches?device=Phone&problem=disc").AssertOK().AssertJSONPath("guides", []any{})

	staff.Delete(path).AssertForbidden()
	manager.WithoutRedirects().Delete(path).AssertFound()
	client.AssertDatabaseCount("articles", 0)
	client.AssertDatabaseCount("repair_guides", 0)
}

func TestWhatARepairTaughtShowsUpForTheNextOne(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "repairs", nil)
	staff := signIn(client, models.RoleFulfillment)
	staff.WithoutRedirects().PostJSON("/admin/guides", obj{"title": "Replace the disc drive", "device": "Game console"}).AssertFound()
	guide, err := model.Query[models.RepairGuide]().First(ctx)
	must(t, err)

	form := ticket(t, ctx, person(t, ctx, "sam@example.com").ID)
	form["findings"], form["guides"] = "A coin was in the drive", []int64{guide.ID, 999}
	staff.WithoutRedirects().PostJSON("/admin/repairs", form).AssertFound()
	repair := theRepair(t, ctx)
	path := "/admin/repairs/" + text(repair.ID)

	for range 2 {
		staff.WithoutRedirects().PutJSON(path, form).AssertFound()
	}
	client.AssertDatabaseCount("repair_guide_uses", 1)
	staff.Get(path).AssertProp("guides.0.title", "Replace the disc drive").AssertProp("repair.findings", "A coin was in the drive")
	staff.Get("/admin/guides/"+text(guide.ID)).AssertProp("repairs.0.findings", "A coin was in the drive")

	staff.Get("/admin/guides/matches?device=Game+console").AssertJSONPath("lessons.0.number", repair.Number)
	staff.Get("/admin/guides/matches?device=Game+console&repair="+text(repair.ID)).AssertJSONPath("lessons", []any{})

	client.Get("/repairs/" + repair.Token).AssertOK().AssertDontSee("coin")
}

func TestAGuideOnTheWebsiteKeepsItsPrivateParts(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	events := listen(t, client)
	enable(t, ctx, "repairs", nil)
	drive := sell(t, ctx, "Hush-hush drive", 1500, 5)
	form := obj{
		"title": "Free a stuck disc", "body": "<p>Four screws.</p>", "device": "Hush-hush console", "fault": "hush-hush fault",
		"labor_title": "Hush-hush work", "labor_price": 4321, "labor_minutes": 45, "note": "hush-hush note",
		"parts": []obj{{"variant_id": drive.ID, "quantity": 1}},
	}
	staff := signIn(client, models.RoleFulfillment).WithoutRedirects()
	staff.PostJSON("/admin/guides", form).AssertFound()
	guide, err := model.Query[models.RepairGuide]().First(ctx)
	must(t, err)
	path, website := "/admin/guides/"+text(guide.ID), "/admin/website/articles/"+text(guide.ArticleID)

	// It starts private, and only managers can share it...
	client.Get("/api/storefront/guides").AssertOK().AssertJSONPath("meta.total", 0)
	staff.PutJSON(website, obj{"kind": "guide", "title": "X", "publish": true}).AssertForbidden()
	manager := signIn(client, models.RoleManager).WithoutRedirects()
	manager.Get("/admin/website?kind=guide").AssertPropCount("articles.data", 1).AssertProp("articles.data.0.status", "draft")
	manager.PostJSON("/admin/website/articles", obj{"kind": "guide", "title": "Loose"}).AssertInvalid("kind")
	manager.DeleteJSON(website, nil).AssertInvalid("article")

	manager.PutJSON(website, obj{
		"kind": "guide", "title": "Free a stuck disc", "body": "<p>Four screws.</p>", "summary": "Ten minutes", "publish": true,
	}).AssertFound()
	seen := client.Get("/api/storefront/guides/free-a-stuck-disc").AssertOK().AssertJSONPath("summary", "Ten minutes").Body
	seen += client.Get("/api/storefront/guides").AssertJSONPath("meta.total", 1).Body
	for _, private := range []string{"ush-hush", "4321", "device", "labor", "note", "parts"} {
		if strings.Contains(seen, private) {
			t.Errorf("the public can read %q in %s", private, seen)
		}
	}
	client.Get("/api/storefront/posts/free-a-stuck-disc").AssertNotFound()

	// What staff change later stays with them, and what only the website has isn't lost...
	form["body"] = "<p>Six screws.</p>"
	staff.PutJSON(path, form).AssertFound()
	client.Get("/api/storefront/guides/free-a-stuck-disc").AssertJSONPath("body_html", "<p>Four screws.</p>")
	manager.Get(website).AssertProp("article.changed", true).AssertProp("article.summary", "Ten minutes").AssertProp("article.body", "<p>Six screws.</p>")
	staff.Get(path).AssertProp("website.public", true).AssertProp("website.changed", true)

	// Without the module nobody can manage them, so they aren't public either...
	must(t, module.From(ctx).Configure(ctx, "repairs", false, nil))
	client.Get("/api/storefront/guides").AssertOK().AssertJSONPath("meta.total", 0)
	client.Get("/api/storefront/guides/free-a-stuck-disc").AssertNotFound()
	manager.Get(website).AssertNotFound()
	enable(t, ctx, "repairs", nil)

	manager.Delete(path).AssertFound()
	client.Get("/api/storefront/guides").AssertJSONPath("meta.total", 0)
	client.AssertDatabaseCount("repair_guides", 0)
	if got := events(); got != "published unpublished" {
		t.Errorf("webhooks got %q", got)
	}
}

func TestAGuideGoesToTheStoreThatSharesIt(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "repairs", nil)
	manager := signIn(client, models.RoleManager).WithoutRedirects()
	manager.PostJSON("/admin/guides", obj{"title": "Clean a tap"}).AssertFound()
	website := "/admin/website/articles/" + text(newest(t, client).ID)

	second, _ := secondStore(t, client)
	there := "&store=" + text(second.ID)
	manager.Get("/admin/website?kind=guide"+there).AssertPropCount("articles.data", 1)
	manager.WithHeader("X-Store", text(second.ID)).PutJSON(website, obj{"kind": "guide", "title": "Clean a tap", "publish": true}).AssertFound()

	client.Get("/api/storefront/guides").AssertJSONPath("meta.total", 0)
	client.Get(sodas + "/api/storefront/guides/clean-a-tap").AssertOK()
	manager.Get("/admin/website?kind=guide"+there).AssertProp("articles.data.0.status", "published")
	manager.Get("/admin/website?kind=guide&store=1").AssertPropCount("articles.data", 0)
	manager.Get(website).AssertNotFound()
}
