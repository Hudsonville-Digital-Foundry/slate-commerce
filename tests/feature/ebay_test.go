package feature_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

func cardDetails(title string) connector.ListingDetails {
	return connector.ListingDetails{
		Title: title, CategoryID: "183454", CategoryName: "CCG Individual Cards", Condition: "USED_VERY_GOOD",
		Specifics: map[string]string{"Game": "Pokémon TCG", "Features": "1st Edition; Holo"},
		Terms:     map[string]string{"shipping": "fulfillment-1", "payment": "payment-1", "returns": "return-1", "offers": "yes"},
	}
}

// sellPictured adds a product that eBay can show.
func (s *syncTest) sellPictured(title string, price, stock int64) models.Variant {
	s.t.Helper()

	v := sell(s.t, s.ctx, title, price, stock)
	must(s.t, model.Create(s.ctx, &models.ProductMedium{ProductID: v.ProductID, URL: "https://cdn.example.com/" + v.SKU + ".jpg"}))

	return v
}

// connectEbay connects Slate and eBay, with Slate as the source of truth.
func (s *syncTest) connectEbay() models.SyncConnection {
	s.t.Helper()

	slate := s.connect("slate")
	s.run()

	ebay := s.connect("ebay")
	s.run()

	s.rule(slate, models.SyncTwoWays, connector.Stock)
	s.rule(slate, models.SyncOneWay, connector.Description, connector.Images, connector.Price)
	s.start(slate, ebay)
	s.run()
	s.healthy()

	return s.reload(ebay)
}

func (s *syncTest) list(c models.SyncConnection, v models.Variant, title string) models.SyncListing {
	s.t.Helper()

	listing, err := syncing.SaveListing(s.ctx, c, v.ProductID, nil, cardDetails(title))
	must(s.t, err)
	s.run()

	return s.listing(listing)
}

func (s *syncTest) listing(l models.SyncListing) models.SyncListing {
	s.t.Helper()

	found, err := model.Find[models.SyncListing](s.ctx, l.ID)
	must(s.t, err)

	return found
}

func (s *syncTest) onHand(v models.Variant) int64 {
	s.t.Helper()

	onHand, _ := level(s.t, s.ctx, v.ID)

	return onHand
}

func TestEbayOnlySellsWhatStaffList(t *testing.T) {
	s := newSync(t)
	card := s.sellPictured("Charizard", 2000, 3)
	other := s.sellPictured("Pikachu", 500, 3)
	ebay := s.connectEbay()

	s.want("offers before anything is listed", len(s.ebay.offers), 0)
	s.want("the account", ebay.Account, "user-1")

	listing := s.list(ebay, card, "Charizard Base Set Holo 4/102")
	s.healthy()

	s.want("status", listing.Status+listing.Error, models.ListingLive)
	s.want("address", listing.URL, "https://www.ebay.com/itm/"+listing.ExternalID)
	s.want("price with 10% on top", s.ebay.price(card.SKU), "22.00")
	s.want("for sale", s.ebay.left(card.SKU), int64(3))
	s.want("the other one", s.ebay.offer(other.SKU) == nil, true)
	s.want("stock in Slate", s.onHand(card), int64(3))

	product := s.ebay.items[card.SKU]["product"].(obj)
	s.want("title", product["title"], "Charizard Base Set Holo 4/102")
	s.want("features", fmt.Sprint(product["aspects"].(obj)["Features"]), "[1st Edition Holo]")
	s.want("policies", fmt.Sprint(s.ebay.offer(card.SKU).body["listingPolicies"]), "map[bestOfferTerms:map[bestOfferEnabled:true] fulfillmentPolicyId:fulfillment-1 paymentPolicyId:payment-1 returnPolicyId:return-1]")

	// Nothing is written without a reason...
	s.ebay.writes = nil
	s.run()
	s.want("writes", len(s.ebay.writes), 0)

	_, err := model.Query[models.Variant]().WhereEq("id", card.ID).Update(s.ctx, db.Values{"price": 3000})
	must(t, err)
	_, err = model.Query[models.Product]().WhereEq("id", card.ProductID).Update(s.ctx, db.Values{"title": "Zard", "description": `<p>Mint &amp; shiny</p><img src="/storage/products/back.jpg" alt="Back">`})
	must(t, err)
	must(t, syncing.CheckNow(s.ctx, s.slateConnection(), true))
	s.run()
	s.healthy()

	product = s.ebay.items[card.SKU]["product"].(obj)
	s.want("new price", s.ebay.price(card.SKU), "33.00")
	s.want("new description", fmt.Sprint(product["description"], s.ebay.offer(card.SKU).body["listingDescription"]), `Mint & shiny<p>Mint &amp; shiny</p><img src="http://localhost:8000/storage/products/back.jpg" alt="Back">`)
	s.want("the title that was made for eBay", product["title"], "Charizard Base Set Holo 4/102")
	s.want("still for sale", s.ebay.left(card.SKU), int64(3))

	_, err = syncing.Configure(s.ctx, s.reload(ebay), "", map[string]string{"end_in_99": "true"})
	must(t, err)
	s.run()
	s.healthy()
	s.want("price that ends in .99", s.ebay.price(card.SKU), "33.99")

	s.ebay.writes = nil
	_, err = syncing.Configure(s.ctx, s.reload(ebay), "", map[string]string{"postal_code": "49424"})
	must(t, err)
	s.run()
	s.want("writes for a setting that doesn't change prices", len(s.ebay.writes), 0)
}

