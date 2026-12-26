package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/shopify"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// shelf saves products for rules to find, each with the title as its handle.
func shelf(t testing.TB, client *laraveltest.Client, products ...catalog.Product) map[string]models.Product {
	t.Helper()

	saved := map[string]models.Product{}
	for _, p := range products {
		if p.Status == "" {
			p.Status = models.ProductActive
		}
		if len(p.Variants) == 0 {
			p.Variants = []catalog.Variant{{Price: 1000}}
		}

		product, err := catalog.Save(client.Context(), p)
		must(t, err)
		saved[p.Title] = product
	}

	return saved
}

func rule(field, operator string, values ...string) models.CollectionRule {
	return models.CollectionRule{Field: field, Operator: operator, Values: values}
}

// inCollection lists the titles that shoppers see, in the order that they see them.
func inCollection(client *laraveltest.Client, query string) []string {
	var found struct {
		Data []struct{ Title string }
	}
	res := client.Get("/api/storefront/products?" + query).AssertOK()
	if err := json.Unmarshal([]byte(res.Body), &found); err != nil {
		panic(err)
	}

	titles := []string{}
	for _, p := range found.Data {
		titles = append(titles, p.Title)
	}

	return titles
}

func TestCollectionsFillThemselvesByRules(t *testing.T) {
	client := tests.New(t)

	saved := shelf(t, client,
		catalog.Product{Title: "Chess", Tags: []string{"Board Games"}, Vendor: "Acme", ProductType: "Game"},
		catalog.Product{Title: "Go", Tags: []string{"board-games", "used"}, Vendor: "ACME", ProductType: "Game", Variants: []catalog.Variant{{Price: 2500, WeightGrams: 900}}},
		catalog.Product{Title: "Free flyer", Tags: []string{"BOARD_GAMES!"}, Variants: []catalog.Variant{{Price: 0}}},
		catalog.Product{Title: "Poster", Tags: []string{"posters"}, Variants: []catalog.Variant{{Price: 500, CompareAtPrice: new(int64(900)), TrackInventory: true}}},
		catalog.Product{Title: "Shirt", ProductType: "Clothes", Options: []string{"Size"}, Variants: []catalog.Variant{
			{Price: 3000, OptionValues: []string{"Small"}}, {Price: 1500, OptionValues: []string{"Large"}, TrackInventory: true},
		}},
		catalog.Product{Title: "Hidden", Tags: []string{"board games"}, Status: models.ProductDraft},
	)
	must(t, inventory.Apply(client.Context(), inventory.Movement{
		Kind: models.MovementCounted, VariantID: variantsOf(t, client, saved["Shirt"])[1].ID, LocationID: mainLocation(t, client.Context()), OnHand: 3, Reason: "count", Key: "shirts",
	}))

	for name, test := range map[string]struct {
		any   bool
		rules []models.CollectionRule
		want  []string
	}{
		"a tag, however it's written": {rules: []models.CollectionRule{rule("tag", "is", "board games")}, want: []string{"Chess", "Free flyer", "Go"}},
		"one of several tags":         {rules: []models.CollectionRule{rule("tag", "is", "POSTERS", "used")}, want: []string{"Go", "Poster"}},
		"none of several tags":        {rules: []models.CollectionRule{rule("tag", "is_not", "Posters", "board games")}, want: []string{"Shirt"}},
		"all rules":                   {rules: []models.CollectionRule{rule("tag", "is", "board-games"), rule("price", "more_than", "0")}, want: []string{"Chess", "Go"}},
		"any rule":                    {any: true, rules: []models.CollectionRule{rule("tag", "is", "posters"), rule("price", "less_than", "1")}, want: []string{"Free flyer", "Poster"}},
		"a vendor":                    {rules: []models.CollectionRule{rule("vendor", "is", "acme")}, want: []string{"Chess", "Go"}},
		"words in a title":            {rules: []models.CollectionRule{rule("title", "contains", "hess", "FLY")}, want: []string{"Chess", "Free flyer"}},
		"words not in a title":        {rules: []models.CollectionRule{rule("title", "contains_not", "s", "fly")}, want: []string{"Go"}},
		"the start of a title":        {rules: []models.CollectionRule{rule("title", "starts_with", "s", "g")}, want: []string{"Go", "Shirt"}},
		"the end of a title":          {rules: []models.CollectionRule{rule("title", "ends_with", "er", "O")}, want: []string{"Free flyer", "Go", "Poster"}},
		"a percent sign is a letter":  {rules: []models.CollectionRule{rule("title", "contains", "%")}, want: []string{}},
		"a type":                      {rules: []models.CollectionRule{rule("product_type", "is_not", "game", "")}, want: []string{"Free flyer", "Poster", "Shirt"}},
		"marked down":                 {rules: []models.CollectionRule{rule("compare_at_price", "is_set")}, want: []string{"Poster"}},
		"weight":                      {rules: []models.CollectionRule{rule("weight", "more_than", "500")}, want: []string{"Go"}},
		"sold out":                    {rules: []models.CollectionRule{rule("stock", "less_than", "1")}, want: []string{"Poster"}},
		"a variant that fits all of it": {
			rules: []models.CollectionRule{rule("variant_title", "is", "large"), rule("price", "less_than", "2000"), rule("stock", "more_than", "2")}, want: []string{"Shirt"},
		},
		"no variant that fits all of it": {rules: []models.CollectionRule{rule("variant_title", "is", "small"), rule("price", "less_than", "2000")}, want: []string{}},
	} {
		collection, err := catalog.SaveCollection(client.Context(), models.Collection{Title: name, Rules: db.NewJSON(test.rules), AnyRule: test.any, Sort: models.SortTitle})
		must(t, err)

		if got := inCollection(client, "collection="+url.QueryEscape(collection.Handle)); !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
		client.Get("/api/storefront/collections/"+url.PathEscape(collection.Handle)).AssertJSONPath("products_count", len(test.want))
	}

	// A product joins and leaves as it changes...
	if got := inCollection(client, "collection=a-vendor"); len(got) != 2 {
		t.Fatalf("before: %v", got)
	}
	must(t, model.Update(client.Context(), new(saved["Go"]), db.Values{"vendor": "Other"}))
	if got := inCollection(client, "collection=a-vendor"); !slices.Equal(got, []string{"Chess"}) {
		t.Errorf("after: %v", got)
	}

	if got := inCollection(client, "tag=BOARD+GAMES&sort=title"); !slices.Equal(got, []string{"Chess", "Free flyer", "Go"}) {
		t.Errorf("by tag: %v", got)
	}
	if got := inCollection(client, "collection=nothing-here"); len(got) != 0 {
		t.Errorf("an unknown collection has %v", got)
	}
}

