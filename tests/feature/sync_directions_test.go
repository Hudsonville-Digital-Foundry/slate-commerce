package feature_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

// direct sets how a field travels for each connection.
func (s *syncTest) direct(field connector.Field, source models.SyncConnection, directions map[int64]string) {
	s.t.Helper()
	must(s.t, syncing.SetRules(s.ctx, []syncing.Rule{{Field: field, ConnectionID: &source.ID, Directions: directions}}))
	s.run()
}

// usual connects Slate's own catalog, with the rules that a store starts with.
func (s *syncTest) usual() models.SyncConnection {
	s.t.Helper()

	c, err := syncing.Connect(s.ctx, syncing.SlateConnector, "", nil)
	must(s.t, err)

	return c
}

func (s *syncTest) advice(rules ...syncing.Rule) string {
	s.t.Helper()

	advice, err := syncing.Advise(s.ctx, rules)
	must(s.t, err)

	var messages []string
	for _, a := range advice {
		messages = append(messages, string(a.Field)+": "+a.Message)
	}

	return strings.Join(messages, "\n")
}

func TestSyncEachConnectionHasItsOwnDirections(t *testing.T) {
	s := newSync(t)
	p := s.shopify.add("Mug", "MUG", "12.00", 10)
	p.vendor, p.description = "The shop", "<p>From Shopify</p>"
	v := p.variants[0]
	item := s.lightspeed.add("Mug", "MUG", "12.00", 10)
	item.vendor = "Acme"
	slate := s.usual()
	lightspeed, shopify := s.connect("lightspeed"), s.connect("shopify")
	s.run()

	s.direct(connector.Price, lightspeed, map[int64]string{lightspeed.ID: "both", shopify.ID: "in", slate.ID: "both"})
	s.direct(connector.Vendor, lightspeed, map[int64]string{lightspeed.ID: "in", shopify.ID: "out", slate.ID: "out"})
	s.direct(connector.Description, slate, map[int64]string{shopify.ID: "none", slate.ID: "both"})
	s.direct(connector.Stock, lightspeed, map[int64]string{lightspeed.ID: "both", shopify.ID: "out", slate.ID: "both"})

	vendor, err := model.Query[models.SyncRule]().WhereEq("field", "vendor").First(s.ctx)
	must(t, err)
	s.want("the rule for the vendor", vendor.Mode, models.SyncOneWay)

	own, err := model.Query[models.SyncDirection]().WhereEq("field", "vendor").Count(s.ctx)
	must(t, err)
	s.want("directions that aren't in the rule", own, 0)

	s.place(shopify)
	s.start(lightspeed, shopify, slate)
	s.run()
	s.healthy()
	s.want("vendor in Shopify", p.vendor, "Acme")

	mug := slateVariant(t, s.ctx, "MUG")
	must(t, model.Update(s.ctx, mug.Product, map[string]any{"description": "<p>From Slate</p>"}))

	// Shopify's price counts...
	v.price = "11.00"
	s.run()
	s.want("price in Lightspeed", item.price, "11.00")

	// ...but it isn't told what the others change...
	item.price = "9.00"
	s.lightspeed.changed[item.id] = true
	s.run()
	s.healthy()
	s.want("price in Slate", slateVariant(t, s.ctx, "MUG").Price, int64(900))
	s.want("price in Shopify", v.price, "11.00")

	// A sale at the counter goes everywhere. One in Shopify is put back...
	item.onHand -= 2
	s.lightspeed.moved = []string{item.id}
	s.run()
	s.want("stock in Shopify", v.stock["loc-main"], int64(8))
	v.stock["loc-main"] = 5
	s.client.Travel(5 * time.Minute)
	s.run()
	s.run()
	s.healthy()
	s.want("stock in Lightspeed", item.onHand, int64(8))
	s.want("stock that was put back", v.stock["loc-main"], int64(8))

	s.want("description in Shopify", p.description, "<p>From Shopify</p>")
}

func TestSyncKeepsApartWhatAConnectionDoesNotSync(t *testing.T) {
	s := newSync(t)
	p := s.shopify.add("Mug", "MUG", "12.00", 5)
	p.description = "<p>From Shopify</p>"
	slate := s.usual()
	shopify := s.connect("shopify")
	must(t, syncing.SetRules(s.ctx, []syncing.Rule{{
		Field: connector.Description, ConnectionID: &slate.ID, Directions: map[int64]string{shopify.ID: "none", slate.ID: "both"},
	}}))
	s.run()

	// A new product starts with what there is, and goes its own way after that.
	p.description = "<p>Something else</p>"
	s.client.Travel(7 * time.Hour)
	s.run()
	s.run()
	s.healthy()
	s.want("description in Slate", slateVariant(t, s.ctx, "MUG").Product.Description, "<p>From Shopify</p>")
}

func TestSyncWarnsAboutRulesThatWorkAgainstEachOther(t *testing.T) {
	s := newSync(t)
	s.shopify.add("Mug", "MUG", "12.00", 5)
	s.lightspeed.add("Mug", "MUG", "12.00", 5)
	slate := s.usual()
	lightspeed, shopify := s.connect("lightspeed"), s.connect("shopify")
	s.run()

	has := func(advice string, parts ...string) {
		t.Helper()

		for _, part := range parts {
			if !strings.Contains(advice, part) {
				t.Errorf("the advice misses %q:\n%s", part, advice)
			}
		}
	}

	usual := s.advice()
	has(usual, "stock: Does another service keep stock in step between")
	s.want("number of messages at first", strings.Count(usual, "\n"), 0)

	stock := syncing.Rule{Field: connector.Stock, ConnectionID: &lightspeed.ID, Directions: map[int64]string{
		lightspeed.ID: "both", shopify.ID: "in", slate.ID: "both",
	}}
	price := syncing.Rule{Field: connector.Price, ConnectionID: &lightspeed.ID, Directions: map[int64]string{
		lightspeed.ID: "both", shopify.ID: "in", slate.ID: "both",
	}}
	has(s.advice(stock, price), "never hears what sold elsewhere", "It keeps the old one until someone changes it there too.")

	stock.Directions[shopify.ID] = "out"
	has(s.advice(stock), "doesn't come off your stock")
	stock.Directions[shopify.ID] = "none"
	has(s.advice(stock), "keeps its own count")

	price = syncing.Rule{Field: connector.Price, ConnectionID: &shopify.ID, Directions: map[int64]string{shopify.ID: "in"}}
	has(s.advice(price), "Nothing gets the price from")
	has(s.advice(syncing.Rule{Field: connector.Price, Mode: models.SyncTwoWays, ConnectionID: &shopify.ID}), "can show the wrong discount")

	// Looking at a draft changes nothing...
	owner := signIn(s.client, models.RoleOwner)
	draft, err := json.Marshal([]syncing.Rule{stock})
	must(t, err)
	owner.Get("/admin/sync/rules?draft="+url.QueryEscape(string(draft))).AssertInertia("Admin/Sync/Rules").AssertProp("advice.0.warning", true)
	owner.Get("/admin/sync/rules").AssertProp("advice.0.warning", false)
	owner.Get("/admin/sync").AssertProp("warnings", 0)

	// The source has to be taken from...
	stock.Directions[lightspeed.ID] = "out"
	owner.PutJSON("/admin/sync/rules", obj{"rules": []syncing.Rule{stock}}).AssertInvalid("rules.0")
}
