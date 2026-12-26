package feature_test

import (
	"strconv"
	"testing"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

func (s *syncTest) suggestions() []syncing.Suggestion {
	s.t.Helper()

	found, err := syncing.Suggestions(s.ctx, pagination.Page{Number: 1, Size: 50})
	must(s.t, err)

	return found.Items()
}

func pairsOf(suggestions ...syncing.Suggestion) obj {
	pairs := []obj{}
	for _, p := range suggestions {
		pairs = append(pairs, obj{"variant_id": p.One.VariantID, "other_id": p.Other.VariantID})
	}

	return obj{"pairs": pairs}
}

func TestSyncSuggestsProductsWithTheSameTitle(t *testing.T) {
	s := newSync(t)
	s.lightspeed.add("HALO 3 - Xbox 360", "L1", "12.00", 5)
	s.lightspeed.add("Assassins Creed", "L2", "9.00", 1)
	// A used and a new one aren't the same...
	s.lightspeed.add("Portal", "L3", "9.00", 1).upc = "012345678905"
	// Nobody can tell which of these two it is...
	s.lightspeed.add("Mystery Box", "L4", "5.00", 1)
	s.lightspeed.add("Mystery Box", "L5", "9.00", 1)
	halo := s.shopify.add("Halo 3 (Xbox 360)", "", "12.00", 4).variants[0]
	s.shopify.add("Assassin's Creed", "", "10.00", 1)
	s.shopify.add("Portal", "", "9.00", 1).variants[0].barcode = "999999999999"
	s.shopify.add("Mystery Box", "", "5.00", 1)

	lightspeed := s.connect("lightspeed")
	s.run()
	s.rule(lightspeed, models.SyncOneWay, connector.Title, connector.Stock)
	shopify := s.connect("shopify")
	s.run()
	s.healthy()

	manager := signIn(s.client, models.RoleManager)
	manager.Get("/admin/sync/matches").AssertInertia("Admin/Sync/Matches").AssertProp("suggestions.total", 2)

	found := s.suggestions()
	s.want("number of suggestions", len(found), 2)
	s.want("the one with the same price", found[0].One.Title, "HALO 3 - Xbox 360")
	s.want("stock of the other", *found[0].Other.Stock, int64(4))

	read := s.reload(shopify).FullReadAt
	manager.PostJSON("/admin/sync/matches/suggested", pairsOf(found[0])).AssertRedirect("/admin/sync/matches")
	manager.PostJSON("/admin/sync/matches/distinct", pairsOf(found[1])).AssertRedirect("/admin/sync/matches")
	manager.PostJSON("/admin/sync/matches/suggested", pairsOf()).AssertInvalid("pairs")
	s.want("suggestions left", len(s.suggestions()), 0)

	// Matching many products must not read a whole catalog again each time...
	s.want("reads everything again", s.reload(shopify).FullReadAt.Equal(*read), true)

	waiting, err := syncing.WaitingFor(s.ctx, s.reload(shopify))
	must(t, err)
	s.want("counts waiting for Shopify", waiting.Levels, 1)

	s.start(shopify)
	s.run()
	s.healthy()
	s.want("stock in Shopify", halo.stock["loc-main"], int64(5))
	s.want("title in Shopify", s.shopify.products[0].title, "HALO 3 - Xbox 360")

	// What was matched already doesn't fit anymore...
	matched, err := syncing.MatchAll(s.ctx, []syncing.Pair{{VariantID: found[0].One.VariantID, OtherID: found[0].Other.VariantID}})
	must(t, err)
	s.want("matched twice", matched, 0)
}

func TestSyncMatchesBarcodesThatLostTheirZeros(t *testing.T) {
	s := newSync(t)
	s.lightspeed.add("Mug from the till", "L1", "12.00", 5).upc = "012345678905"
	s.lightspeed.add("Sticker from the till", "L2", "1.00", 5).upc = "0012"
	s.shopify.add("Mug", "", "12.00", 5).variants[0].barcode = "12345678905"
	s.shopify.add("Sticker", "", "1.00", 5).variants[0].barcode = "12"
	s.connect("lightspeed")
	s.connect("shopify")
	s.run()
	s.healthy()

	products, err := model.Query[models.SyncProduct]().Count(s.ctx)
	must(t, err)
	s.want("number of products", products, 3)
}

func TestSyncComparesWhatAnotherServiceDoes(t *testing.T) {
	s := newSync(t)
	item := s.lightspeed.add("Mug", "MUG", "12.00", 10)
	v := s.shopify.add("Mug", "MUG", "12.00", 10).variants[0]
	lightspeed, shopify := s.connect("lightspeed"), s.connect("shopify")
	s.run()
	s.rule(lightspeed, models.SyncOneWay, connector.Stock)

	minutesLater := func(minutes int) {
		t.Helper()
		s.client.Travel(time.Duration(minutes) * time.Minute)
		must(t, s.client.Tick("sync-1"))
		must(t, s.client.Tick("sync-comparison"))
	}
	sell := func(units int64) {
		item.onHand -= units
		s.lightspeed.changed, s.lightspeed.moved = map[string]bool{}, []string{item.id}
	}
	total := func() syncing.ComparedHour {
		t.Helper()

		hours, err := syncing.Compared(s.ctx, syncing.ComparisonFilter{Connection: shopify.ID, Field: "stock"})
		must(t, err)

		sum := syncing.ComparedHour{}
		for _, h := range hours {
			sum.Prompt, sum.Late, sum.Open, sum.Lasting = sum.Prompt+h.Prompt, sum.Late+h.Late, sum.Open+h.Open, sum.Lasting+h.Lasting
		}

		return sum
	}

	minutesLater(2)
	s.want("differences at first", total(), syncing.ComparedHour{})

	// The other service copies a sale after a few minutes...
	sell(1)
	minutesLater(2)
	s.want("differences after a sale", total(), syncing.ComparedHour{Open: 1})
	v.stock["loc-main"] = 9
	minutesLater(4)
	s.want("differences once it was copied", total(), syncing.ComparedHour{Prompt: 1})

	// It misses the next two...
	sell(1)
	minutesLater(2)
	sell(1)
	minutesLater(20)
	s.healthy()
	s.want("differences after it missed a sale", total(), syncing.ComparedHour{Prompt: 1, Open: 1, Lasting: 1})

	owner := signIn(s.client, models.RoleOwner)
	owner.Get("/admin/sync/comparison?field=stock&connection="+strconv.FormatInt(shopify.ID, 10)).AssertInertia("Admin/Sync/Comparison").
		AssertProp("differences.total", 1).AssertProp("differences.data.0.wanted", "7").AssertProp("differences.data.0.found", "9")
	owner.Get("/admin/sync/comparison?show=late&field=stock").AssertProp("differences.total", 0)

	v.stock["loc-main"] = 7
	minutesLater(2)
	s.want("differences once it caught up", total(), syncing.ComparedHour{Prompt: 1, Late: 1})
	owner.Get("/admin/sync/comparison?show=late&field=stock").AssertProp("differences.total", 1)
	s.want("writes to Shopify", len(s.shopify.writes), 0)

	// Old ones are forgotten...
	s.client.Travel(31 * 24 * time.Hour)
	must(t, syncing.Prune(s.ctx))
	s.want("differences after a month", total(), syncing.ComparedHour{})
}
