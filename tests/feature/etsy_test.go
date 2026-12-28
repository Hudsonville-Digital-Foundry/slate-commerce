package feature_test

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

func mugDetails(title string) connector.ListingDetails {
	return connector.ListingDetails{
		Title: title, CategoryID: "3", CategoryName: "Home & Living > Kitchen & Dining > Mugs",
		Specifics: map[string]string{"who_made": "i_did", "when_made": "2020", "is_supply": "no", "tags": "coffee; blue mug", "200": "2"},
		Terms:     map[string]string{"shipping": "31", "returns": "41", "processing": "51", "renew": "yes"},
	}
}

func (s *syncTest) connectEtsy() models.SyncConnection {
	s.t.Helper()

	s.Respond("cdn.example.com/*", httpclienttest.Text(string(photo(s.t, 40, 30, 0))).WithHeader("Content-Type", "image/jpeg"))

	slate := s.connect("slate")
	s.run()

	etsy := s.connect("etsy")
	s.run()

	s.rule(slate, models.SyncTwoWays, connector.Stock)
	s.rule(slate, models.SyncOneWay, connector.Description, connector.Images, connector.Price)
	s.start(slate, etsy)
	s.run()
	s.healthy()

	return s.reload(etsy)
}

func (s *syncTest) listOnEtsy(c models.SyncConnection, productID int64, details connector.ListingDetails) models.SyncListing {
	s.t.Helper()

	listing, err := syncing.SaveListing(s.ctx, c, productID, nil, details)
	must(s.t, err)
	s.run()

	return s.listing(listing)
}

func (s *syncTest) restock(v models.Variant, units int64, key string) {
	s.t.Helper()

	must(s.t, inventory.SetOnHand(s.ctx, units, inventory.Movement{VariantID: v.ID, LocationID: mainLocation(s.t, s.ctx), Key: key + v.SKU}))
	s.run()
	s.run()
}

func TestEtsyOnlySellsWhatStaffList(t *testing.T) {
	s := newSync(t)
	mug := s.sellPictured("Mug", 2000, 3)
	s.sellPictured("Bowl", 500, 3)
	etsy := s.connectEtsy()

	s.want("listings before anything is listed", len(s.etsy.listings), 0)
	s.want("the account", etsy.Account, "77")
	s.want("the verifier is gone", s.reload(etsy).Secrets.Value[connector.SignInVerifier], "")

	listing := s.listOnEtsy(etsy, mug.ProductID, mugDetails("Blue mug"))
	s.healthy()
	s.want("status", listing.Status+listing.Error, models.ListingLive)
	s.want("address", listing.URL, "https://www.etsy.com/listing/"+listing.ExternalID)
	s.want("listings", len(s.etsy.listings), 1)

	l := s.etsy.having(mug.SKU)
	s.want("for sale", s.etsy.left(mug.SKU), int64(3))
	s.want("price with 10% on top", offeringOf(l.product(mug.SKU))["price"], 22.0)
	s.want("fields", fmt.Sprint(l.fields.Get("who_made"), l.fields.Get("when_made"), l.fields.Get("is_supply"), l.fields.Get("tags")), "i_did2020_2026falsecoffee,blue mug")
	s.want("color", l.attributes["200"].Get("values"), "Blue")
	s.want("pictures", len(l.images), 1)

	// Nothing is written without a reason...
	s.etsy.writes = nil
	s.run()
	must(t, syncing.CheckNow(s.ctx, s.reload(etsy), true))
	s.run()
	s.want("writes", len(s.etsy.writes), 0)

	_, err := model.Query[models.Variant]().WhereEq("id", mug.ID).Update(s.ctx, db.Values{"price": 3000})
	must(t, err)
	_, err = model.Query[models.Product]().WhereEq("id", mug.ProductID).Update(s.ctx, db.Values{"description": "<p>Big &amp; blue</p><ul><li>Clay</li><li>Glaze</li></ul>"})
	must(t, err)
	must(t, model.Create(s.ctx, &models.ProductMedium{ProductID: mug.ProductID, URL: "https://cdn.example.com/back.jpg", Position: 1}))
	must(t, syncing.CheckNow(s.ctx, s.slateConnection(), true))
	s.run()
	s.healthy()

	s.want("new price", offeringOf(l.product(mug.SKU))["price"], 33.0)
	s.want("new description", l.fields.Get("description"), "Big & blue\n\n- Clay\n- Glaze")
	s.want("the title that was made for Etsy", l.fields.Get("title"), "Blue mug")
	s.want("pictures", len(l.images), 2)
	s.want("uploads", s.etsy.uploads, 2)
	s.want("still for sale", s.etsy.left(mug.SKU), int64(3))
}

