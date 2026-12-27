package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/scans"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// seenBolt is what TCGGraph makes of a photo of the card.
func seenBolt() obj {
	return obj{
		"printingResolved": true, "finishResolved": false, "inSlab": false, "slab": nil,
		"card": obj{
			"id": "mtg_m10_146", "game": "magic-the-gathering", "language": "EN", "name": "Lightning Bolt", "collectorNumber": "146",
			"set": obj{"code": "m10", "name": "Magic 2010"}, "rarity": "Common",
			"printings": []obj{{"key": "nonfoil", "label": "Nonfoil", "externalIds": obj{"tcgplayerId": 32540}}, {"key": "foil", "label": "Foil"}},
		},
		"alternatives": []obj{},
	}
}

// scanner plays TCGGraph next to the market. Answers are for one photo each,
// and the last one stays.
type scanner struct {
	*market
	status  int
	matches []obj
	reason  string
}

func newScanner(t testing.TB, client *laraveltest.Client) *scanner {
	t.Helper()
	s := &scanner{market: newMarket(t, client), status: 200, matches: []obj{seenBolt()}}

	s.Respond("api.tcggraph.com/v1/scan", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
		return httpclienttest.JSON(obj{"matches": s.matches, "unresolved": []obj{{"reason": s.reason}}}).WithStatus(s.status)
	})).Respond("api.tcggraph.com/v1/cards*", httpclienttest.JSON(obj{"data": []obj{}}))

	enable(t, client.Context(), "tcggraph", module.Settings{"key": "tg_test"})

	return s
}

func scan(staff *laraveltest.Client, key string, more url.Values) *webtest.Response {
	fields := url.Values{"key": {key}, "condition": {"nm"}, "language": {"en"}, "small": {"data:image/jpeg;base64,AAAA"}}
	for name, value := range more {
		fields[name] = value
	}

	return staff.WithHeader("Accept", "application/json").Upload("/admin/singles/scans", fields, webtest.FakeImage("photo", "card.png", 50, 70))
}

func TestAScannedCardWaitsUntilStaffAddIt(t *testing.T) {
	client := tests.New(t)
	newScanner(t, client)
	ctx := client.Context()
	staff := signIn(client, models.RoleManager)

	row := scan(staff, "one", nil).AssertOK().JSON[obj]()
	if c := row["card"].(obj); c["source"] != "scryfall" || c["source_id"] != boltID || row["finish"] != "Normal" || row["note"] != "" {
		t.Fatalf("scan: %v", row)
	}
	// The same photo, because the answer got lost on the way...
	scan(staff, "one", nil).AssertOK()
	scan(staff, "two", nil).AssertOK()
	foil := scan(staff, "three", url.Values{"foil": {"1"}}).AssertOK().JSON[obj]()
	if foil["finish"] != "Foil" {
		t.Fatalf("foil: %v", foil)
	}
	client.AssertDatabaseCount("card_scans", 3)
	client.AssertDatabaseCount("cards", 0)

	staff.PutJSON("/admin/singles/scans/"+text(int64(foil["id"].(float64))), obj{"condition": "lp", "finish": "Foil", "quantity": 2, "price": 3000}).AssertOK()

	added := staff.PostJSON("/admin/singles/scans/intake", obj{"location_id": mainLocation(t, ctx)}).AssertOK().JSON[obj]()
	if added["cards"] != 4.0 || added["left"] != 0.0 {
		t.Fatalf("added: %v", added)
	}
	client.AssertDatabaseCount("card_scans", 0)
	client.AssertDatabaseHas("cards", db.Values{"scryfall_id": boltID, "set_name": "Magic 2010"})
	client.AssertDatabaseHas("variants", db.Values{"title": "Near Mint / Normal", "price": 200})
	client.AssertDatabaseHas("variants", db.Values{"title": "Lightly Played / Foil", "price": 3000})
	client.AssertDatabaseHas("inventory_movements", db.Values{"on_hand_delta": 2})
	client.AssertDatabaseCount("inventory_movements", 2)
}