func (s *syncTest) slateConnection() models.SyncConnection {
	s.t.Helper()

	c, err := model.Query[models.SyncConnection]().WhereEq("connector", "slate").First(s.ctx)
	must(s.t, err)

	return c
}

// An item can be sold at the counter, in the store or on eBay. Whether eBay
// takes a sale off an item's count isn't documented, so both have to work.
func TestEbayAndTheOthersNeverSellTheSameThing(t *testing.T) {
	for _, keepsCount := range []bool{false, true} {
		for _, endsAtZero := range []bool{false, true} {
			t.Run(fmt.Sprintf("keeps count %t, ends at zero %t", keepsCount, endsAtZero), func(t *testing.T) {
				s := newSync(t)
				s.ebay.keepsCount, s.ebay.endsAtZero = keepsCount, endsAtZero

				many, single, till := s.sellPictured("Booster", 400, 5), s.sellPictured("Charizard", 2000, 1), s.sellPictured("Blastoise", 1500, 1)
				counter := map[string]*lightspeedItem{}
				for _, v := range []models.Variant{many, single, till} {
					counter[v.SKU] = s.lightspeed.add(v.SKU, v.SKU, "20.00", s.onHand(v))
				}

				slate, lightspeed := s.connect("slate"), s.connect("lightspeed")
				s.run()
				s.rule(lightspeed, models.SyncTwoWays, connector.Stock)
				s.place(slate)
				ebay := s.connect("ebay")
				s.run()
				s.place(ebay)
				s.start(slate, lightspeed, ebay)
				s.run()
				s.healthy()

				listings := map[string]models.SyncListing{}
				for _, v := range []models.Variant{many, single, till} {
					listings[v.SKU] = s.list(s.reload(ebay), v, v.SKU)
					s.want("listing of "+v.SKU, listings[v.SKU].Status+listings[v.SKU].Error, models.ListingLive)
				}

				everywhere := func(v models.Variant, want int64) {
					t.Helper()
					s.want(v.SKU+" in Slate", s.onHand(v), want)
					s.want(v.SKU+" at the counter", counter[v.SKU].onHand, want)
					s.want(v.SKU+" on eBay", s.ebay.left(v.SKU), want)
				}
				everywhere(many, 5)
				everywhere(single, 1)

				// All of these are sold before any system hears of the others...
				s.ebay.buy(many.SKU, 2)
				s.sellInSlate(many, 1, "sale:1")
				counter[many.SKU].onHand--
				s.ebay.buy(single.SKU, 1)
				counter[till.SKU].onHand--
				s.run()
				s.run()
				s.healthy()

				everywhere(many, 1)
				everywhere(single, 0)
				everywhere(till, 0)

				// Reading everything again must not count a sale twice...
				must(t, syncing.CheckNow(s.ctx, s.reload(ebay), true))
				s.run()
				s.ebay.buy(many.SKU, 1)
				s.run()
				s.run()
				s.ordersWork()
				everywhere(many, 0)
				everywhere(single, 0)

				want := models.ListingLive
				if endsAtZero {
					want = models.ListingEnded
				}
				s.want("status of what sold out", s.listing(listings[single.SKU]).Status, want)
				s.want("status of what was sold at the counter", s.listing(listings[till.SKU]).Status, want)

				if endsAtZero {
					// When there is another one, it can be listed again...
					must(t, inventory.SetOnHand(s.ctx, 1, inventory.Movement{VariantID: single.ID, LocationID: mainLocation(t, s.ctx), Key: "found"}))
					s.run()
					s.want("listed again", s.list(s.reload(ebay), single, "Another").Status, models.ListingLive)
					everywhere(single, 1)
					s.ebay.buy(single.SKU, 1)
					s.run()
					s.run()
					everywhere(single, 0)
				}
			})
		}
	}
}