func TestMarketplacePricesCanEndIn99(t *testing.T) {
	s := newSync(t)
	mug := s.sellPictured("Mug", 2000, 3)
	bowl := s.sellPictured("Bowl", 1999, 3)
	etsy := s.connectEtsy()
	s.listOnEtsy(etsy, mug.ProductID, mugDetails("Blue mug"))
	s.listOnEtsy(etsy, bowl.ProductID, mugDetails("Blue bowl"))

	asked := func(v models.Variant) any { return offeringOf(s.etsy.having(v.SKU).product(v.SKU))["price"] }
	configure := func(values map[string]string) {
		t.Helper()

		_, err := syncing.Configure(s.ctx, s.reload(etsy), "", values)
		must(t, err)
		s.run()
		s.healthy()
	}

	s.want("price before", asked(mug), 22.0)

	configure(map[string]string{"end_in_99": "true"})
	s.want("rounded up", asked(mug), 22.99)
	s.want("ends in .99 already", asked(bowl), 21.99)
	s.want("still for sale", s.etsy.left(mug.SKU), int64(3))

	configure(map[string]string{"markup": "15"})
	s.want("another percentage", fmt.Sprint(asked(mug), asked(bowl)), "23.99 22.99")

	configure(map[string]string{"end_in_99": "false"})
	s.want("switched off", asked(mug), 23.0)
}

func TestAPriceThatIsOnItsWayDoesNotHideNewSettings(t *testing.T) {
	s := newSync(t)
	mug := s.sellPictured("Mug", 2000, 3)
	etsy := s.connectEtsy()

	// Staff change the settings right when Etsy is told a price...
	changeMidway := func(values map[string]string) {
		s.etsy.before = func(method, path string, _ *httpclienttest.Request) httpclienttest.Answer {
			if method == "PUT" && strings.HasSuffix(path, "/inventory") {
				s.etsy.before = nil
				_, err := syncing.Configure(s.ctx, s.reload(etsy), "", values)
				must(t, err)
			}

			return nil
		}
	}
	asked := func() any { return offeringOf(s.etsy.having(mug.SKU).product(mug.SKU))["price"] }

	changeMidway(map[string]string{"end_in_99": "true"})
	s.listOnEtsy(etsy, mug.ProductID, mugDetails("Blue mug"))
	s.run()
	s.healthy()
	s.want("changed while it was listed", asked(), 22.99)

	_, err := model.Query[models.Variant]().WhereEq("id", mug.ID).Update(s.ctx, db.Values{"price": 3000})
	must(t, err)
	changeMidway(map[string]string{"markup": "20"})
	must(t, syncing.CheckNow(s.ctx, s.slateConnection(), true))
	s.run()
	s.run()
	s.healthy()
	s.want("changed while a price was sent", asked(), 36.99)
}

func TestEtsyRenewsItsToken(t *testing.T) {
	s := newSync(t)
	etsy := s.connectEtsy()

	// Someone else's renewal makes the token invalid early...
	s.etsy.grants++
	s.run()
	s.want("state", s.reload(etsy).OrdersError, "The sign-in has expired. Connect the account again.")

	address, err := syncing.StartSignIn(s.ctx, etsy)
	must(t, err)
	parsed, err := url.Parse(address)
	must(t, err)
	s.want("where to sign in", parsed.Host+parsed.Path+" "+parsed.Query().Get("scope"), "www.etsy.com/oauth/connect listings_r listings_w shops_r transactions_r")

	s.etsy.challenge = "of someone else"
	if _, err := syncing.FinishSignIn(s.ctx, url.Values{"code": {"abc"}, "state": {parsed.Query().Get("state")}}); err == nil {
		t.Error("a sign-in works without its verifier")
	}

	s.etsy.challenge = parsed.Query().Get("code_challenge")
	_, err = syncing.FinishSignIn(s.ctx, url.Values{"code": {"abc"}, "state": {parsed.Query().Get("state")}})
	must(t, err)
	s.run()
	s.healthy()
}