func variantsOf(t testing.TB, client *laraveltest.Client, p models.Product) []models.Variant {
	t.Helper()
	found := []models.Product{p}
	must(t, catalog.Load(client.Context(), found))

	return found[0].Variants
}

func TestCollectionsHaveTheirOwnOrder(t *testing.T) {
	client := tests.New(t)
	shelf(t, client,
		catalog.Product{Title: "B", Variants: []catalog.Variant{{Price: 300}}},
		catalog.Product{Title: "C", Variants: []catalog.Variant{{Price: 100}}},
		catalog.Product{Title: "A", Variants: []catalog.Variant{{Price: 200}}},
	)

	for sort, want := range map[string]string{"newest": "ACB", "oldest": "BCA", "title": "ABC", "-title": "CBA", "price": "CAB", "-price": "BAC"} {
		collection, err := catalog.SaveCollection(client.Context(), models.Collection{Title: "By " + sort, Handle: "x" + sort, Rules: db.NewJSON([]models.CollectionRule{rule("price", "more_than", "0")}), Sort: sort})
		must(t, err)

		if got := strings.Join(inCollection(client, "collection="+collection.Handle), ""); got != want {
			t.Errorf("%s: %s, want %s", sort, got, want)
		}
		if got := strings.Join(inCollection(client, "collection="+collection.Handle+"&sort=title"), ""); got != "ABC" {
			t.Errorf("%s, sorted by title: %s", sort, got)
		}
		must(t, catalog.DeleteCollection(client.Context(), collection))
	}
}