func shirt(t testing.TB, s *syncTest) models.Product {
	t.Helper()

	product, err := catalog.Save(s.ctx, catalog.Product{
		Title: "Shirt", Status: models.ProductActive, Options: []string{"Size", "Color"},
		Media: []catalog.Medium{{URL: "https://cdn.example.com/shirt.jpg"}},
		Variants: []catalog.Variant{
			{SKU: "S-RED", Price: 1000, OptionValues: []string{"S", "Red"}, TrackInventory: true},
			{SKU: "M-RED", Price: 1200, OptionValues: []string{"M", "Red"}, TrackInventory: true},
		},
	})
	must(t, err)

	variants, err := model.Query[models.Variant]().WhereEq("product_id", product.ID).OrderBy("id").Get(s.ctx)
	must(t, err)
	for i, v := range variants {
		must(t, inventory.SetOnHand(s.ctx, int64(i+1), inventory.Movement{VariantID: v.ID, LocationID: mainLocation(t, s.ctx), Key: "start:" + v.SKU}))
	}
	product.Variants = variants

	return product
}

func TestEbayListsVariantsTogether(t *testing.T) {
	s := newSync(t)
	product := shirt(t, s)
	ebay := s.connectEbay()

	listing := s.list(ebay, product.Variants[0], "Shirt")
	s.healthy()
	s.want("status", listing.Status+listing.Error, models.ListingLive)
	s.want("one listing", s.ebay.offer("S-RED").listingID, s.ebay.offer("M-RED").listingID)
	s.want("sizes", fmt.Sprint(s.ebay.groups[listing.Key()]["variesBy"]), "map[specifications:[map[name:Size values:[S M]] map[name:Color values:[Red]]]]")
	s.want("size of one", fmt.Sprint(s.ebay.items["M-RED"]["product"].(obj)["aspects"].(obj)["Size"]), "[M]")

	s.ebay.buy("M-RED", 1)
	s.run()
	s.run()
	s.want("left in Slate", s.onHand(product.Variants[1]), int64(1))
	s.want("the other size", s.onHand(product.Variants[0]), int64(1))

	// A variant can't be in two listings...
	_, err := syncing.SaveListing(s.ctx, ebay, product.ID, &product.Variants[0].ID, cardDetails("Small shirt"))
	if err == nil || !strings.Contains(err.Error(), "whole product is listed") {
		t.Errorf("listing a variant twice gave %v", err)
	}

	must(t, syncing.EndListing(s.ctx, listing))
	s.run()
	s.healthy()
	s.want("status", s.listing(listing).Status, models.ListingEnded)
	s.want("for sale", s.ebay.offer("S-RED").live || s.ebay.offer("M-RED").live, false)

	one, err := syncing.SaveListing(s.ctx, ebay, product.ID, &product.Variants[1].ID, cardDetails("Medium shirt"))
	must(t, err)
	s.run()
	s.healthy()
	s.want("status", s.listing(one).Status+s.listing(one).Error, models.ListingLive)
	s.want("only that one", fmt.Sprint(s.ebay.offer("S-RED").live, s.ebay.offer("M-RED").live), "false true")
	s.want("stock", s.onHand(product.Variants[1]), int64(1))
}