func TestEtsyAndTheOthersNeverSellTheSameThing(t *testing.T) {
	s := newSync(t)
	many, single, till := s.sellPictured("Plate", 400, 5), s.sellPictured("Vase", 2000, 1), s.sellPictured("Jug", 1500, 1)
	counter := map[string]*lightspeedItem{}
	for _, v := range []models.Variant{many, single, till} {
		counter[v.SKU] = s.lightspeed.add(v.SKU, v.SKU, "20.00", s.onHand(v))
	}

	slate, lightspeed := s.connect("slate"), s.connect("lightspeed")
	s.run()
	s.rule(lightspeed, models.SyncTwoWays, connector.Stock)
	s.place(slate)
	etsy := s.connect("etsy")
	s.run()
	s.place(etsy)
	s.start(slate, lightspeed, etsy)
	s.Respond("cdn.example.com/*", httpclienttest.Text(string(photo(t, 40, 30, 0))).WithHeader("Content-Type", "image/jpeg"))
	s.run()
	s.healthy()

	listings := map[string]models.SyncListing{}
	for _, v := range []models.Variant{many, single, till} {
		listings[v.SKU] = s.listOnEtsy(s.reload(etsy), v.ProductID, mugDetails(v.SKU))
		s.want("listing of "+v.SKU, listings[v.SKU].Status+listings[v.SKU].Error, models.ListingLive)
	}

	everywhere := func(v models.Variant, want int64) {
		t.Helper()
		s.want(v.SKU+" in Slate", s.onHand(v), want)
		s.want(v.SKU+" at the counter", counter[v.SKU].onHand, want)
		s.want(v.SKU+" on Etsy", s.etsy.left(v.SKU), want)
	}
	everywhere(many, 5)
	everywhere(single, 1)

	// All of these are sold before any system hears of the others...
	s.etsy.buy(many.SKU, 2)
	s.sellInSlate(many, 1, "sale:1")
	counter[many.SKU].onHand--
	s.etsy.buy(single.SKU, 1)
	counter[till.SKU].onHand--
	s.run()
	s.run()
	s.healthy()

	everywhere(many, 1)
	everywhere(single, 0)
	everywhere(till, 0)
	s.want("what sold out on Etsy", s.etsy.having(single.SKU).state, "sold_out")
	s.want("what was sold at the counter", s.etsy.having(till.SKU).state, "inactive")

	// Reading everything again must not count a sale twice...
	must(t, syncing.CheckNow(s.ctx, s.reload(etsy), true))
	s.run()
	s.run()
	s.ordersWork()
	everywhere(many, 1)
	everywhere(single, 0)
	everywhere(till, 0)
	for _, v := range []models.Variant{single, till} {
		s.want("status of "+v.SKU, s.listing(listings[v.SKU]).Status, models.ListingLive)
	}

	// New stock brings both back...
	s.restock(single, 4, "found")
	s.restock(till, 2, "found")
	s.healthy()
	everywhere(single, 4)
	everywhere(till, 2)
	s.want("renewals", s.etsy.renewals, 1)

	s.etsy.buy(single.SKU, 1)
	s.run()
	s.run()
	everywhere(single, 3)
}

func TestEtsyListsVariantsTogether(t *testing.T) {
	s := newSync(t)
	product := shirt(t, s)
	_, err := model.Query[models.Variant]().WhereEq("sku", "M-RED").Update(s.ctx, db.Values{"option_values": db.NewJSON([]string{"M (medium)", "Red"})})
	must(t, err)
	etsy := s.connectEtsy()

	listing := s.listOnEtsy(etsy, product.ID, mugDetails("Shirt"))
	s.healthy()
	s.want("status", listing.Status+listing.Error, models.ListingLive)

	l := s.etsy.having("S-RED")
	s.want("variants", len(l.products), 2)
	size := l.product("M-RED")["property_values"].([]any)[0].(obj)
	s.want("size", fmt.Sprint(size["property_id"], size["property_name"], size["values"]), "513Size[M medium]")
	s.want("prices", fmt.Sprint(offeringOf(l.product("S-RED"))["price"], offeringOf(l.product("M-RED"))["price"]), "11 13.2")

	s.etsy.buy("M-RED", 1)
	s.run()
	s.run()
	s.want("left in Slate", s.onHand(product.Variants[1]), int64(1))
	s.want("the other size", s.onHand(product.Variants[0]), int64(1))

	s.sellInSlate(product.Variants[0], 1, "sale:1")
	s.run()
	s.run()
	s.want("left on Etsy", fmt.Sprint(l.count("S-RED"), l.count("M-RED"), l.state), "0 1active")

	// The last one goes, and then both come back...
	s.sellInSlate(product.Variants[1], 1, "sale:2")
	s.run()
	s.run()
	s.want("state", l.state, "inactive")
	s.restock(product.Variants[0], 3, "found")
	s.want("back on Etsy", fmt.Sprint(l.count("S-RED"), l.count("M-RED"), l.state), "3 0active")
	s.healthy()
}

