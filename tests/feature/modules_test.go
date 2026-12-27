package feature_test

import (
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/database/migrations"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func TestModulesAreSortedByIndustry(t *testing.T) {
	client := tests.New(t)
	owner := signIn(client, models.RoleOwner)

	owner.Get("/admin/modules").AssertProp("industry", "core").AssertPropCount("industries", len(module.Industries))
	owner.Get("/admin/modules?industry=games").AssertProp("industry", "games")
	owner.Get("/admin/modules?industry=bakeries").AssertProp("industry", "core")

	for _, m := range module.From(client.Context()).Modules() {
		for _, industry := range m.Info().Industries {
			if _, known := module.FindIndustry(industry); !known {
				t.Errorf("%s is in %q, which has no tab", m.Info().Name, industry)
			}
		}
	}
}

func TestAnIndustryIsSwitchedOnAtOnce(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner := signIn(client, models.RoleOwner)

	owner.Get("/admin").AssertProp("desks", []any{})
	owner.PostJSON("/admin/modules/industries/games", nil).AssertOK().
		AssertProp("desks", []any{"events", "singles", "trade_ins", "consignment", "repairs", "tcgplayer"})

	for id, want := range map[string]bool{"scryfall": true, "justtcg": false, "bambuddy": false, "test_payments": false} {
		on, err := module.Enabled(ctx, id)
		must(t, err)
		if on != want {
			t.Errorf("%s is on: %t, want %t", id, on, want)
		}
	}

	owner.PostJSON("/admin/modules/industries/core", nil).AssertNotFound()
	signIn(client, models.RoleManager).PostJSON("/admin/modules/industries/games", nil).AssertForbidden()
}

func TestFeaturesAreHiddenWhileTheirModuleIsOff(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	manager := signIn(client, models.RoleManager)
	pages := map[string][]string{
		"singles":   {"/admin/singles", "/admin/singles/lots"},
		"events":    {"/admin/events", "/admin/website?kind=event", "/admin/website/articles/create?kind=event"},
		"wholesale": {"/admin/wholesale", applications, "/admin/wholesale/price-lists"},
	}

	for id, paths := range pages {
		for _, path := range paths {
			manager.Get(path).AssertNotFound()
		}
		enable(t, ctx, id, nil)
		for _, path := range paths {
			manager.Get(path).AssertOK()
		}
	}
}

func TestABusinessPaysTheUsualPricesWhileWholesaleIsOff(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	cola := sell(t, ctx, "Cola", 300, 1000)
	list := priceList(t, ctx, models.PriceList{Name: "Wholesale", PercentOff: 5000})
	company(t, ctx, models.Company{Name: "Corner Shop", PriceListID: &list.ID, TaxExempt: true}, "shop@example.com")
	takeApplications(t, ctx, db.Values{"introduction": "Sell our sodas."})
	shop := customer(t, client, "shop@example.com")
	path := api + "/account/prices?products=" + text(cola.ProductID)

	shop.GetJSON(api+"/account").AssertJSONPath("company.name", "Corner Shop")
	wholesale := shop.GetJSON(path).AssertOK().Body

	must(t, module.From(ctx).Configure(ctx, "wholesale", false, nil))
	shop.GetJSON(api+"/account").AssertJSONPath("company", nil)
	if shop.GetJSON(path).AssertOK().Body == wholesale {
		t.Error("the business still gets its own prices")
	}
	client.GetJSON(api+"/store").AssertJSONPath("wholesale_text", nil)
	client.PostJSON(api+"/wholesale-applications", applicationOf("new@example.com")).AssertNotFound()

	// Nothing was lost...
	enable(t, ctx, "wholesale", nil)
	if shop.GetJSON(path).AssertOK().Body != wholesale {
		t.Error("the business didn't get its prices back")
	}
}

func TestTicketsKeepWorkingWhileEventsAreOff(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	event := addEvent(t, client, "Draft night", obj{"admission": "tickets", "seats": 8})
	book := "/book/" + text(event.Dates[0].ID)
	client.WithoutRedirects().PostJSON(book, obj{"name": "Kit", "email": "kit@example.com", "quantity": 1})
	booked := bookings(t, ctx)
	if len(booked) != 1 {
		t.Fatalf("got %d bookings", len(booked))
	}

	must(t, module.From(ctx).Configure(ctx, "events", false, nil))
	client.Get(book).AssertNotFound()
	client.GetJSON(api+"/events").AssertOK().AssertJSONCount("data", 0)
	client.GetJSON(api + "/events/draft-night").AssertNotFound()
	client.Get("/tickets/" + booked[0].Token).AssertOK()
}

func TestAnUpdateKeepsWhatAStoreUsesSwitchedOn(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	at := slices.IndexFunc(migrations.All, func(m db.Migration) bool { return m.Name == "2026_12_26_000200_switch_on_modules_in_use" })
	must(t, model.Create(ctx, &models.Company{Name: "Corner Shop"}))

	must(t, migrations.All[at].Run(ctx))

	for id, want := range map[string]bool{"wholesale": true, "singles": false, "events": false} {
		on, err := module.Enabled(ctx, id)
		must(t, err)
		if on != want {
			t.Errorf("%s is on: %t, want %t", id, on, want)
		}
	}
	// Staff can still save it...
	must(t, module.From(ctx).Configure(ctx, "wholesale", false, nil))
}