func TestEbayCountsASaleThatHappensWhileAListingEnds(t *testing.T) {
	s := newSync(t)
	card := s.sellPictured("Charizard", 2000, 3)
	ebay := s.connectEbay()
	listing := s.list(ebay, card, "Charizard")

	must(t, syncing.EndListing(s.ctx, listing))
	s.ebay.buy(card.SKU, 1)
	s.run()
	s.run()
	s.healthy()

	s.want("status", s.listing(listing).Status, models.ListingEnded)
	s.want("stock in Slate", s.onHand(card), int64(2))
}

func TestEbayEndsTheListingOfAProductThatIsTakenOffSale(t *testing.T) {
	s := newSync(t)
	card := s.sellPictured("Charizard", 2000, 3)
	ebay := s.connectEbay()
	listing := s.list(ebay, card, "Charizard")

	_, err := model.Query[models.Product]().WhereEq("id", card.ProductID).Update(s.ctx, db.Values{"status": models.ProductArchived})
	must(t, err)
	s.run()
	s.healthy()

	s.want("status", s.listing(listing).Status, models.ListingEnded)
	s.want("for sale", s.ebay.offer(card.SKU).live, false)
	s.want("stock in Slate", s.onHand(card), int64(3))
}

func TestEbayRefusalsAreShownAndCanBeCorrected(t *testing.T) {
	s := newSync(t)
	card := s.sellPictured("Charizard", 2000, 1)
	ebay := s.connectEbay()

	details := cardDetails("Charizard")
	details.Specifics = nil
	listing, err := syncing.SaveListing(s.ctx, ebay, card.ProductID, nil, details)
	must(t, err)
	s.run()
	s.healthy()

	listing = s.listing(listing)
	s.want("status", listing.Status, models.ListingRefused)
	s.want("reason", listing.Error, "eBay says: The item specific Game is missing.")

	details = cardDetails("Charizard")
	details.Condition, details.ConditionDetails = "LIKE_NEW", map[string]string{"27503": "12345678"}
	_, err = syncing.SaveListing(s.ctx, ebay, card.ProductID, nil, details)
	must(t, err)
	s.run()
	s.want("reason", s.listing(listing).Error, "Professional Grader is required for this condition.")

	details.ConditionDetails["27501"] = "275010"
	_, err = syncing.SaveListing(s.ctx, ebay, card.ProductID, nil, details)
	must(t, err)
	s.run()
	s.healthy()

	listing = s.listing(listing)
	s.want("status", listing.Status+listing.Error, models.ListingLive)
	s.want("grade", fmt.Sprint(s.ebay.items[card.SKU]["conditionDescriptors"]), "[map[name:27501 values:[275010]] map[additionalInfo:12345678 name:27503]]")
	s.want("offers", len(s.ebay.offers), 1)
}