func TestACardThatIsNotRecognizedIsFoundByName(t *testing.T) {
	client := tests.New(t)
	s := newScanner(t, client)
	s.matches, s.reason = nil, "glare"
	staff := signIn(client, models.RoleManager)

	row := scan(staff, "one", nil).AssertOK().JSON[obj]()
	if row["card"] != nil || row["note"] == "" {
		t.Fatalf("scan: %v", row)
	}

	intake := obj{"location_id": mainLocation(t, client.Context())}
	if added := staff.PostJSON("/admin/singles/scans/intake", intake).AssertOK().JSON[obj](); added["cards"] != 0.0 || added["left"] != 0.0 {
		t.Fatalf("added: %v", added)
	}

	found := staff.GetJSON("/admin/singles/scans/cards?game=magic&search=bolt&language=en").AssertOK().JSON[obj]()["cards"].([]any)[0].(obj)
	row = staff.PutJSON("/admin/singles/scans/"+text(int64(row["id"].(float64)))+"/card",
		obj{"source": found["source"], "source_id": found["source_id"], "language": "en"}).AssertOK().JSON[obj]()
	if row["card"].(obj)["name"] != "Lightning Bolt" || row["note"] != "" || len(row["suggestions"].([]any)) == 0 {
		t.Fatalf("chosen: %v", row)
	}
}

func TestACardWithoutAPriceStaysOnThePile(t *testing.T) {
	client := tests.New(t)
	s := newScanner(t, client)
	ctx := client.Context()
	staff := signIn(client, models.RoleManager)
	must(t, module.From(ctx).Configure(ctx, "justtcg", false, nil))

	scan(staff, "one", nil).AssertOK()
	// A game that no catalog here has stays what the scanner says...
	s.matches[0]["card"] = obj{
		"id": "opc_op01_1", "game": "one-piece", "name": "Zoro", "collectorNumber": "001", "set": obj{"code": "op01", "name": "Romance Dawn"},
		"printings": []obj{{"key": "normal", "label": "Normal"}},
	}
	zoro := scan(staff, "two", nil).AssertOK().JSON[obj]()
	staff.PutJSON("/admin/singles/scans/"+text(int64(zoro["id"].(float64))), obj{"condition": "nm", "finish": "Normal", "quantity": 1, "price": 500}).AssertOK()

	intake := obj{"location_id": mainLocation(t, ctx), "again": true}
	if added := staff.PostJSON("/admin/singles/scans/intake", intake).AssertOK().JSON[obj](); added["cards"] != 1.0 || added["left"] != 0.0 {
		t.Fatalf("added: %v", added)
	}
	client.AssertDatabaseHas("cards", db.Values{"source": "tcggraph", "game": "one-piece", "name": "Zoro"})
	client.AssertDatabaseHas("card_scans", db.Values{"key": "one", "problem": "Enter a price. There is no market price for this condition."})
}

func TestAGradedCardIsReadFromItsLabel(t *testing.T) {
	client := tests.New(t)
	s := newScanner(t, client)
	s.matches[0]["inSlab"] = true
	s.matches[0]["slab"] = obj{"grader": "PSA", "grade": 9, "certNumber": "12345678"}
	staff := signIn(client, models.RoleManager)

	row := scan(staff, "one", nil).AssertOK().JSON[obj]()
	if row["grader"] != "PSA" || row["grade"] != "9" || row["cert_number"] != "12345678" || row["condition"] != "" {
		t.Fatalf("graded: %v", row)
	}

	staff.PutJSON("/admin/singles/scans/"+text(int64(row["id"].(float64))), obj{
		"finish": "Normal", "grader": "PSA", "grade": "9", "cert_number": "12345678", "quantity": 1, "price": 9900,
	}).AssertOK()
	staff.PostJSON("/admin/singles/scans/intake", obj{"location_id": mainLocation(t, client.Context())}).AssertOK()
	client.AssertDatabaseHas("variants", db.Values{"title": "PSA 9 (12345678) / Normal", "price": 9900, "one_of_a_kind": true})
}

