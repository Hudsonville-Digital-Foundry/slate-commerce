package feature_test

import (
	"testing"

	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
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