func TestEbayListsNothingTwiceWhenAnAnswerGetsLost(t *testing.T) {
	s := newSync(t)
	card := s.sellPictured("Charizard", 2000, 1)
	ebay := s.connectEbay()

	lost := false
	s.ebay.before = func(method, path string) httpclienttest.Answer {
		if strings.HasSuffix(path, "/publish") && !lost {
			lost = true
			s.ebay.publish(s.ebay.offers)

			return httpclienttest.FailedConnection()
		}

		return nil
	}

	listing := s.list(ebay, card, "Charizard")
	s.ebay.buy(card.SKU, 1)
	for range 3 {
		s.run()
	}
	s.healthy()

	s.want("lost", lost, true)
	s.want("offers", len(s.ebay.offers), 1)
	s.want("stock in Slate", s.onHand(card), int64(0))
	s.want("for sale", s.ebay.left(card.SKU), int64(0))
	s.want("status", s.listing(listing).Status, models.ListingLive)
}

func TestEbayLeavesOtherListingsAlone(t *testing.T) {
	s := newSync(t)
	card := s.sellPictured("Charizard", 2000, 1)
	s.ebay.items[card.SKU] = obj{"availability": obj{"shipToLocationAvailability": obj{"quantity": 7.0}}}
	s.ebay.offers = []*ebayOffer{{id: "by-hand", sku: card.SKU, live: true, listingID: "1", body: obj{}}}
	ebay := s.connectEbay()

	s.want("stock in Slate", s.onHand(card), int64(1))
	listing := s.list(ebay, card, "Charizard")
	s.want("status", listing.Status, models.ListingRefused)
	s.want("reason", listing.Error, "eBay has a listing with the SKU charizard already. End that one first.")
	s.want("writes", len(s.ebay.writes), 1)
	s.want("count", s.ebay.count(card.SKU), int64(7))
}

func TestEbayListsOnlyWhenSalesCountEverywhere(t *testing.T) {
	s := newSync(t)
	card := s.sellPictured("Charizard", 2000, 1)
	ebay := s.connectEbay()

	s.rule(s.slateConnection(), models.SyncOneWay, connector.Stock)
	s.start(s.slateConnection(), ebay)

	_, err := syncing.SaveListing(s.ctx, s.reload(ebay), card.ProductID, nil, cardDetails("Charizard"))
	if err == nil || !strings.Contains(err.Error(), "both ways") {
		t.Errorf("listing with one-way stock gave %v", err)
	}
}

func TestSyncCopiesOrdersFromEbay(t *testing.T) {
	s := newSync(t)
	card := s.sellPictured("Charizard", 2000, 3)
	ebay := s.connectEbay()
	s.list(ebay, card, "Charizard")

	order := s.ebay.buy(card.SKU, 1)
	s.run()
	s.ordersWork()

	orders := s.orders()
	s.want("orders", len(orders), 1)
	o := orders[0]
	s.want("where it came from", o.Origin+" "+o.ExternalNumber, "eBay "+order["orderId"].(string))
	s.want("address on eBay", o.ExternalURL, "https://www.ebay.com/mesh/ord/details?orderid="+order["orderId"].(string))
	s.want("amounts", fmt.Sprint(o.Subtotal, o.DiscountTotal, o.ShippingTotal, o.TaxTotal, o.Total), "2200 200 400 0 2400")
	s.want("statuses", o.PaymentStatus+" "+o.FulfillmentStatus, "paid unfulfilled")
	s.want("buyer", o.ExternalBuyer+" "+o.ShippingAddress.V.LastName+" "+o.Email, "Card_Fan Lovelace ada@members.ebay.com")
	s.want("shipping", o.ShippingMethod, "USPS Ground Advantage")
	s.want("item", fmt.Sprint(o.Items[0].Price, o.Items[0].Discount, *o.Items[0].VariantID == card.ID), "2200 200 true")
	s.want("stock", s.onHand(card), int64(2))

	order["lastModifiedDate"], order["orderPaymentStatus"] = "2026-12-22T12:20:00.000Z", "FULLY_REFUNDED"
	order["cancelStatus"] = obj{"cancelState": "CANCELED", "cancelledDate": "2026-12-22T12:20:00.000Z"}
	for range 4 {
		s.run()
	}
	s.ordersWork()

	o = s.orders()[0]
	s.want("statuses", o.PaymentStatus+" "+o.Status, "refunded canceled")
}

