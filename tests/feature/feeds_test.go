package feature_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/consignment"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/tradeins"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/migrations"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func TestEachPlatformReadsAFeedOfItsOwn(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	_, err := catalog.Save(ctx, catalog.Product{
		Title: "Tee", Status: models.ProductActive, Options: []string{"Color", "Fit"}, ProductType: "Shirts",
		Media: []catalog.Medium{{URL: "/storage/a.jpg"}, {URL: "/storage/b,1.jpg"}, {URL: "/storage/c.jpg"}},
		Variants: []catalog.Variant{
			{Price: 1250, OptionValues: []string{"Red", "Slim"}, Barcode: "012345678905", TrackInventory: true},
			// The last digit is wrong...
			{Price: 1250, OptionValues: []string{"Blue", "Slim"}, Barcode: "012345678904"},
		},
	})
	must(t, err)
	enable(t, ctx, "google_feed", module.Settings{"brand": "Corner Shop", "countries": "us, CA"})

	client.Get("/feeds/google.xml").AssertOK().AssertSee("<g:availability>out_of_stock</g:availability>").
		AssertSee("<g:additional_image_link>http://localhost:8000/storage/c.jpg</g:additional_image_link>").
		AssertSee("<g:brand>Corner Shop</g:brand>").AssertSee("<g:color>Red</g:color>").
		AssertSee("<g:gtin>012345678905</g:gtin>").AssertDontSee("012345678904")
	client.Get("/feeds/meta.xml").AssertOK().AssertSee("<g:availability>out of stock</g:availability>").
		AssertSee("<additional_image_link>http://localhost:8000/storage/b%2C1.jpg,http://localhost:8000/storage/c.jpg</additional_image_link>").
		AssertDontSee("identifier_exists")
	client.Get("/feeds/pinterest.xml").AssertOK().AssertSee("<g:availability>in stock</g:availability>").
		AssertSee("<g:additional_image_link>http://localhost:8000/storage/b%2C1.jpg,http://localhost:8000/storage/c.jpg</g:additional_image_link>")

	res := client.Get("/feeds/chatgpt.jsonl.gz").AssertOK().AssertHeaderContains("Content-Type", "application/gzip")
	unpacked, err := gzip.NewReader(bytes.NewReader([]byte(res.Body)))
	must(t, err)
	text, err := io.ReadAll(unpacked)
	must(t, err)

	lines := strings.Split(strings.TrimSpace(string(text)), "\n")
	if len(lines) != 2 {
		t.Fatalf("the feed has %d lines:\n%s", len(lines), text)
	}

	var red struct {
		Group        string            `json:"group_id"`
		ID           string            `json:"item_id"`
		Varies       bool              `json:"listing_has_variations"`
		Options      map[string]string `json:"variant_dict"`
		Price        string            `json:"price"`
		Availability string            `json:"availability"`
		Condition    string            `json:"condition"`
		Seller       string            `json:"seller_name"`
		Countries    []string          `json:"target_countries"`
	}
	must(t, json.Unmarshal([]byte(lines[0]), &red))

	if !red.Varies || red.Group == "" || red.Group == red.ID || red.Options["Fit"] != "Slim" || red.Price != "12.50 USD" ||
		red.Availability != "out_of_stock" || red.Condition != "new" || red.Seller != "Corner Shop" || strings.Join(red.Countries, " ") != "US CA" {
		t.Errorf("ChatGPT reads %s", lines[0])
	}
}

func TestTheFeedsSayWhatIsUsed(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "google_feed", nil)

	conditionOf := func(p catalog.Product) string {
		t.Helper()
		p.Title, p.Status, p.Media = "Console", models.ProductActive, []catalog.Medium{{URL: "/storage/console.jpg"}}
		saved, err := catalog.Save(ctx, p)
		must(t, err)
		_, after, _ := strings.Cut(client.Get("/feeds/google.xml").AssertOK().Body, "<g:condition>")
		condition, _, _ := strings.Cut(after, "<")
		must(t, catalog.Delete(ctx, saved))

		return condition
	}
	one := []catalog.Variant{{Price: 9900}}

	for want, p := range map[string]catalog.Product{
		"new":         {Variants: one},
		"refurbished": {Variants: one, Condition: new(models.ConditionRefurbished)},
		"used":        {Options: []string{"Condition"}, Variants: []catalog.Variant{{Price: 9900, OptionValues: []string{"Very Good"}}}},
	} {
		if got := conditionOf(p); got != want {
			t.Errorf("the feed says %q instead of %q", got, want)
		}
	}

	id, err := catalog.AddUsed(ctx, catalog.Used{Title: "Lamp", Price: 500, Ref: "C1-1"})
	must(t, err)
	client.AssertDatabaseHas("products", obj{"title": "Lamp", "condition": "used"})
	if id == 0 {
		t.Error("the lamp has no variant")
	}

	_, err = catalog.Save(ctx, catalog.Product{Title: "Cup", Variants: one, Condition: new("shiny")})
	if problem, ok := err.(*catalog.Problem); !ok || problem.Field != "condition" {
		t.Errorf("a shiny cup gives %v", err)
	}
}

func TestAnUpdateMarksWhatCameInWithoutACondition(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner := person(t, ctx, "sam@example.com")
	staff := signIn(client, models.RoleOwner)
	mug := sell(t, ctx, "Mug", 1800, 4)
	enable(t, ctx, "trade_ins", nil)

	_, err := consignment.Create(ctx, consignment.Agreement{
		CustomerID: owner.ID, LocationID: mainLocation(t, ctx), EndsAt: date.Now(ctx).AddDate(0, 0, 90),
		Items: []consignment.Item{{Title: "Lamp", Quantity: 1, Price: 1000, SharePPM: 600_000}, {Title: "Sealed game", Condition: "New", Quantity: 1, Price: 1000, SharePPM: 600_000}},
	})
	must(t, err)
	staff.WithoutRedirects().PostJSON(tradeInPath, obj{"key": "a", "customer_id": owner.ID, "location_id": mainLocation(t, ctx), "items": []obj{
		{"variant_id": mug.ID, "title": "Mug", "quantity": 1, "price": 1800, "cash": 100, "credit": 200},
		{"title": "Console", "quantity": 1, "price": 9000, "cash": 3600, "credit": 4500},
	}}).AssertFound()
	tradeIn, err := model.Query[models.TradeIn]().First(ctx)
	must(t, err)
	_, err = tradeins.Accept(ctx, tradeIn.ID, models.PayoutCash, nil)
	must(t, err)

	_, err = db.Exec(ctx, "alter table products drop column condition")
	must(t, err)
	at := slices.IndexFunc(migrations.All, func(m db.Migration) bool { return m.Name == "2027_01_01_000000_add_condition_to_products" })
	must(t, migrations.All[at].Run(ctx))

	for title, want := range map[string]string{"Lamp": "used", "Console": "used", "Sealed game": "", "Mug": ""} {
		client.AssertDatabaseHas("products", db.Values{"title": title, "condition": want})
	}
}