func TestStaffEditCollections(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public"))
	manager := signIn(client, models.RoleManager)
	saved := shelf(t, client, catalog.Product{Title: "Pin", Tags: []string{"pins"}}, catalog.Product{Title: "Mug"})
	must(t, model.Create(client.Context(), &models.WebhookEndpoint{
		URL: "https://site.example.com", Secret: crypt.NewEncrypted("x"), Topics: db.NewJSON([]string{"collection.created", "collection.updated", "collection.deleted"}), Active: true,
	}))

	pins := []obj{{"field": "tag", "operator": "is", "values": []string{" Pins ", "Pins"}}}
	manager.PostJSON("/admin/collections/counts", obj{"rules": pins}).AssertOK().AssertJSONPath("products", 1)
	manager.PostJSON("/admin/collections/counts", obj{"rules": []obj{{"field": "price", "operator": "is", "values": []string{"ten"}}}}).AssertInvalid("rules")

	input := obj{"title": "Pins & more", "rules": pins, "sort": "title", "image_url": "https://cdn.example.com/pins.jpg", "image_alt": "A pin", "seo_title": "Buy pins"}
	manager.WithoutRedirects().PostJSON("/admin/collections", input).AssertFound()
	collection, err := model.Query[models.Collection]().WhereEq("handle", "pins-more").First(client.Context())
	must(t, err)
	if rules := collection.Rules.V; len(rules) != 1 || !slices.Equal(rules[0].Values, []string{"Pins"}) {
		t.Fatalf("rules: %+v", rules)
	}
	path := "/admin/collections/" + text(collection.ID)

	manager.Get(path).AssertOK().AssertProp("products.total", 1).AssertProp("products.data.0.picked", false).AssertProp("tags.0", "pins")
	client.Get("/api/storefront/collections/pins-more").AssertJSONPath("image.url", "https://cdn.example.com/pins.jpg").
		AssertJSONPath("image.alt", "A pin").AssertJSONPath("seo_title", "Buy pins").AssertJSONPath("sort", "title")

	// What staff pick stays next to what the rules find...
	manager.PostJSON(path+"/products", obj{"product_id": saved["Mug"].ID}).AssertOK()
	manager.PostJSON(path+"/products", obj{"product_id": saved["Mug"].ID}).AssertOK()
	manager.PostJSON(path+"/products", obj{"product_id": saved["Pin"].ID}).AssertOK()
	if got := inCollection(client, "collection=pins-more"); !slices.Equal(got, []string{"Mug", "Pin"}) {
		t.Errorf("after picking: %v", got)
	}
	manager.Get("/admin/collections").AssertProp("collections.0.product_count", 2)

	input["rules"] = []obj{}
	manager.PutJSON(path, input).AssertOK()
	if got := inCollection(client, "collection=pins-more"); !slices.Equal(got, []string{"Mug", "Pin"}) {
		t.Errorf("without rules: %v", got)
	}
	manager.DeleteJSON(path+"/products/"+text(saved["Pin"].ID), nil).AssertOK()
	if got := inCollection(client, "collection=pins-more"); !slices.Equal(got, []string{"Mug"}) {
		t.Errorf("after taking one out: %v", got)
	}

	for field, value := range map[string]any{"title": "", "sort": "best", "rules": []obj{{"field": "color", "operator": "is", "values": []string{"red"}}}} {
		wrong := obj{"title": "Wrong", field: value}
		manager.PostJSON("/admin/collections", wrong).AssertInvalid(field)
	}
	manager.PostJSON("/admin/collections", obj{"title": "Other", "handle": "pins-more"}).AssertInvalid("handle")

	manager.WithoutRedirects().DeleteJSON(path, nil).AssertRedirect("/admin/collections")

	events, err := model.Query[models.OutboxEvent]().OrderBy("id").Get(client.Context())
	must(t, err)
	topics := []string{}
	for _, e := range events {
		if strings.HasPrefix(e.Topic, "collection.") {
			topics = append(topics, strings.TrimPrefix(e.Topic, "collection."))
		}
	}
	if want := []string{"created", "updated", "updated", "updated", "updated", "updated", "deleted"}; !slices.Equal(topics, want) {
		t.Errorf("events: %v, want %v", topics, want)
	}
}

