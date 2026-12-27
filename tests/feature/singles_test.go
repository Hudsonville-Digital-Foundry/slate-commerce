package feature_test

import (
	"context"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const boltID = "146e0000-0000-0000-0000-000000000146"

var scryfallBolt = obj{
	"id": boltID, "name": "Lightning Bolt", "lang": "en", "set": "m10", "set_name": "Magic 2010", "collector_number": "146",
	"rarity": "common", "finishes": []string{"nonfoil", "foil"}, "tcgplayer_id": 32540,
	"image_uris": obj{"normal": "https://cards.scryfall.io/normal/bolt.jpg"},
}

// market plays Scryfall and JustTCG. Prices are by condition and printing.
type market struct {
	*httpclienttest.Fake
	prices map[[2]string]float64
	status int
}

func newMarket(t testing.TB, client *laraveltest.Client) *market {
	t.Helper()
	m := &market{Fake: httpclienttest.New(client).PreventStrayRequests(), status: 200, prices: map[[2]string]float64{
		{"Near Mint", "Normal"}: 2, {"Lightly Played", "Normal"}: 1.6, {"Near Mint", "Foil"}: 40,
	}}

	m.Respond("api.scryfall.com/cards/search*", httpclienttest.JSON(obj{"data": []obj{scryfallBolt}})).
		Respond("api.scryfall.com/cards/*", httpclienttest.JSON(scryfallBolt)).
		Respond("api.justtcg.com/v1/games", httpclienttest.JSON(obj{"data": []obj{
			{"id": "magic-the-gathering", "name": "Magic: The Gathering"}, {"id": "disney-lorcana", "name": "Disney Lorcana"},
		}})).
		Respond("api.justtcg.com/v1/cards", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			variants := []obj{}
			for key, price := range m.prices {
				variants = append(variants, obj{
					"condition": key[0], "printing": key[1], "language": "English", "price": price, "lastUpdated": 1798000000,
					"tcgplayerSkuId": map[bool]string{true: "991", false: "992"}[key == [2]string{"Near Mint", "Normal"}],
				})
			}

			return httpclienttest.JSON(obj{"data": []obj{{
				"id": "bolt-m10", "name": "Lightning Bolt", "game": "Magic: The Gathering", "tcgplayerId": "32540", "scryfallId": boltID, "variants": variants,
			}}}).WithStatus(m.status)
		}))

	enable(t, client.Context(), "singles", nil)
	enable(t, client.Context(), "scryfall", nil)
	enable(t, client.Context(), "justtcg", module.Settings{"key": "tcg_test"})

	return m
}

func bolt() card.Card {
	return card.Card{
		Source: "scryfall", SourceID: boltID, Game: card.Game{ID: "magic", Name: "Magic: The Gathering"}, SetCode: "M10", SetName: "Magic 2010",
		Number: "146", Name: "Lightning Bolt", Rarity: "common", Finishes: []string{"Normal", "Foil"}, Refs: card.Refs{Scryfall: boltID},
	}
}

func addSingles(t testing.TB, ctx context.Context, key string, c card.Card, copies ...singles.Copies) singles.Added {
	t.Helper()
	added, err := singles.Add(ctx, singles.Intake{Card: c, Copies: copies, LocationID: mainLocation(t, ctx), Key: key})
	must(t, err)

	return added
}

func nearMint(quantity, price int64) singles.Copies {
	return singles.Copies{Condition: "nm", Quantity: quantity, Price: &price}
}

func copiesOf(t testing.TB, ctx context.Context, variantID int64) (models.CardVariant, models.Variant) {
	t.Helper()
	row, err := model.Query[models.CardVariant]().WhereEq("variant_id", variantID).With("variant", "card").First(ctx)
	must(t, err)

	return row, *row.Variant
}