func TestEtsyCountsASaleThatHappensWhileAListingEnds(t *testing.T) {
	s := newSync(t)
	mug := s.sellPictured("Mug", 2000, 3)
	etsy := s.connectEtsy()
	listing := s.listOnEtsy(etsy, mug.ProductID, mugDetails("Mug"))

	must(t, syncing.EndListing(s.ctx, listing))
	s.etsy.buy(mug.SKU, 1)
	s.run()
	s.run()
	s.healthy()

	s.want("status", s.listing(listing).Status, models.ListingEnded)
	s.want("for sale", s.etsy.left(mug.SKU), int64(0))
	s.want("stock in Slate", s.onHand(mug), int64(2))

	// Listing it again brings the same listing back, with its address...
	s.restock(mug, 7, "found")
	again := s.listOnEtsy(etsy, mug.ProductID, mugDetails("Mug"))
	s.want("status", again.Status+again.Error, models.ListingLive)
	s.want("the same listing", fmt.Sprint(len(s.etsy.listings), again.ExternalID == listing.ExternalID), "1 true")
	s.want("for sale", s.etsy.left(mug.SKU), int64(7))
	s.want("stock in Slate", s.onHand(mug), int64(7))
	s.etsy.buy(mug.SKU, 1)
	s.run()
	s.run()
	s.want("stock in Slate", s.onHand(mug), int64(6))
}

func TestEtsyNoticesWhenASellerEndsAListing(t *testing.T) {
	s := newSync(t)
	mug := s.sellPictured("Mug", 2000, 3)
	bowl := s.sellPictured("Bowl", 2000, 3)
	etsy := s.connectEtsy()
	first, second := s.listOnEtsy(etsy, mug.ProductID, mugDetails("Mug")), s.listOnEtsy(etsy, bowl.ProductID, mugDetails("Bowl"))

	s.etsy.having(mug.SKU).state = "inactive"
	s.etsy.listings = s.etsy.listings[:1]
	must(t, syncing.CheckNow(s.ctx, s.reload(etsy), true))
	s.run()
	s.run()
	s.healthy()

	s.want("taken off sale", s.listing(first).Status, models.ListingEnded)
	s.want("deleted", s.listing(second).Status, models.ListingEnded)
	s.want("stock in Slate", fmt.Sprint(s.onHand(mug), s.onHand(bowl)), "3 3")

	again := s.listOnEtsy(etsy, bowl.ProductID, mugDetails("Bowl"))
	s.want("listed anew", fmt.Sprint(again.Status, again.ExternalID != second.ExternalID, s.etsy.left(bowl.SKU)), "livetrue 3")
}