// Both files are what Matrixify exports: the sheet it has now, and the ones from before.
const newCollections = `ID,Handle,Command,Title,Body HTML,Sort Order,Image Src,Image Alt Text,Source: ID,Source: Type,Inclusion: Type,Inclusion: Match,Condition: Field,Condition: Relation,Condition: Value,Condition: Match,Metafield: title_tag [string]
1,toys,MERGE,The Hoard,<p>Toys</p>,Created,https://cdn.example.com/toys.jpg,Toys,7,Products,Include,all conditions,Price,Greater than,0.00,,Buy toys
1,toys,MERGE,The Hoard,<p>Toys</p>,Created,https://cdn.example.com/toys.jpg,Toys,7,Products,Include,all conditions,Tag,Equals,"toys,pins,PUZZLES",OR,Buy toys
1,toys,MERGE,The Hoard,<p>Toys</p>,Created,https://cdn.example.com/toys.jpg,Toys,7,Products,Include,,Manual Selection,,"mug,gone",,Buy toys
2,both,MERGE,Both,,Best Selling,,,8,Products,Include,any condition,Tag,Equals,"a,b",AND,
3,part,MERGE,Part,,Manual,,,9,Products,Include,all conditions,Tag,Equals,toys,OR,
3,part,MERGE,Part,,Manual,,,9,Products,Exclude,any condition,Tag,Equals,pins,OR,
`

const oldCollections = `ID,Handle,Title,Body HTML,Sort Order,Must Match,Rule: Product Column,Rule: Relation,Rule: Condition,Product: Handle
1,sale,Sale,,Price Descending,any condition,Variant Compare At Price,Is Not Empty,,
1,sale,Sale,,Price Descending,any condition,Title,Not Contains,mug,
2,picked,Picked,,Alphabet,,,,,mug
`

func TestCollectionsAreImportedFromAFile(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	shelf(t, client, catalog.Product{Title: "Pin", Tags: []string{"pins"}}, catalog.Product{Title: "Mug"}, catalog.Product{Title: "Robot", Tags: []string{"Toys"}})

	result := importCSV(t, ctx, importer.Collections, newCollections)
	if result.Created != 3 || result.Updated != 0 || len(result.Problems.V) != 2 ||
		!strings.Contains(result.Problems.V[0], "1 of the products") || !strings.Contains(result.Problems.V[1], "Part: its rules weren't copied") {
		t.Fatalf("result: %+v", result)
	}
	if got := inCollection(client, "collection=toys"); !slices.Equal(got, []string{"Pin", "Mug", "Robot"}) {
		t.Errorf("toys: %v", got)
	}
	client.AssertDatabaseHas("collections", db.Values{
		"handle": "toys", "title": "The Hoard", "description": "<p>Toys</p>", "sort": "oldest", "image_url": "https://cdn.example.com/toys.jpg", "seo_title": "Buy toys",
	})
	client.AssertDatabaseHas("collections", db.Values{"handle": "both", "sort": "newest", "any_rule": false})

	if result := importCSV(t, ctx, importer.Collections, newCollections); result.Created != 0 || result.Updated != 3 {
		t.Fatalf("again: %+v", result)
	}

	if result := importCSV(t, ctx, importer.Collections, oldCollections); result.Created != 2 || len(result.Problems.V) != 0 {
		t.Fatalf("older: %+v", result)
	}
	if got := inCollection(client, "collection=sale&sort=title"); !slices.Equal(got, []string{"Pin", "Robot"}) {
		t.Errorf("sale: %v", got)
	}
	if got := inCollection(client, "collection=picked"); !slices.Equal(got, []string{"Mug"}) {
		t.Errorf("picked: %v", got)
	}
}