func TestStaffFindACardAndAddCopies(t *testing.T) {
	client := tests.New(t)
	newMarket(t, client)
	ctx := client.Context()
	staff := signIn(client, models.RoleManager)

	found := staff.GetJSON("/admin/singles/card?source=scryfall&language=en&source_id=" + boltID).AssertOK().JSON[obj]()
	if first := found["suggestions"].([]any)[0].(obj); first["price"] != 200.0 || first["offer"].(obj)["credit"] != 130.0 {
		t.Fatalf("suggestions: %v", found)
	}

	form := obj{
		"source": "scryfall", "source_id": boltID, "language": "en", "location_id": mainLocation(t, ctx), "key": "one",
		"copies": []obj{
			{"condition": "nm", "finish": "Normal", "quantity": 4, "price": 200, "follows_market": true},
			// Nobody sold this condition lately, so it is estimated from Near Mint...
			{"condition": "mp", "finish": "Foil", "quantity": 1, "price": nil, "follows_market": true},
			{"grader": "PSA", "grade": "9", "cert_number": "12345678", "finish": "Normal", "quantity": 1, "price": 9900},
		},
	}
	staff.PostJSON("/admin/singles", form).AssertValid()
	// Pressing the button twice adds nothing...
	staff.PostJSON("/admin/singles", form).AssertValid()

	product := productByHandle(t, ctx, "lightning-bolt-magic-2010-146")
	if product.Title != "Lightning Bolt (Magic 2010 #146)" || len(product.Variants) != 3 || product.Status != models.ProductActive {
		t.Fatalf("product: %+v", product)
	}
	client.AssertDatabaseHas("variants", db.Values{"title": "Near Mint / Normal", "price": 200, "sku": "TCG-" + text(product.Variants[0].ID)})
	client.AssertDatabaseHas("variants", db.Values{"title": "Moderately Played / Foil", "price": 2800})
	client.AssertDatabaseHas("variants", db.Values{"title": "PSA 9 (12345678) / Normal", "price": 9900})
	client.AssertDatabaseHas("inventory_movements", db.Values{"kind": models.MovementReceived, "on_hand_delta": 4})
	client.AssertDatabaseCount("inventory_movements", 3)
}

func TestAddingACardAgainRaisesItsStock(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	first := addSingles(t, ctx, "a", bolt(), nearMint(2, 200))
	// The same card, as someone typed it...
	typed := bolt()
	typed.Source, typed.SourceID, typed.SetCode, typed.Number = models.CardByHand, "", "", "0146/249"
	second := addSingles(t, ctx, "b", typed, singles.Copies{Condition: "nm", Quantity: 3}, singles.Copies{Condition: "lp", Quantity: 1, Price: new(int64(150))})

	if second.Created || second.Product.ID != first.Product.ID || second.VariantIDs[0] != first.VariantIDs[0] {
		t.Fatalf("second: %+v", second)
	}
	if onHand, _ := level(t, ctx, first.VariantIDs[0]); onHand != 5 {
		t.Fatalf("on hand: %d", onHand)
	}
	if _, variant := copiesOf(t, ctx, first.VariantIDs[0]); variant.Price != 200 {
		t.Fatalf("price: %d", variant.Price)
	}

	japanese := bolt()
	japanese.SourceID, japanese.Language = "ja-bolt", "ja"
	if other := addSingles(t, ctx, "c", japanese, nearMint(1, 500)); !other.Created {
		t.Fatal("a Japanese card is another product")
	}
}

func TestTheProductFormKnowsWhatIsACard(t *testing.T) {
	client := tests.New(t)
	card := addSingles(t, client.Context(), "a", bolt(), nearMint(2, 200))
	red, _ := sellMugs(t, client.Context())
	manager := signIn(client, models.RoleManager)

	manager.Get("/admin/products/" + text(card.Product.ID)).AssertInertia("Admin/Products/Edit").AssertProp("is_card", true)
	manager.Get("/admin/products/"+text(red.ProductID)).AssertProp("is_card", false)
}

func TestACardThatWasDeletedCanComeBack(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	first := addSingles(t, ctx, "a", bolt(), nearMint(2, 200))
	signIn(client, models.RoleManager).Delete("/admin/products/" + text(first.Product.ID)).AssertValid()
	second := addSingles(t, ctx, "b", bolt(), nearMint(1, 300))

	if !second.Created || second.Product.ID == first.Product.ID {
		t.Fatalf("second: %+v", second)
	}
	client.AssertDatabaseCount("cards", 1)
}