func TestEtsyRefusalsAreShownAndCanBeCorrected(t *testing.T) {
	s := newSync(t)
	mug := s.sellPictured("Mug", 2000, 2)
	etsy := s.connectEtsy()

	refused := func(want string, change func(*connector.ListingDetails)) {
		t.Helper()
		details := mugDetails("Mug")
		change(&details)
		listing := s.listOnEtsy(etsy, mug.ProductID, details)
		s.want("status", listing.Status, models.ListingRefused)
		s.want("reason", listing.Error, want)
	}

	refused("Say who made it.", func(d *connector.ListingDetails) { delete(d.Specifics, "who_made") })
	refused(`Etsy allows "&" only once in a title.`, func(d *connector.ListingDetails) { d.Title = "Mug & cup & bowl" })
	refused(`Etsy doesn't allow "☕" in a title.`, func(d *connector.ListingDetails) { d.Title = "Mug ☕" })
	refused("Etsy says: This item isn't eligible to be sold on Etsy.", func(d *connector.ListingDetails) { d.Specifics["who_made"] = "someone_else" })
	s.want("for sale", s.etsy.left(mug.SKU), int64(0))

	// Stock that changes in between isn't a sale on Etsy...
	s.restock(mug, 5, "found")
	listing := s.listOnEtsy(etsy, mug.ProductID, mugDetails("Mug"))
	s.run()
	s.healthy()
	s.want("status", listing.Status+listing.Error, models.ListingLive)
	s.want("listings", len(s.etsy.listings), 1)
	s.want("stock", fmt.Sprint(s.onHand(mug), s.etsy.left(mug.SKU)), "5 5")
}

func TestEtsyListsNothingTwiceWhenAnAnswerGetsLost(t *testing.T) {
	for _, lose := range []string{"POST images", "PUT inventory", "PATCH active"} {
		t.Run(lose, func(t *testing.T) {
			s := newSync(t)
			mug := s.sellPictured("Mug", 2000, 3)
			etsy := s.connectEtsy()

			lost := false
			s.etsy.before = func(method, path string, req *httpclienttest.Request) httpclienttest.Answer {
				verb, part, _ := strings.Cut(lose, " ")
				if lost || method != verb || !strings.HasSuffix(path, part) && form(req).Get("state") != part {
					return nil
				}

				lost = true
				s.etsy.answer(req)

				return httpclienttest.FailedConnection()
			}

			listing := s.listOnEtsy(etsy, mug.ProductID, mugDetails("Mug"))
			if s.etsy.left(mug.SKU) > 0 {
				s.etsy.buy(mug.SKU, 1)
			} else {
				s.sellInSlate(mug, 1, "sale:1")
			}
			for range 4 {
				s.run()
			}
			s.healthy()

			s.want("lost", lost, true)
			s.want("listings", len(s.etsy.listings), 1)
			s.want("status", s.listing(listing).Status+s.listing(listing).Error, models.ListingLive)
			s.want("stock", fmt.Sprint(s.onHand(mug), s.etsy.left(mug.SKU)), "2 2")
		})
	}
}

func TestEtsyDoesNotMistakeALostPauseForAnEndedListing(t *testing.T) {
	s := newSync(t)
	mug := s.sellPictured("Mug", 2000, 1)
	etsy := s.connectEtsy()
	listing := s.listOnEtsy(etsy, mug.ProductID, mugDetails("Mug"))

	lost := false
	s.etsy.before = func(method, _ string, req *httpclienttest.Request) httpclienttest.Answer {
		if lost || method != "PATCH" {
			return nil
		}
		lost = true

		return httpclienttest.FailedConnection()
	}

	s.sellInSlate(mug, 1, "sale:1")
	for range 4 {
		s.run()
	}
	must(t, syncing.CheckNow(s.ctx, s.reload(etsy), true))
	for range 2 {
		s.run()
	}
	s.healthy()

	s.want("status", s.listing(listing).Status, models.ListingLive)
	s.want("stock", fmt.Sprint(s.onHand(mug), s.etsy.left(mug.SKU), s.etsy.having(mug.SKU).state), "0 0inactive")
}

// oldListing is one that the seller made at Etsy.
func (s *syncTest) oldListing(sku string, units float64) *etsyListing {
	l := &etsyListing{
		id: s.etsy.id(), shop: etsyShop, state: "active", fields: url.Values{"title": {"By hand"}}, images: []int64{1}, attributes: map[string]url.Values{},
		products: []obj{{"sku": sku, "property_values": []any{}, "offerings": []any{obj{"price": 5.0, "quantity": units, "is_enabled": true}}}},
	}
	s.etsy.listings = append(s.etsy.listings, l)

	return l
}