func TestCollectionPicturesAreCopiedFromTheOldWebsite(t *testing.T) {
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(photo(t, 900, 300, 0))
	}))
	defer old.Close()

	client := tests.New(t)
	ctx := client.Context()
	importCSV(t, ctx, importer.Collections, "Handle,Title,Image Src,Image Alt Text\ntoys,Toys,"+old.URL+"/toys.png,A teddy bear\n")

	_, err := catalog.CopyImages(ctx, func(_ int, _ string, failure error) error { return failure })
	must(t, err)
	res := client.Get("/api/storefront/collections/toys").AssertOK().AssertJSONPath("image.alt", "A teddy bear")
	if strings.Contains(res.Body, old.URL) {
		t.Errorf("the picture is still on the old website: %s", res.Body)
	}
}

func TestShopifyRulesBecomeSlateRules(t *testing.T) {
	is := func(all bool, values ...string) shopify.Condition {
		return shopify.Condition{Field: "Tag", Relation: "TAGGED_WITH", Values: values, All: all}
	}
	price := shopify.Condition{Field: "Variant Price", Relation: "Greater Than", Values: []string{"9.5"}}

	for name, test := range map[string]struct {
		groups  []shopify.Group
		want    string
		refused bool
	}{
		"none":                         {nil, "all", false},
		"all tags, one rule each":      {[]shopify.Group{{Conditions: []shopify.Condition{is(true, "a", "b"), price}}}, "all tag:is:a tag:is:b price:more_than:950", false},
		"any of the tags":              {[]shopify.Group{{Conditions: []shopify.Condition{is(false, "a", "b"), price}}}, "all tag:is:a,b price:more_than:950", false},
		"only all tags":                {[]shopify.Group{{Any: true, Conditions: []shopify.Condition{is(true, "a", "b")}}}, "all tag:is:a tag:is:b", false},
		"all tags or a price":          {[]shopify.Group{{Any: true, Conditions: []shopify.Condition{is(true, "a", "b"), price}}}, "", true},
		"two sources":                  {[]shopify.Group{{Conditions: []shopify.Condition{is(true, "a")}}, {Conditions: []shopify.Condition{price}}}, "any tag:is:a price:more_than:950", false},
		"two sources that don't merge": {[]shopify.Group{{Conditions: []shopify.Condition{is(true, "a"), price}}, {Conditions: []shopify.Condition{price}}}, "", true},
		"without words":                {[]shopify.Group{{Conditions: []shopify.Condition{{Field: "title", Relation: "DOES_NOT_CONTAIN", Values: []string{"a", "b"}, All: true}}}}, "all title:contains_not:a,b", false},
		"a weight":                     {[]shopify.Group{{Conditions: []shopify.Condition{{Field: "weight", Relation: "LESS_THAN", Values: []string{"1.5 KILOGRAMS"}}}}}, "all weight:less_than:1500", false},
		"a weight without a unit":      {[]shopify.Group{{Conditions: []shopify.Condition{{Field: "weight", Relation: "LESS_THAN", Values: []string{"1.5"}}}}}, "", true},
		"a metafield":                  {[]shopify.Group{{Conditions: []shopify.Condition{{Field: "Metafield: a.b", Relation: "Equals", Values: []string{"1"}}}}}, "", true},
	} {
		rules, anyRule, refused := shopify.Rules(test.groups, "USD")
		if (refused != "") != test.refused {
			t.Errorf("%s: refused %q", name, refused)
		}
		if test.refused {
			continue
		}

		got := map[bool]string{true: "any", false: "all"}[anyRule]
		for _, r := range rules {
			got += " " + r.Field + ":" + r.Operator + ":" + strings.Join(r.Values, ",")
		}
		if got != test.want {
			t.Errorf("%s: %s, want %s", name, got, test.want)
		}
	}
}

