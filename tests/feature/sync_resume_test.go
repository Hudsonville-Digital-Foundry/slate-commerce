package feature_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

// interruptLightspeed connects an account with six items, two to a page, whose
// first read loses the connection after two pages.
func (s *syncTest) interruptLightspeed() models.SyncConnection {
	s.t.Helper()

	s.lightspeed.pageSize = 2
	for i := range 6 {
		s.lightspeed.add("Mug "+strconv.Itoa(i+1), "MUG-"+strconv.Itoa(i+1), "12.00", 5)
	}
	s.lightspeed.changed = map[string]bool{}
	s.lightspeed.before = func(_, path string) httpclienttest.Answer {
		if strings.HasSuffix(path, "/Item.json") && len(s.lightspeed.reads) == 2 {
			return httpclienttest.FailedConnection()
		}

		return nil
	}

	lightspeed := s.connect("lightspeed")
	must(s.t, s.client.Tick("sync-1"))
	s.want("pages before the interruption", strings.Join(s.lightspeed.reads, " "), " 2")

	if c := s.reload(lightspeed); c.FirstReadAt != nil || c.Failures != 1 {
		s.t.Fatalf("the read wasn't interrupted: %+v", c)
	}
	s.lightspeed.before, s.lightspeed.reads = nil, nil

	return lightspeed
}

func (s *syncTest) records(c models.SyncConnection, missing bool) int {
	s.t.Helper()

	count, err := model.Query[models.SyncRecord]().WhereEq("sync_connection_id", c.ID).WhereNull("sync_variant_id").WhereEq("missing", missing).Count(s.ctx)
	must(s.t, err)

	return int(count)
}

func TestSyncGoesOnWhereAReadWasInterrupted(t *testing.T) {
	s := newSync(t)
	lightspeed := s.interruptLightspeed()

	// This one was read already, and sells during the interruption...
	s.lightspeed.items[0].onHand = 3
	s.lightspeed.moved = []string{"1"}
	s.client.Travel(time.Minute)
	must(t, s.client.Tick("sync-1"))
	s.healthy()

	s.want("pages after the interruption", strings.Join(s.lightspeed.reads, " "), "4")
	s.want("products", s.records(lightspeed, false), 6)
	s.want("missing products", s.records(lightspeed, true), 0)
	if s.reload(lightspeed).FirstReadAt == nil {
		t.Error("the first read isn't finished")
	}

	jobs, err := model.Query[models.SyncJob]().WhereEq("sync_connection_id", lightspeed.ID).WhereEq("kind", "full").OrderBy("id").Get(s.ctx)
	must(t, err)
	s.want("jobs", len(jobs), 2)
	s.want("products checked before", jobs[0].Checked, 4)
	s.want("products checked in the end", jobs[1].Checked, 6)

	// ...so the next look for changes has to find that.
	s.run()
	stock, err := model.Query[models.SyncLevel]().WhereEq("quantity", 3).Count(s.ctx)
	must(t, err)
	s.want("counts of 3", stock, 1)

	// The next full read is a new one, and finds what is gone.
	s.lightspeed.reads = nil
	s.lightspeed.items = s.lightspeed.items[1:]
	s.client.Travel(7 * time.Hour)
	s.run()
	s.want("pages of a new read", strings.Join(s.lightspeed.reads[:3], " "), " 3 5")
	s.want("missing products after a new read", s.records(lightspeed, true), 1)
}

func TestSyncStartsOverWhenEverythingHasToBeReadAgain(t *testing.T) {
	s := newSync(t)
	lightspeed := s.interruptLightspeed()

	must(t, syncing.CheckNow(s.ctx, s.reload(lightspeed), true))
	must(t, s.client.Tick("sync-1"))
	s.healthy()

	s.want("pages", strings.Join(s.lightspeed.reads, " "), " 2 4")
	s.want("products", s.records(lightspeed, false), 6)
}

func TestSyncReadsAgainWhatWasAskedForDuringARead(t *testing.T) {
	s := newSync(t)
	s.lightspeed.add("Mug", "MUG", "12.00", 5)
	lightspeed := s.connect("lightspeed")

	s.lightspeed.before = func(_, path string) httpclienttest.Answer {
		if strings.HasSuffix(path, "/Item.json") {
			s.lightspeed.before = nil
			must(t, syncing.CheckNow(s.ctx, s.reload(lightspeed), true))
		}

		return nil
	}
	must(t, s.client.Tick("sync-1"))
	if c := s.reload(lightspeed); c.FullReadAt != nil {
		t.Error("the request to read everything was forgotten")
	}

	must(t, s.client.Tick("sync-1"))
	s.healthy()
	if c := s.reload(lightspeed); c.FullReadAt == nil || c.FirstReadAt == nil {
		t.Error("everything wasn't read again")
	}
}