func TestEtsyLeavesOtherListingsAloneUntilStaffHandThemOver(t *testing.T) {
	s := newSync(t)
	mug, bowl := s.sellPictured("Mug", 2000, 3), s.sellPictured("Bowl", 2000, 3)
	old := s.oldListing(mug.SKU, 7)
	etsy := s.connectEtsy()

	s.etsy.buy(mug.SKU, 1)
	s.run()
	s.want("stock in Slate", s.onHand(mug), int64(3))
	s.want("writes", len(s.etsy.writes), 0)

	details := mugDetails("Blue mug")
	details.Specifics["listing"] = fmt.Sprintf("https://www.etsy.com/listing/%d/my-old-mug?ref=shop", old.id)
	listing := s.listOnEtsy(etsy, mug.ProductID, details)
	s.healthy()
	s.want("status", listing.Status+listing.Error, models.ListingLive)
	s.want("listings", len(s.etsy.listings), 1)
	s.want("title", old.fields.Get("title"), "Blue mug")
	s.want("stock", fmt.Sprint(s.onHand(mug), s.etsy.left(mug.SKU)), "3 3")

	s.etsy.buy(mug.SKU, 1)
	s.run()
	s.run()
	s.want("stock in Slate", s.onHand(mug), int64(2))

	taken := s.listOnEtsy(etsy, bowl.ProductID, details)
	s.want("the same for another product", taken.Error, "Slate looks after that Etsy listing for another product already.")

	theirs := s.oldListing("X", 1)
	theirs.shop = 78
	details.Specifics["listing"] = text(theirs.id)
	s.want("another shop's", s.listOnEtsy(etsy, bowl.ProductID, details).Error, "That Etsy listing belongs to another shop.")
}

func TestEtsyHoldsBackWhatDoesNotFit(t *testing.T) {
	s := newSync(t)
	mug := s.sellPictured("Sticker", 200, 1500)
	etsy := s.connectEtsy()
	listing := s.listOnEtsy(etsy, mug.ProductID, mugDetails("Sticker"))
	s.want("status", listing.Status+listing.Error, models.ListingLive)
	s.want("shown", s.etsy.left(mug.SKU), int64(999))

	s.etsy.buy(mug.SKU, 600)
	s.run()
	s.run()
	s.healthy()
	s.want("stock", fmt.Sprint(s.onHand(mug), s.etsy.left(mug.SKU)), "900 900")

	s.restock(mug, 1200, "found")
	s.want("stock", fmt.Sprint(s.onHand(mug), s.etsy.left(mug.SKU)), "1200 999")
	s.etsy.buy(mug.SKU, 999)
	s.run()
	s.run()
	s.healthy()
	s.want("stock", fmt.Sprint(s.onHand(mug), s.etsy.left(mug.SKU)), "201 201")
}

func TestSyncCopiesOrdersFromEtsy(t *testing.T) {
	s := newSync(t)
	mug := s.sellPictured("Mug", 2000, 300)
	etsy := s.connectEtsy()
	s.listOnEtsy(etsy, mug.ProductID, mugDetails("Mug"))

	order := s.etsy.buy(mug.SKU, 1)
	s.run()
	s.ordersWork()

	orders := s.orders()
	s.want("orders", len(orders), 1)
	o := orders[0]
	id := fmt.Sprint(order["receipt_id"])
	s.want("where it came from", o.Origin+" "+o.ExternalNumber, "Etsy "+id)
	s.want("address on Etsy", o.ExternalURL, "https://www.etsy.com/your/orders/sold?order_id="+id)
	s.want("amounts", fmt.Sprint(o.Subtotal, o.DiscountTotal, o.ShippingTotal, o.TaxTotal, o.Total), "2300 200 400 150 2650")
	s.want("statuses", o.PaymentStatus+" "+o.FulfillmentStatus, "paid unfulfilled")
	s.want("buyer", o.ShippingAddress.V.LastName+" "+o.ShippingAddress.V.City+" "+o.Note, "Lovelace Hudsonville Please hurry")
	slices.SortFunc(o.Items, func(a, b models.OrderItem) int { return cmp.Compare(a.ID, b.ID) })
	s.want("items", fmt.Sprint(len(o.Items), o.Items[0].Price, *o.Items[0].VariantID == mug.ID, o.Items[1].Title), "2 2200 trueGift wrapping")
	s.want("stock", s.onHand(mug), int64(299))

	order["updated_timestamp"], order["status"] = order["updated_timestamp"].(int64)+60, "Canceled"
	order["refunds"] = []obj{{"amount": etsyAmount(2650), "status": "Success"}}
	// More orders than fit on a page, all from the same moment...
	for range 120 {
		s.etsy.buy(mug.SKU, 1)
	}
	for range 4 {
		s.run()
	}
	s.ordersWork()

	orders = s.orders()
	s.want("orders", len(orders), 121)
	for _, o := range orders {
		if o.ExternalNumber == id {
			s.want("statuses", o.PaymentStatus+" "+o.Status, "refunded canceled")
		}
	}
	s.want("stock", s.onHand(mug), int64(179))
}

