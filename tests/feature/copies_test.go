package feature_test

import (
	"slices"
	"testing"
	"time"

	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func slab(grader, grade, cert string, price int64) singles.Copies {
	return singles.Copies{Grader: grader, Grade: grade, CertNumber: cert, Quantity: 1, Price: &price}
}

const boltPage = "/api/storefront/products/lightning-bolt-magic-2010-146"

type shownCopies struct {
	Options   []models.Option `json:"options"`
	PriceMin  int64           `json:"price_min"`
	Available bool            `json:"available"`
	Variants  []struct {
		ID         int64        `json:"id"`
		OneOfAKind bool         `json:"one_of_a_kind"`
		Available  bool         `json:"available"`
		Photos     []shownImage `json:"photos"`
		Image      *shownImage  `json:"image"`
	} `json:"variants"`
}

func (s shownCopies) ids() (ids []int64) {
	for _, v := range s.Variants {
		ids = append(ids, v.ID)
	}

	return ids
}

func TestAGradedCopyLeavesTheShopWhileItIsSold(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	added := addSingles(t, ctx, "a", bolt(), nearMint(2, 200), slab("PSA", "9", "111", 1000), slab("PSA", "10", "222", 90000))
	loose, nine, ten := added.VariantIDs[0], added.VariantIDs[1], added.VariantIDs[2]
	shown := func() shownCopies { return client.GetJSON(boltPage).AssertOK().JSON[shownCopies]() }

	if s := shown(); !slices.Equal(s.ids(), []int64{loose, nine, ten}) || s.Variants[0].OneOfAKind || !s.Variants[1].OneOfAKind {
		t.Fatalf("before: %+v", s)
	}

	order := buy(t, client, nine, 1)
	s := shown()
	if !slices.Equal(s.ids(), []int64{loose, ten}) || !slices.Equal(s.Options[0].Values, []string{"Near Mint", "PSA 10 (222)"}) {
		t.Fatalf("after it sold: %+v", s)
	}

	// The order still knows what it was, and a refund brings it back...
	if order.Items[0].VariantTitle != "PSA 9 (111) / Normal" {
		t.Errorf("the order has %q", order.Items[0].VariantTitle)
	}
	manager := signIn(client.NewBrowser(), models.RoleManager).WithoutRedirects()
	manager.PostJSON(orderPath(order)+"/refunds", obj{"amount": 1000, "restock": obj{text(order.Items[0].ID): 1}}).AssertFound()
	if s := shown(); !slices.Equal(s.ids(), []int64{loose, nine, ten}) {
		t.Errorf("after the return: %+v", s)
	}
}

func TestThePageStaysWhenEveryCopySold(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	added := addSingles(t, ctx, "a", bolt(), slab("PSA", "9", "111", 1000), slab("PSA", "10", "222", 90000))

	restock(t, client, added.VariantIDs[0], 0, "sold")
	if s := client.GetJSON(boltPage).JSON[shownCopies](); s.PriceMin != 90000 || !s.Available {
		t.Errorf("one left: %+v", s)
	}

	restock(t, client, added.VariantIDs[1], 0, "sold too")
	if s := client.GetJSON(boltPage).AssertOK().JSON[shownCopies](); s.Available || !slices.Equal(s.ids(), added.VariantIDs[1:]) || s.PriceMin != 90000 {
		t.Errorf("none left: %+v", s)
	}

	// Staff only see them when they look for them...
	manager := signIn(client, models.RoleManager)
	manager.Get("/admin/inventory").AssertPropCount("variants.data", 0)
	manager.Get("/admin/inventory?search=bolt").AssertPropCount("variants.data", 2)
	manager.Get("/admin/products/"+text(added.Product.ID)).AssertPropCount("product.variants", 2).AssertPropCount("gone", 2)
}

func TestPriceOrderIgnoresCopiesThatSold(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	added := addSingles(t, ctx, "a", bolt(), slab("PSA", "2", "111", 100), slab("PSA", "10", "222", 90000))
	sell(t, ctx, "Mug", 1800, 3)
	first := func() string {
		return client.GetJSON("/api/storefront/products?sort=price").JSON[obj]()["data"].([]any)[0].(obj)["title"].(string)
	}

	if title := first(); title == "Mug" {
		t.Error("the cheap copy doesn't count")
	}
	restock(t, client, added.VariantIDs[0], 0, "sold")
	if title := first(); title != "Mug" {
		t.Errorf("%s is first", title)
	}
}

func TestACopyHasPhotosOfItsOwn(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	manager := signIn(client, models.RoleManager)
	picture := upload(manager, photo(t, 1200, 900, 0)).AssertCreated().JSON[catalog.Medium]()
	enable(t, ctx, "singles", nil)

	form := obj{"card": obj{"game": "Magic: The Gathering", "name": "Lightning Bolt"}, "language": "en", "key": "a", "location_id": mainLocation(t, ctx)}
	form["copies"] = []obj{{"condition": "nm", "quantity": 1, "price": 200, "photos": []obj{{"url": picture.URL}}}}
	manager.PostJSON("/admin/singles", form).AssertInvalid("copies.0.photos")
	form["copies"] = []obj{{"grader": "PSA", "grade": "9", "cert_number": "111", "quantity": 1, "price": 9900, "photos": []obj{{"url": picture.URL, "alt": "The front"}}}}
	manager.WithoutRedirects().PostJSON("/admin/singles", form).AssertFound()

	product, err := model.Query[models.Product]().First(ctx)
	must(t, err)
	page := "/api/storefront/products/" + product.Handle
	answer := client.GetJSON(page)
	readSpec(t, "storefront").check(t, "Variant", answer.JSON[obj]()["variants"].([]any)[0])
	if v := answer.JSON[shownCopies]().Variants[0]; len(v.Photos) != 1 || v.Image == nil || v.Image.URL != v.Photos[0].URL {
		t.Fatalf("shown: %+v", v)
	}

	// Another change to the product leaves the photos alone...
	addSingles(t, ctx, "b", bolt(), nearMint(1, 200))
	found := []models.Product{product}
	must(t, catalog.Load(ctx, found))
	described := catalog.Describe(found[0])
	_, err = catalog.Save(ctx, described)
	must(t, err)
	client.AssertDatabaseCount("variant_photos", 1)

	described.Variants[0].Photos = []catalog.Photo{{URL: "https://example.com/slab.jpg"}}
	if _, err = catalog.Save(ctx, described); err == nil {
		t.Error("a photo that Slate doesn't have was saved")
	}
	described.Variants[0].Photos = []catalog.Photo{}
	_, err = catalog.Save(ctx, described)
	must(t, err)
	client.AssertDatabaseEmpty("variant_photos")
}

func TestShoppersHearAboutACopyThatIsGoodEnough(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	added := addSingles(t, ctx, "a", bolt(), singles.Copies{Condition: "hp", Quantity: 1, Price: new(int64(50))}, slab("PSA", "8", "1", 5000))
	path, id := api+"/copy-alerts", added.Product.ID
	ask := func(email string, wish obj) obj {
		wish["email"], wish["product_id"] = email, id

		return wish
	}

	client.GetJSON(api+"/store").AssertJSONPath("copy_alerts", false)
	client.PostJSON(path, ask("a@example.com", obj{"condition": "graded", "minimum_grade": 9})).AssertInvalid("email")
	flow := switchOn(t, ctx, models.FlowNewCopy, models.AudienceSubscribers)
	client.GetJSON(api+"/store").AssertJSONPath("copy_alerts", true)

	client.PostJSON(path, ask("a@example.com", obj{"condition": "great"})).AssertInvalid("condition")
	client.PostJSON(path, ask("a@example.com", obj{"condition": "graded", "minimum_grade": 11})).AssertInvalid("minimum_grade")
	client.PostJSON(path, obj{"email": "a@example.com", "product_id": 999999}).AssertInvalid("product_id")
	// There is one already...
	for _, wish := range []obj{{}, {"condition": "hp"}, {"condition": "dmg"}, {"condition": "graded"}, {"condition": "graded", "grader": "psa", "minimum_grade": 8}} {
		client.PostJSON(path, ask("a@example.com", wish)).AssertInvalid("condition")
	}

	for range 2 {
		client.PostJSON(path, ask("Nine@example.com", obj{"condition": "graded", "grader": "PSA", "minimum_grade": 9})).AssertNoContent()
	}
	client.PostJSON(path, ask("ten@example.com", obj{"condition": "graded", "minimum_grade": 9.5})).AssertNoContent()
	client.PostJSON(path, ask("cgc@example.com", obj{"condition": "graded", "grader": "CGC"})).AssertNoContent()
	client.PostJSON(path, ask("loose@example.com", obj{"condition": "lp"})).AssertNoContent()
	client.AssertDatabaseCount("copy_alerts", 4)
	signIn(client.NewBrowser(), models.RoleManager).Get("/admin/marketing/flows/"+text(flow.ID)).AssertPropCount("wanted", 4).
		AssertProp("wanted.0.variant_title", "graded 9.5 or better").AssertProp("wanted.1.variant_title", "any grade from CGC")

	work(t, client, time.Minute)
	sent.AssertSentTimes[marketing.Email](0)

	added = addSingles(t, ctx, "b", bolt(), slab("PSA", "9", "2", 9900))
	work(t, client, time.Minute)
	sent.AssertSentTimes[marketing.Email](1)
	sent.AssertSent(func(m marketing.Email, email *mail.Email) bool {
		return email.HasTo("nine@example.com") && m.Subject == "Lightning Bolt (Magic 2010 #146), PSA 9 just came in"
	})
	message, err := model.Query[models.MarketingMessage]().WhereEq("email", "nine@example.com").First(client.Context())
	must(t, err)
	client.WithoutRedirects().Get("/email/" + message.Token + "/go").
		AssertRedirectContains("/products/lightning-bolt-magic-2010-146?variant=" + text(added.VariantIDs[0]))

	addSingles(t, ctx, "c", bolt(), slab("BGS", "Pristine 10", "3", 99000), nearMint(1, 200))
	work(t, client, time.Minute)
	sent.AssertSentTimes[marketing.Email](3)

	client.Travel(400 * day)
	must(t, client.Tick("prune"))
	client.AssertDatabaseEmpty("copy_alerts")
}