func TestEbayForgetsBuyersWhoCloseTheirAccount(t *testing.T) {
	s := newSync(t)
	card := s.sellPictured("Charizard", 2000, 3)
	ebay := s.connectEbay()
	s.list(ebay, card, "Charizard")
	s.ebay.buy(card.SKU, 1)
	s.run()

	const path = "/api/ebay/account-deletions/app-1"

	sum := sha256.Sum256([]byte("challenge" + deletionToken + store.From(s.ctx).URL + path))
	var answer struct{ ChallengeResponse string }
	must(t, json.Unmarshal([]byte(s.client.Get(path+"?challenge_code=challenge").AssertOK().Body), &answer))
	s.want("challenge", answer.ChallengeResponse, hex.EncodeToString(sum[:]))
	s.client.Get("/api/ebay/account-deletions/someone-else?challenge_code=challenge").AssertStatus(404)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(t, err)
	encoded, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	must(t, err)
	s.ebay.publicKey = "-----BEGIN PUBLIC KEY-----" + base64.StdEncoding.EncodeToString(encoded) + "-----END PUBLIC KEY-----"

	body := json.RawMessage(`{"notification":{"data":{"username":"card_fan","userId":"abc"}}}`)
	sign := func(body json.RawMessage) string {
		digest := sha1.Sum(body)
		signature, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
		must(t, err)
		header, err := json.Marshal(obj{"alg": "ecdsa", "kid": "key-1", "digest": "SHA1", "signature": base64.StdEncoding.EncodeToString(signature)})
		must(t, err)

		return base64.StdEncoding.EncodeToString(header)
	}

	s.client.WithHeader("X-EBAY-SIGNATURE", sign(json.RawMessage(`{}`))).PostJSON(path, body).AssertStatus(412)
	s.client.WithHeader("X-EBAY-SIGNATURE", "nonsense").PostJSON(path, body).AssertStatus(412)
	s.want("buyer", s.orders()[0].Email, "ada@members.ebay.com")

	s.client.WithHeader("X-EBAY-SIGNATURE", sign(body)).PostJSON(path, body).AssertNoContent()
	o := s.orders()[0]
	s.want("buyer", o.ExternalBuyer+o.Email+o.ShippingAddress.V.LastName+o.ShippingAddress.V.City, "")
	s.want("customer", o.CustomerID == nil, true)
	s.want("total", o.Total, int64(2400))

	customers, err := model.Query[models.Customer]().Count(s.ctx)
	must(t, err)
	s.want("customers", customers, 0)
}

func TestEbayBuyersOfABusinessAccountStayCustomers(t *testing.T) {
	s := newSync(t)
	card := s.sellPictured("Charizard", 2000, 3)
	s.list(s.connectEbay(), card, "Charizard")
	s.ebay.buy(card.SKU, 1)
	s.run()

	company := models.Company{Name: "Card Shop"}
	must(t, model.Create(s.ctx, &company))
	_, err := model.Query[models.Customer]().Update(s.ctx, db.Values{"company_id": company.ID})
	must(t, err)

	must(t, syncing.ForgetBuyer(s.ctx, "ebay", []string{"card_fan"}))
	s.want("buyer", s.orders()[0].ExternalBuyer+s.orders()[0].Email, "")

	customers, err := model.Query[models.Customer]().WhereEq("company_id", company.ID).Count(s.ctx)
	must(t, err)
	s.want("customers", customers, 1)
}