func TestEtsyListingsAreMadeInTheAdmin(t *testing.T) {
	s := newSync(t)
	mug := s.sellPictured("Mug", 2000, 1)
	etsy := s.connectEtsy()
	manager := signIn(s.client, models.RoleManager)
	path := fmt.Sprintf("/admin/products/%d/listings/%d", mug.ProductID, etsy.ID)

	var categories []connector.Category
	must(t, json.Unmarshal([]byte(manager.Get(fmt.Sprintf("/admin/listings/%d/categories?search=blue+mug", etsy.ID)).AssertOK().Body), &categories))
	s.want("category", fmt.Sprint(categories), "[{3 Home & Living > Kitchen & Dining > Mugs}]")

	var needed connector.Requirements
	must(t, json.Unmarshal([]byte(manager.Get(fmt.Sprintf("/admin/listings/%d/requirements?category=3", etsy.ID)).AssertOK().Body), &needed))
	s.want("conditions", len(needed.Conditions), 0)
	s.want("nothing is claimed for staff", needed.Specifics[0].Name+needed.Specifics[0].Default, "Who made it?")
	s.want("color", needed.Specifics[3].Name+" "+needed.Specifics[3].Options[1].Name, "Primary color Blue")
	s.want("terms", needed.Terms[0].Options[0].Name+", "+needed.Terms[1].Options[0].Name+", "+needed.Terms[2].Options[0].Name,
		"Small parcels, Returns and exchanges within 30 days, Ready to ship, 1-2 days")

	manager.PutJSON(path, obj{"details": connector.ListingDetails{Title: "Mug"}}).AssertInvalid("category_id")
	manager.PutJSON(path, obj{"details": mugDetails("Mug")}).AssertRedirect(path)
	s.run()

	listing, err := model.Query[models.SyncListing]().First(s.ctx)
	must(t, err)
	s.want("status", listing.Status+listing.Error, models.ListingLive)
}

func TestEtsyShowsThePictureOfEachColor(t *testing.T) {
	s := newSync(t)
	const pictures = "https://cdn.example.com/"

	product, err := catalog.Save(s.ctx, catalog.Product{
		Title: "Lamp", Status: models.ProductActive, Options: []string{"Color", "Height", "Plug"},
		Media: []catalog.Medium{{URL: pictures + "red.jpg"}, {URL: pictures + "green.jpg"}},
		Variants: []catalog.Variant{
			{SKU: "L-1", Price: 1000, OptionValues: []string{"Red", "Low", "US"}, TrackInventory: true, ImageURL: pictures + "red.jpg"},
			{SKU: "L-2", Price: 1000, OptionValues: []string{"Red", "High", "US"}, TrackInventory: true, ImageURL: pictures + "red.jpg"},
			{SKU: "L-3", Price: 1000, OptionValues: []string{"Green", "Low", "EU"}, TrackInventory: true, ImageURL: pictures + "green.jpg"},
		},
	})
	must(t, err)
	etsy := s.connectEtsy()

	s.want("without stock", s.listOnEtsy(etsy, product.ID, mugDetails("Lamp")).Error, "None are left to sell.")

	s.restock(slateVariant(t, s.ctx, "L-1"), 2, "start")
	listing := s.listOnEtsy(etsy, product.ID, mugDetails("Lamp"))
	s.want("status", listing.Status+listing.Error, models.ListingLive)

	l := s.etsy.having("L-1")
	s.want("options", len(l.product("L-3")["property_values"].([]any)), 3)
	s.want("pictures of colors", len(l.shows), 2)
	for i, color := range []string{"Red", "Green"} {
		show := l.shows[i].(obj)
		s.want("picture of "+color, fmt.Sprint(show["property_id"], show["value_id"], show["image_id"]), fmt.Sprint(513, len(color), l.images[i]))
	}
}
