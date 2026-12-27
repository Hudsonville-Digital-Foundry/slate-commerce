package feature_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

// bothWays puts five mugs in Shopify and Lightspeed, ten of each, and keeps
// their stock the same.
func (s *syncTest) bothWays() (shopify, lightspeed models.SyncConnection) {
	s.t.Helper()

	for i := range 5 {
		name := strconv.Itoa(i + 1)
		s.shopify.add("Mug "+name, "MUG-"+name, "12.00", 10)
		s.lightspeed.add("Mug "+name, "MUG-"+name, "12.00", 10)
	}

	shopify, lightspeed = s.connect("shopify"), s.connect("lightspeed")
	s.run()
	s.rule(lightspeed, models.SyncTwoWays, connector.Stock)
	s.start(shopify, lightspeed)
	s.run()
	s.healthy()
	s.lightspeed.changed = map[string]bool{}

	return shopify, lightspeed
}

func (s *syncTest) stockInShopify(sku string) int64 { return s.shopify.sku(sku).stock["loc-main"] }

func TestSyncSendsCountsWhileItReadsEverything(t *testing.T) {
	s := newSync(t)
	shopify, lightspeed := s.bothWays()

	pages, during := 0, int64(0)
	s.shopify.before = func(query string) httpclienttest.Answer {
		switch {
		case strings.Contains(query, "products(first") && s.reload(shopify).FullReadStartedAt != nil:
			if pages++; pages != 2 {
				return nil
			}

			// Someone buys one at the counter while the catalog is being read...
			s.lightspeed.items[0].onHand = 7
			s.lightspeed.moved = []string{"1"}
			s.client.Travel(20 * time.Second)
			must(t, syncing.CheckNow(s.ctx, s.reload(lightspeed), false))
			must(t, s.client.Tick("sync-2"))
		case strings.Contains(query, "inventoryLevels(first") && during == 0:
			during = s.stockInShopify("MUG-1")

			// ...and this one is new, after all products have been read.
			s.shopify.add("Bowl", "BOWL", "9.00", 1)
			s.client.Travel(2 * time.Minute)
		}

		return nil
	}

	must(t, syncing.CheckNow(s.ctx, s.reload(shopify), true))
	must(t, s.client.Tick("sync-1"))
	s.healthy()
	s.want("stock in Shopify before the read was done", during, int64(7))
	s.want("missing products", s.records(shopify, true), 0)

	s.shopify.before = nil
	s.run()
	s.want("stock in Shopify", s.stockInShopify("MUG-1"), int64(7))
	s.want("stock in Lightspeed", s.lightspeed.items[0].onHand, int64(7))
}

func TestSyncFindsSalesWhileItReadsEverything(t *testing.T) {
	s := newSync(t)
	_, lightspeed := s.bothWays()
	s.lightspeed.pageSize, s.lightspeed.reads = 1, nil

	during := int64(0)
	s.lightspeed.before = func(_, path string) httpclienttest.Answer {
		if !strings.HasSuffix(path, "/Item.json") {
			return nil
		}

		switch len(s.lightspeed.reads) {
		case 2:
			// The first item was read already...
			s.lightspeed.items[0].onHand = 7
			s.lightspeed.moved = []string{"1"}
			s.client.Travel(2 * time.Minute)
		case 4:
			if during == 0 {
				must(t, s.client.Tick("sync-2"))
				during = s.stockInShopify("MUG-1")
			}
		}

		return nil
	}

	must(t, syncing.CheckNow(s.ctx, s.reload(lightspeed), true))
	must(t, s.client.Tick("sync-1"))
	s.healthy()
	s.want("pages, with the item that sold", strings.Join(s.lightspeed.reads, " "), " 1 2 IN,[1] 3 4")
	s.want("stock in Shopify before the read was done", during, int64(7))
	s.want("missing products", s.records(lightspeed, true), 0)
}

func TestSyncGoesOnReadingWhenACountGetsNoAnswer(t *testing.T) {
	for name, arrives := range map[string]bool{"it arrived": true, "it got lost": false} {
		t.Run(name, func(t *testing.T) {
			s := newSync(t)
			shopify, lightspeed := s.bothWays()
			s.lightspeed.pageSize, s.lightspeed.reads = 1, nil

			sold, lost, written := false, false, len(s.lightspeed.writes)
			s.lightspeed.before = func(method, path string) httpclienttest.Answer {
				switch {
				case method == "PUT" && !lost:
					if lost = true; arrives {
						s.lightspeed.items[0].onHand = 6
					}

					return httpclienttest.FailedConnection()
				case strings.HasSuffix(path, "/Item.json") && len(s.lightspeed.reads) == 2 && !sold:
					sold = true
					s.shopify.sku("MUG-1").stock["loc-main"] = 6
					s.client.Travel(20 * time.Second)
					must(t, syncing.CheckNow(s.ctx, s.reload(shopify), false))
					must(t, s.client.Tick("sync-2"))
				}

				return nil
			}

			must(t, syncing.CheckNow(s.ctx, s.reload(lightspeed), true))
			must(t, s.client.Tick("sync-1"))
			s.healthy()
			s.want("the count got no answer", lost, true)
			s.want("pages", strings.Join(s.lightspeed.reads, " "), " 1 2 3 4")
			s.want("counts sent again before anyone looked", len(s.lightspeed.writes)-written, 0)

			s.run()
			s.run()
			s.healthy()
			s.want("stock in Shopify", s.stockInShopify("MUG-1"), int64(6))
			s.want("stock in Lightspeed", s.lightspeed.items[0].onHand, int64(6))
		})
	}
}