func TestListingsAreMadeInTheAdmin(t *testing.T) {
	s := newSync(t)
	card := s.sellPictured("Charizard", 2000, 1)
	ebay := s.connectEbay()
	manager := signIn(s.client, models.RoleManager)
	path := fmt.Sprintf("/admin/products/%d/listings/%d", card.ProductID, ebay.ID)

	manager.Get("/admin/products/"+text(card.ProductID)).AssertInertia("Admin/Products/Edit").AssertPropCount("marketplaces", 1)
	manager.Get(path).AssertInertia("Admin/Products/Listing").AssertProp("details.title", "Charizard")

	var categories []connector.Category
	must(t, json.Unmarshal([]byte(manager.Get(fmt.Sprintf("/admin/listings/%d/categories?search=charizard", ebay.ID)).AssertOK().Body), &categories))
	s.want("category", fmt.Sprint(categories), "[{183454 Toys & Hobbies > Collectible Card Games > CCG Individual Cards}]")

	var needed connector.Requirements
	must(t, json.Unmarshal([]byte(manager.Get(fmt.Sprintf("/admin/listings/%d/requirements?category=183454", ebay.ID)).AssertOK().Body), &needed))
	s.want("conditions", needed.Conditions[0].ID+" "+needed.Conditions[1].ID, "LIKE_NEW USED_VERY_GOOD")
	s.want("cert number", needed.Conditions[0].Details[2].Free, true)
	s.want("game", fmt.Sprint(needed.Specifics[0].Required, needed.Specifics[0].Free, needed.Specifics[1].Several), "true false true")
	s.want("shipping", needed.Terms[0].Default, "fulfillment-1")

	manager.PutJSON(path, obj{"details": connector.ListingDetails{Title: "Charizard"}}).AssertInvalid("category_id")
	manager.PutJSON(path, obj{"details": cardDetails("Charizard Holo")}).AssertRedirect(path)
	s.run()

	listing, err := model.Query[models.SyncListing]().First(s.ctx)
	must(t, err)
	s.want("status", listing.Status+listing.Error, models.ListingLive)

	manager.Delete("/admin/listings/" + text(listing.ID)).AssertRedirect(path)
	s.run()
	s.want("status", s.listing(listing).Status, models.ListingEnded)

	signIn(s.client, models.RoleFulfillment).Get(path).AssertForbidden()
}

func TestCardsFillInTheirListing(t *testing.T) {
	s := newSync(t)
	ebay := s.connectEbay()
	manager := signIn(s.client, models.RoleManager)

	price := int64(9900)
	addSingles(t, s.ctx, "one", bolt(), nearMint(4, 200),
		singles.Copies{Condition: "lp", Finish: "Foil", Quantity: 1, Price: &price},
		singles.Copies{Condition: "dmg", Finish: "Normal", Quantity: 1, Price: &price},
		singles.Copies{Grader: "PSA", Grade: "9", CertNumber: "12345678", Finish: "Normal", Quantity: 1, Price: &price},
		singles.Copies{Grader: "Beckett", Grade: "8.5 NM-MT+", CertNumber: "7", Finish: "Normal", Quantity: 1, Price: &price},
	)
	product := productByHandle(t, s.ctx, "lightning-bolt-magic-2010-146")
	must(t, model.Create(s.ctx, &models.ProductMedium{ProductID: product.ID, URL: "https://cdn.example.com/bolt.jpg"}))
	path := fmt.Sprintf("/admin/products/%d/listings/%d", product.ID, ebay.ID)
	variants := map[string]int64{"": 0}
	for _, v := range product.Variants {
		variants[v.Title] = v.ID
	}

	// The category and condition of the last listing are for something else...
	other := s.sellPictured("Mug", 2000, 1)
	details := cardDetails("Mug")
	details.CategoryID, details.Condition = "20", "NEW"
	_, err := syncing.SaveListing(s.ctx, ebay, other.ProductID, nil, details)
	must(t, err)

	for _, test := range []struct {
		variant, title, condition string
		details                   obj
	}{
		{"", "", "", obj{}},
		{"Near Mint / Normal", " Near Mint", "USED_VERY_GOOD", obj{"40001": "400010"}},
		{"Lightly Played / Foil", " Foil Lightly Played", "USED_VERY_GOOD", obj{"40001": "400015"}},
		{"Damaged / Normal", " Damaged", "", obj{}},
		{"PSA 9 (12345678) / Normal", " PSA 9", "LIKE_NEW", obj{"27501": "275010", "27502": "275022", "27503": "12345678"}},
		{"Beckett 8.5 NM-MT+ (7) / Normal", " Beckett 8.5 NM-MT+", "LIKE_NEW", obj{"27501": "2750123", "27502": "275023", "27503": "7"}},
	} {
		manager.Get(path+"?variant="+text(variants[test.variant])).AssertInertia("Admin/Products/Listing").
			AssertProp("details.title", "Lightning Bolt (Magic 2010 #146)"+test.title).
			AssertProp("details.condition", test.condition).AssertProp("details.condition_details", test.details).
			AssertProp("details.category_id", "183454").AssertProp("details.terms.shipping", "fulfillment-1").
			AssertProp("details.specifics.Game", "Magic: The Gathering").AssertProp("details.specifics.Set", "Magic 2010")
	}

	slab := variants["PSA 9 (12345678) / Normal"]
	details = cardDetails("Lightning Bolt PSA 9")
	details.Condition, details.ConditionDetails = "LIKE_NEW", map[string]string{"27501": "275010", "27502": "275022", "27503": "12345678"}
	manager.PutJSON(path, obj{"variant_id": slab, "details": details}).AssertValid()
	// The first round finds the new card...
	for range 2 {
		s.run()
	}

	listing, err := model.Query[models.SyncListing]().WhereEq("variant_id", slab).First(s.ctx)
	must(t, err)
	s.want("status", listing.Status+listing.Error, models.ListingLive)
	s.want("what eBay knows", fmt.Sprint(s.ebay.items["TCG-"+text(slab)]["conditionDescriptors"]),
		"[map[name:27501 values:[275010]] map[name:27502 values:[275022]] map[additionalInfo:12345678 name:27503]]")
}