func TestSyncStartsOverWhenABookmarkIsRefused(t *testing.T) {
	s := newSync(t)
	lightspeed := s.interruptLightspeed()

	s.lightspeed.before = func(_, path string) httpclienttest.Answer {
		if strings.HasSuffix(path, "/Item.json") {
			return httpclienttest.JSON(obj{"message": "Unknown operator."}).WithStatus(400)
		}

		return nil
	}
	s.client.Travel(time.Minute)
	must(t, s.client.Tick("sync-1"))
	s.want("failures", s.reload(lightspeed).Failures, 2)

	s.lightspeed.before = nil
	s.client.Travel(5 * time.Minute)
	must(t, s.client.Tick("sync-1"))
	s.healthy()

	s.want("pages", strings.Join(s.lightspeed.reads, " "), " 2 4")
	s.want("products", s.records(lightspeed, false), 6)
}

func TestSyncGoesOnWithTheCountsFromShopify(t *testing.T) {
	s := newSync(t)
	for i := range 5 {
		s.shopify.add("Mug "+strconv.Itoa(i+1), "MUG-"+strconv.Itoa(i+1), "12.00", int64(i+1))
	}

	products, counts := 0, 0
	s.shopify.before = func(query string) httpclienttest.Answer {
		switch {
		case strings.Contains(query, "products(first"):
			products++
		case strings.Contains(query, "inventoryLevels(first"):
			if counts++; counts == 2 {
				return httpclienttest.FailedConnection()
			}
		}

		return nil
	}

	shopify := s.connect("shopify")
	must(t, s.client.Tick("sync-1"))
	s.want("pages of products", products, 3)
	s.want("failures", s.reload(shopify).Failures, 1)

	s.client.Travel(time.Minute)
	must(t, s.client.Tick("sync-1"))
	s.healthy()

	s.want("pages of products in the end", products, 3)
	s.want("missing products", s.records(shopify, true), 0)

	quantities, err := model.Query[models.SyncLevel]().Where("quantity", ">", 0).Pluck[int64](s.ctx, "quantity")
	must(t, err)
	slices.Sort(quantities)
	s.want("counts", len(slices.Compact(quantities)), 5)
}

func TestSyncSkipsNothingInWooCommerceWhenPagesMove(t *testing.T) {
	s := newSync(t)
	s.woo.pageSize = 2
	for i := range 8 {
		s.woo.add("Mug "+strconv.Itoa(i+1), "MUG-"+strconv.Itoa(i+1), "12.00", 5)
	}
	s.woo.before = func(page string) httpclienttest.Answer {
		if page == "3" {
			return httpclienttest.FailedConnection()
		}

		return nil
	}

	woo := s.connect("woocommerce")
	must(t, s.client.Tick("sync-1"))
	s.want("products before the interruption", s.records(woo, false), 4)

	// Everything after these moves up, by more than a page...
	s.woo.products = s.woo.products[3:]
	s.woo.before, s.woo.reads = nil, nil
	s.client.Travel(time.Minute)
	must(t, s.client.Tick("sync-1"))
	s.healthy()

	s.want("pages after the interruption", strings.Join(s.woo.reads, " "), "2 1 2 3")
	s.want("products", s.records(woo, false), 8)

	s.client.Travel(7 * time.Hour)
	s.run()
	s.want("missing products after a new read", s.records(woo, true), 3)
}

func TestSyncKeepsWhatItAddedDuringAnInterruption(t *testing.T) {
	s := newSync(t)
	for i := range 3 {
		s.shopify.add("Mug "+strconv.Itoa(i+1), "MUG-"+strconv.Itoa(i+1), "12.00", 5)
	}
	shopify, lightspeed := s.connect("shopify"), s.connect("lightspeed")
	s.run()
	s.rule(shopify, models.SyncTwoWays, connector.Title, connector.Price)
	must(t, syncing.SetAdding(s.ctx, s.reload(shopify), syncing.Adding{Mode: syncing.AddsAll}))
	s.start(shopify)
	s.run()
	s.healthy()

	// Slate stops while Shopify's counts are being read...
	s.client.Travel(7 * time.Hour)
	ctx, stop := context.WithCancel(s.ctx)
	pages := 0
	s.shopify.before = func(query string) httpclienttest.Answer {
		if strings.Contains(query, "inventoryLevels(first") {
			if pages++; pages == 2 {
				stop()

				return httpclienttest.FailedConnection()
			}
		}

		return nil
	}
	_ = syncing.Work(ctx)
	s.shopify.before = nil
	if c := s.reload(shopify); c.FullReadBookmark == "" || c.Failures != 0 {
		t.Fatalf("the read wasn't stopped halfway: %+v", c)
	}

	// ...and adds a product there before it goes on reading.
	s.lightspeed.add("Bowl", "BOWL", "9.00", 1)
	must(t, syncing.CheckNow(s.ctx, s.reload(lightspeed), true))
	must(t, s.client.Tick("sync-1"))
	must(t, s.client.Tick("sync-1"))
	s.want("products in Shopify", len(s.shopify.products), 4)
	if s.reload(shopify).FullReadBookmark == "" {
		t.Fatal("the read went on too early for this test")
	}

	s.client.Travel(2 * time.Minute)
	must(t, s.client.Tick("sync-1"))
	s.healthy()

	s.want("bookmark", s.reload(shopify).FullReadBookmark, "")
	s.want("missing products", s.records(shopify, true), 0)
}