func TestScanningStopsWhenTheAccountIsEmpty(t *testing.T) {
	client := tests.New(t)
	s := newScanner(t, client)
	staff := signIn(client, models.RoleManager)

	s.status = 402
	scan(staff, "one", nil).AssertInvalid("photo")
	// This one is worth another try...
	s.status = 502
	scan(staff, "one", nil).AssertStatus(503)
	s.status = 200
	scan(staff, "one", nil).AssertOK()
	client.AssertDatabaseCount("card_scans", 1)
}

func TestScansGoIntoALot(t *testing.T) {
	client := tests.New(t)
	newScanner(t, client)
	ctx := client.Context()
	staff := signIn(client, models.RoleManager)
	lot := models.Lot{StoreID: 1, Name: "Binder", Status: models.LotOpen, Percent: 100}
	must(t, lots.Save(ctx, &lot))

	scan(staff, "one", url.Values{"lot": {text(lot.ID)}}).AssertOK()
	staff.PostJSON("/admin/singles/scans/intake", obj{"location_id": mainLocation(t, ctx)}).AssertOK()
	client.AssertDatabaseCount("lot_cards", 0)
	staff.PostJSON("/admin/singles/scans/intake", obj{"location_id": mainLocation(t, ctx), "lot": lot.ID}).AssertOK()
	client.AssertDatabaseHas("lot_cards", db.Values{"lot_id": lot.ID, "quantity": 1, "bought": 1})
}

func TestScansBecomeATradeInOffer(t *testing.T) {
	client := tests.New(t)
	newScanner(t, client)
	ctx := client.Context()
	enable(t, ctx, "trade_ins", nil)
	staff := signIn(client, models.RoleManager)
	customer := person(t, ctx, "sam@example.com")

	scan(staff, "one", nil).AssertOK()
	scan(staff, "two", nil).AssertOK()
	staff.PostJSON("/admin/singles/scans/offer", obj{"customer_id": 0, "location_id": mainLocation(t, ctx)}).AssertInvalid("customer_id")
	client.AssertDatabaseCount("card_scans", 2)

	staff.PostJSON("/admin/singles/scans/offer", obj{"customer_id": customer.ID, "location_id": mainLocation(t, ctx)}).AssertValid()
	client.AssertDatabaseCount("card_scans", 0)
	// Half of the market price in cash, and 65 percent in credit...
	client.AssertDatabaseHas("trade_in_items", db.Values{"quantity": 2, "price": 200, "cash": 100, "credit": 130})
	client.AssertDatabaseCount("inventory_movements", 0)
}

func TestAPileIsOnlyForWhoeverScannedIt(t *testing.T) {
	client := tests.New(t)
	newScanner(t, client)
	row := scan(signIn(client, models.RoleManager), "one", nil).AssertOK().JSON[obj]()

	other := signIn(client, models.RoleManager)
	other.Delete("/admin/singles/scans/" + text(int64(row["id"].(float64)))).AssertNotFound()
	other.DeleteJSON("/admin/singles/scans", nil)
	client.AssertDatabaseCount("card_scans", 1)
}

func TestMarketPricesOfScansAreForgottenToo(t *testing.T) {
	client := tests.New(t)
	newScanner(t, client)
	ctx := client.Context()
	scan(signIn(client, models.RoleManager), "one", nil).AssertOK()

	must(t, module.From(ctx).Configure(ctx, "justtcg", false, nil))
	must(t, singles.Work(ctx))

	waiting, err := model.Query[models.CardScan]().First(ctx)
	must(t, err)
	rows, err := scans.Describe(ctx, []models.CardScan{waiting})
	must(t, err)
	if shown, _ := json.Marshal(rows); waiting.Quote != nil || len(rows[0].Suggestions) > 0 {
		t.Fatalf("scan: %s", shown)
	}
}