func TestWrongCopiesAreRefused(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	for field, copies := range map[string]singles.Copies{
		"copies.0.condition":   {Condition: "mint", Quantity: 1, Price: new(int64(1))},
		"copies.0.cert_number": {Grader: "PSA", Grade: "10", Quantity: 1, Price: new(int64(1))},
		"copies.0.quantity":    {Condition: "nm", Quantity: -1, Price: new(int64(1))},
		"copies.0.price":       {Condition: "nm", Quantity: 1},
	} {
		_, err := singles.Add(ctx, singles.Intake{Card: bolt(), Copies: []singles.Copies{copies}, LocationID: mainLocation(t, ctx), Key: field})
		if problem, ok := err.(*singles.Problem); !ok || problem.Field != field {
			t.Errorf("%s: %v", field, err)
		}
	}
	client.AssertDatabaseCount("products", 0)
}

func TestPricesFollowTheMarket(t *testing.T) {
	client := tests.New(t)
	m := newMarket(t, client)
	ctx := client.Context()

	added := addSingles(t, ctx, "a", bolt(),
		singles.Copies{Condition: "nm", Quantity: 1, FollowsMarket: true},
		singles.Copies{Condition: "nm", Finish: "Foil", Quantity: 1, FollowsMarket: true},
		singles.Copies{Condition: "lp", Quantity: 1, Price: new(int64(175))},
	)

	m.prices = map[[2]string]float64{{"Near Mint", "Normal"}: 2.5, {"Near Mint", "Foil"}: 4, {"Lightly Played", "Normal"}: 1}
	must(t, singles.Work(ctx))

	if row, v := copiesOf(t, ctx, added.VariantIDs[0]); v.Price != 250 || *row.MarketPrice != 250 || row.Card.JustTCGID != "bolt-m10" {
		t.Fatalf("followed: %+v %d", row, v.Price)
	}
	// From 40 to 4 dollars may be a mistake...
	row, v := copiesOf(t, ctx, added.VariantIDs[1])
	if v.Price != 4000 || row.ProposedPrice == nil || *row.ProposedPrice != 400 {
		t.Fatalf("held: %+v %d", row, v.Price)
	}
	if row, v := copiesOf(t, ctx, added.VariantIDs[2]); v.Price != 175 || *row.MarketPrice != 100 {
		t.Fatalf("fixed: %+v %d", row, v.Price)
	}

	staff := signIn(client, models.RoleManager)
	staff.PutJSON("/admin/singles/"+text(row.ID), obj{"price": 400, "follows_market": true}).AssertValid()
	if row, v := copiesOf(t, ctx, added.VariantIDs[1]); v.Price != 400 || row.ProposedPrice != nil || !row.FollowsMarket {
		t.Fatalf("approved: %+v %d", row, v.Price)
	}

	rules, err := singles.LoadPricing(ctx)
	must(t, err)
	rules.Percent, rules.Rounding = 90, models.RoundNines
	must(t, singles.SavePricing(ctx, rules))
	must(t, singles.Work(ctx))
	if _, v := copiesOf(t, ctx, added.VariantIDs[0]); v.Price != 299 {
		t.Fatalf("after new rules: %d", v.Price)
	}
}

func TestAPriceThatStaffSetStopsFollowing(t *testing.T) {
	client := tests.New(t)
	m := newMarket(t, client)
	ctx := client.Context()
	added := addSingles(t, ctx, "a", bolt(), singles.Copies{Condition: "nm", Quantity: 1, FollowsMarket: true})

	_, err := model.Query[models.Variant]().WhereEq("id", added.VariantIDs[0]).Update(ctx, db.Values{"price": 325})
	must(t, err)
	m.prices[[2]string{"Near Mint", "Normal"}] = 2.2
	must(t, singles.Work(ctx))

	if row, v := copiesOf(t, ctx, added.VariantIDs[0]); v.Price != 325 || row.FollowsMarket {
		t.Fatalf("%+v %d", row, v.Price)
	}
}