func TestCollectionsAreCopiedFromAConnectedShopify(t *testing.T) {
	s := newSync(t)
	plush := s.shopify.add("Catan plush", "PLUSH", "9.00", 3)
	robot := s.shopify.add("Robot", "ROBOT", "12.00", 3)
	robot.tags = []string{"toys"}
	slate, theirs := s.connect("slate"), s.connect("shopify")
	s.rule(theirs, models.SyncOneWay, append(slices.Clone(connector.ProductFields), connector.VariantFields...)...)
	must(t, syncing.SetAdding(s.ctx, s.reload(slate), syncing.Adding{Mode: syncing.AddsAll}))
	s.start(slate)
	s.run()
	s.run()

	picks := func(more bool, products ...*shopifyProduct) obj {
		nodes := []obj{}
		for _, p := range products {
			nodes = append(nodes, obj{"product": obj{"id": p.id, "handle": "shopifys-own-handle"}})
		}

		return obj{"pageInfo": obj{"hasNextPage": more, "endCursor": "next"}, "nodes": nodes}
	}
	tag := obj{"type": "CollectionSourceInclusionConditionProductTag", "tagRelation": "TAGGED_WITH", "matchType": "ANY", "values": []string{"Toys", "pins"}}
	price := obj{"type": "CollectionSourceInclusionConditionVariantPrice", "priceRelation": "GREATER_THAN", "price": obj{"amount": "0.0"}}
	source := func(id string, chosen obj, conditions ...obj) obj {
		return obj{"id": id, "kind": "CollectionConditionsSource", "inclusion": obj{"matchType": "ALL", "selections": chosen, "conditions": conditions},
			"exclusion": obj{"conditions": []obj{}, "selections": obj{"nodes": []obj{}}}}
	}
	s.shopify.collections = []obj{
		{"id": "c1", "handle": "toys", "title": "The Hoard", "descriptionHtml": "<p>Toys</p>", "sortOrder": "CREATED", "seo": obj{"title": nil, "description": nil},
			"image": obj{"url": "https://cdn.example.com/toys.jpg", "altText": nil}, "sources": []obj{source("s1", picks(true), price, tag)}},
		{"id": "c2", "handle": "app", "title": "From an app", "descriptionHtml": "", "sortOrder": "BEST_SELLING", "seo": obj{"title": "App", "description": nil},
			"image": nil, "sources": []obj{{"id": "s2", "kind": "CollectionSubCollectionsSource"}}},
	}
	s.shopify.moreCollections = obj{"sources": []obj{source("s1", picks(false, plush))}}
	s.shopify.writes = nil

	manager := signIn(s.client, models.RoleManager)
	manager.Get("/admin/import").AssertPropCount("connections", 1)
	manager.PostJSON("/admin/import/collections", obj{"connection_id": theirs.ID}).AssertOK()
	manager.PostJSON("/admin/import/collections", obj{"connection_id": slate.ID}).AssertInvalid("connection_id")

	if got := inCollection(s.client, "collection=toys"); !slices.Equal(got, []string{"Catan plush", "Robot"}) {
		t.Errorf("toys: %v", got)
	}
	s.client.AssertDatabaseHas("collections", db.Values{"handle": "toys", "sort": "oldest", "image_url": "https://cdn.example.com/toys.jpg"})
	s.client.AssertDatabaseHas("collections", db.Values{"handle": "app", "sort": "newest", "seo_title": "App"})

	done, err := model.Query[models.Import]().First(s.ctx)
	must(t, err)
	if done.Created != 2 || len(done.Problems.V) != 1 || !strings.Contains(done.Problems.V[0], "from another collection or an app") {
		t.Errorf("import: %+v", done)
	}
	if len(s.shopify.writes) != 0 {
		t.Errorf("Shopify was changed: %v", s.shopify.writes)
	}
}