func TestEbayCanBeTheFirstConnection(t *testing.T) {
	s := newSync(t)
	s.sellPictured("Charizard", 2000, 1)

	c, err := syncing.Connect(s.ctx, "ebay", "", map[string]string{
		"client_id": "app-1", "client_secret": "secret", "redirect_name": "Slate-RuName", "deletion_token": deletionToken, "postal_code": "49426",
	})
	must(t, err)
	address, err := syncing.StartSignIn(s.ctx, c)
	must(t, err)
	parsed, err := url.Parse(address)
	must(t, err)
	s.want("where to sign in", parsed.Host+" "+parsed.Query().Get("redirect_uri"), "auth.ebay.com Slate-RuName")
	_, err = syncing.FinishSignIn(s.ctx, url.Values{"code": {"abc"}, "state": {parsed.Query().Get("state")}})
	must(t, err)

	for range 2 {
		s.run()
	}
	s.healthy()

	v := slateVariant(t, s.ctx, "charizard")
	listing := s.list(s.reload(c), v, "Charizard")
	s.want("status", listing.Status+listing.Error, models.ListingLive)
	s.want("price", s.ebay.price("charizard"), "20.00")

	places, err := model.Query[models.SyncPlace]().Pluck[string](s.ctx, "name")
	must(t, err)
	s.want("places", fmt.Sprint(places), "[Main location]")
}

func TestAMarketplaceOnlyListsWhatItsStoreSells(t *testing.T) {
	s := newSync(t)
	second, _ := secondStore(t, s.client)
	card := s.sellPictured("Charizard", 2000, 1)
	ebay := s.connectEbay()
	listing := s.list(ebay, card, "Charizard Holo")
	s.want("status", listing.Status+listing.Error, models.ListingLive)

	offerIn(t, s.ctx, card, second.ID)
	s.run()
	s.want("status", s.listing(listing).Status, models.ListingEnded)

	if _, err := syncing.SaveListing(s.ctx, ebay, card.ProductID, nil, cardDetails("Charizard Holo")); err == nil {
		t.Error("eBay lists what its store doesn't sell")
	}
}