func TestMarketPricesWaitWhenThePlanIsUsedUp(t *testing.T) {
	client := tests.New(t)
	m := newMarket(t, client)
	ctx := client.Context()
	added := addSingles(t, ctx, "a", bolt(), singles.Copies{Condition: "nm", Quantity: 1, FollowsMarket: true})

	m.status = 429
	must(t, singles.Work(ctx))
	rules, err := singles.LoadPricing(ctx)
	must(t, err)
	if rules.Problem == "" || !rules.PausedUntil.After(time.Now()) {
		t.Fatalf("rules: %+v", rules)
	}

	// Without a plan, its prices can't be used anymore, but the store's own stay...
	must(t, module.From(ctx).Configure(ctx, "justtcg", false, nil))
	must(t, singles.Work(ctx))
	if row, v := copiesOf(t, ctx, added.VariantIDs[0]); row.MarketPrice != nil || v.Price != 200 {
		t.Fatalf("%+v %d", row, v.Price)
	}
}

const tcgplayerFile = `TCGplayer Id,Product Line,Set Name,Product Name,Title,Number,Rarity,Condition,TCG Market Price,TCG Direct Low,TCG Low Price With Shipping,TCG Low Price,Total Quantity,Add to Quantity,TCG Marketplace Price,Photo URL
991,Magic,Magic 2010 (M10),Lightning Bolt,,146,C,Near Mint,2.00,,,1.90,7,0,2.25,
992,Magic,Magic 2010 (M10),Lightning Bolt,,146,C,Lightly Played Foil,30.00,,,,1,0,28.00,
993,Pokemon,Base Set,Charizard - 4/102,,004/102,R,Near Mint 1st Edition Holofoil,,,,,2,0,999.00,
994,Pokemon,Base Set,Pikachu,,058/102,C,Near Mint,,,,,0,0,,
995,Pokemon,Base Set,Base Set Booster Box,,,,Unopened,,,,,1,0,20000.00,
`

func TestSinglesAreImportedFromTCGplayer(t *testing.T) {
	client := tests.New(t)
	newMarket(t, client)
	ctx := client.Context()

	result := importCSV(t, ctx, importer.Singles, tcgplayerFile)
	if result.Created != 2 || result.Updated != 1 || result.Skipped != 1 {
		t.Fatalf("result: %+v", result)
	}
	client.AssertDatabaseHas("variants", db.Values{"title": "Lightly Played / Foil", "price": 2800})
	client.AssertDatabaseHas("variants", db.Values{"title": "Near Mint / 1st Edition Holofoil", "price": 99900})

	// The file counts what is there, so importing it again adds nothing...
	importCSV(t, ctx, importer.Singles, tcgplayerFile)
	client.AssertDatabaseCount("cards", 2)
	variant, err := model.Query[models.Variant]().WhereEq("title", "Near Mint / Normal").First(ctx)
	must(t, err)
	if onHand, _ := level(t, ctx, variant.ID); onHand != 7 {
		t.Fatalf("on hand: %d", onHand)
	}

	// TCGplayer's number is enough to find the price, and then the card...
	must(t, singles.Work(ctx))
	if row, _ := copiesOf(t, ctx, variant.ID); row.MarketPrice == nil || row.Card.ScryfallID != boltID {
		t.Fatalf("row: %+v", row)
	}

	// ...and a catalog finds the product that the file made.
	if added := addSingles(t, ctx, "x", bolt(), nearMint(1, 225)); added.Created {
		t.Fatal("the imported card was added twice")
	}
}

func TestStaffSeeTheirSingles(t *testing.T) {
	client := tests.New(t)
	newMarket(t, client)
	ctx := client.Context()
	addSingles(t, ctx, "a", bolt(), nearMint(2, 200), singles.Copies{Condition: "hp", Quantity: 0, Price: new(int64(50))})
	staff := signIn(client, models.RoleManager)

	for query, count := range map[string]int{
		"": 1, "?show=all": 2, "?search=bolt+m10": 1, "?search=bolt+m11": 0, "?game=pokemon": 0, "?show=all&condition=hp": 1, "?condition=graded": 0, "?show=waiting": 0,
	} {
		staff.Get("/admin/singles"+query).AssertOK().AssertInertia("Admin/Singles/Index").AssertProp("singles.total", count)
	}
	staff.Get("/admin/singles/create?game=magic&search=bolt").AssertOK().AssertInertia("Admin/Singles/Create").AssertProp("results.0.name", "Lightning Bolt").AssertProp("games.1.id", "lorcana")
	staff.Get("/admin/singles/pricing").AssertOK()
	staff.PutJSON("/admin/singles/following", obj{"follow": true, "show": "all"}).AssertValid()
	client.AssertDatabaseCount("card_variants", 2)
	client.AssertDatabaseHas("card_variants", db.Values{"condition": "hp", "follows_market": true})
}

func TestShoppersFilterSingles(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sell(t, ctx, "Mug", 1800, 3)
	addSingles(t, ctx, "a", bolt(), nearMint(2, 200), singles.Copies{Condition: "hp", Quantity: 0, Price: new(int64(50))},
		singles.Copies{Grader: "PSA", Grade: "9", CertNumber: "1", Quantity: 1, Price: new(int64(9900))})

	for query, count := range map[string]int{
		"": 2, "?singles=only": 1, "?singles=none": 1, "?game=magic&set=Magic+2010": 1, "?game=pokemon": 0, "?condition=nm": 1, "?condition=hp": 0, "?condition=graded": 1, "?in_stock=true": 2,
	} {
		if data := client.GetJSON("/api/storefront/products" + query).AssertOK().JSON[obj]()["data"].([]any); len(data) != count {
			t.Errorf("%s has %d products", query, len(data))
		}
	}

	answer := client.GetJSON("/api/storefront/products/lightning-bolt-magic-2010-146").JSON[any]()
	spec := readSpec(t, "storefront")
	spec.check(t, "Product", answer)
	spec.check(t, "CardFacts", answer.(obj)["card"])
	spec.check(t, "CardCopies", answer.(obj)["variants"].([]any)[2].(obj)["card"])
	games := client.GetJSON("/api/storefront/card-games").JSON[[]any]()
	spec.check(t, "CardGame", games[0])
}

func TestOfferRulesDecideWhatTheStorePays(t *testing.T) {
	client := tests.New(t)
	newMarket(t, client)
	ctx := client.Context()
	staff := signIn(client, models.RoleManager)
	copies := nearMint(2, 200)
	copies.FollowsMarket = true
	added := addSingles(t, ctx, "a", bolt(), copies)

	pricing := obj{
		"percent": 100, "minimum_price": 25, "rounding": "exact", "cash_percent": 50, "credit_percent": 60, "hold_percent": 50,
		"lightly_played_percent": 85, "moderately_played_percent": 70, "heavily_played_percent": 50, "damaged_percent": 35,
	}
	offer := func(rules ...obj) singles.Offer {
		pricing["offer_rules"] = rules
		staff.PutJSON("/admin/singles/pricing", pricing).AssertValid()
		got, err := singles.OfferOf(ctx, added.VariantIDs[0])
		must(t, err)

		return *got
	}

	enough := obj{"game": "magic", "in_stock": 2, "cash_percent": 0, "credit_percent": 10}
	for _, test := range []struct {
		rules []obj
		want  singles.Offer
	}{
		{[]obj{}, singles.Offer{Cash: 100, Credit: 120}},
		{[]obj{enough, {"cash_percent": 90, "credit_percent": 90}}, singles.Offer{Cash: 0, Credit: 20}},
		{[]obj{{"in_stock": 3, "cash_percent": 1}, {"below": 200, "cash_percent": 1}, {"game": "pokemon"}, {"condition": "lp"}, {"rarity": "mythic"}}, singles.Offer{Cash: 100, Credit: 120}},
		{[]obj{{"rarity": "Common", "from": 200, "below": 201, "cash_percent": 40, "credit_percent": 45}}, singles.Offer{Cash: 80, Credit: 90}},
	} {
		if got := offer(test.rules...); got != test.want {
			t.Errorf("%v: %+v", test.rules, got)
		}
	}

	pricing["offer_rules"] = []obj{enough, {"from": 500, "below": 500}}
	staff.PutJSON("/admin/singles/pricing", pricing).AssertInvalid("offer_rules.1")
}
