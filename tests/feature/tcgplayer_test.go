package feature_test

import (
	"context"
	"encoding/csv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const (
	tcgPage   = "/admin/singles/tcgplayer"
	tcgHeader = "TCGplayer Id,Product Line,Set Name,Product Name,Title,Number,Rarity,Condition,TCG Market Price,TCG Direct Low,TCG Low Price With Shipping,TCG Low Price,Total Quantity,Add to Quantity,TCG Marketplace Price,Photo URL\n"
)

// tcgBolt is TCGplayer's row for a Near Mint Lightning Bolt.
func tcgBolt(quantity, price string) string {
	return "991,Magic,Magic 2010 (M10),Lightning Bolt,,146,C,Near Mint,2.00,,,1.90," + quantity + ",0," + price + ",\n"
}

func tcgStaff(t testing.TB, client *laraveltest.Client) *laraveltest.Client {
	t.Helper()
	enable(t, client.Context(), "singles", nil)
	enable(t, client.Context(), "tcgplayer", nil)

	return signIn(client, models.RoleManager).WithHeader("Referer", tcgPage)
}

func sendTCG(staff *laraveltest.Client, content string) *webtest.Response {
	return staff.Upload(tcgPage+"/files", nil, webtest.File{Field: "file", Name: "export.csv", Content: []byte(content)})
}

func tcgFile(t testing.TB, ctx context.Context) string {
	t.Helper()
	file, err := model.Query[models.TCGplayerFile]().OrderByDesc("id").First(ctx)
	must(t, err)

	return tcgPage + "/files/" + text(file.ID)
}

// download returns the rows of the file for TCGplayer, by its number.
func download(t testing.TB, staff *laraveltest.Client) map[string][]string {
	t.Helper()
	records, err := csv.NewReader(strings.NewReader(staff.Get(tcgFile(t, staff.Context()) + "/upload.csv").AssertOK().Body)).ReadAll()
	must(t, err)
	if strings.Join(records[0], ",")+"\n" != tcgHeader {
		t.Fatalf("header: %v", records[0])
	}

	rows := map[string][]string{}
	for _, r := range records[1:] {
		rows[r[0]] = r
	}

	return rows
}

func TestSinglesGoToTCGplayerAndSalesComeBack(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	staff := tcgStaff(t, client)
	added := addSingles(t, ctx, "a", bolt(), nearMint(5, 225), singles.Copies{Condition: "lp", Finish: "Foil", Quantity: 1, Price: new(int64(2800))})
	bolt := added.VariantIDs[0]

	staff.Get(tcgPage).AssertOK().AssertInertia("Admin/Singles/TCGplayer").AssertProp("unlisted", []any{map[string]any{"game": "Magic: The Gathering", "set": "Magic 2010", "cards": 1}})

	// One stays in the store, and so does the only foil. Slate doesn't have the Pikachu...
	sendTCG(staff, "\ufeff"+tcgHeader+tcgBolt("0", "")+
		"992,Magic,Magic 2010 (M10),Lightning Bolt,,146,C,Lightly Played Foil,30.00,,,,0,0,,\n"+
		"994,Pokemon,Base Set,Pikachu,,058/102,C,Near Mint,,,,,3,0,1.00,\n").AssertValid()
	staff.Get(tcgPage).AssertProp("file.status", "ready").AssertProp("file.unknown", 1).AssertProp("summary.added", 4).AssertProp("unlisted", []any{})

	rows := download(t, staff)
	if r := rows["991"]; len(rows) != 1 || r[3] != "Lightning Bolt" || r[8] != "2.00" || r[12] != "0" || r[13] != "4" || r[14] != "2.25" {
		t.Fatalf("rows: %v", rows)
	}

	// Without an answer, Slate can't know what to compare the next file with...
	sendTCG(staff, tcgHeader+tcgBolt("4", "2.25")).AssertInvalid("file")
	staff.PutJSON(tcgFile(t, ctx), obj{"live": true}).AssertValid()

	// Two sold there, and one at the counter...
	sendTCG(staff, tcgHeader+tcgBolt("2", "2.25")).AssertValid()
	listing, err := model.Query[models.TCGplayerListing]().WhereEq("sku", "991").First(ctx)
	must(t, err)
	staff.Get(tcgPage).AssertProp("file.status", "review").AssertProp("missing.0.missing", 2)
	if onHand, _ := level(t, ctx, bolt); onHand != 5 {
		t.Fatalf("the stock changed before staff looked: %d", onHand)
	}
	sales := tcgFile(t, ctx) + "/sales"
	staff.PutJSON(sales, obj{"sold": obj{text(listing.ID): 3}}).AssertInvalid("sold." + text(listing.ID))
	staff.PutJSON(sales, obj{"sold": obj{text(listing.ID): 2}}).AssertValid()
	staff.PutJSON(sales, obj{"sold": obj{text(listing.ID): 2}}).AssertInvalid("file")

	if onHand, _ := level(t, ctx, bolt); onHand != 3 {
		t.Fatalf("on hand: %d", onHand)
	}
	client.AssertDatabaseHas("inventory_movements", db.Values{"variant_id": bolt, "kind": "sold", "on_hand_delta": -2, "source": "tcgplayer"})

	// Three are left, one stays, and two are listed, so there is nothing to change.
	staff.Get(tcgPage).AssertProp("summary.cards", 0)
}

func TestAFileThatWasNotUsedChangesNothing(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	staff := tcgStaff(t, client)
	added := addSingles(t, ctx, "a", bolt(), nearMint(5, 225))

	sendTCG(staff, tcgHeader+tcgBolt("1", "2.00")).AssertValid()
	staff.PutJSON(tcgFile(t, ctx), obj{"live": true}).AssertInvalid("file")
	if r := download(t, staff)["991"]; r[13] != "3" {
		t.Fatalf("row: %v", r)
	}
	staff.PutJSON(tcgFile(t, ctx), obj{"live": false}).AssertValid()

	// Nothing sold, because the three were never there...
	sendTCG(staff, tcgHeader+tcgBolt("1", "2.00")).AssertValid()
	staff.Get(tcgPage).AssertProp("file.status", "ready").AssertProp("summary.added", 3)
	if onHand, _ := level(t, ctx, added.VariantIDs[0]); onHand != 5 {
		t.Fatalf("on hand: %d", onHand)
	}
}

func TestACardThatSoldTwiceIsReported(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	staff := tcgStaff(t, client)
	variant := addSingles(t, ctx, "a", bolt(), nearMint(2, 225)).VariantIDs[0]
	staff.PutJSON(tcgPage+"/settings", obj{"keep": 0, "most": 0, "percent": 100, "minimum_price": 0}).AssertValid()

	sendTCG(staff, tcgHeader+tcgBolt("2", "2.25")).AssertValid()
	_, err := db.Exec(ctx, "update inventory_levels set committed = 1 where variant_id = ?", variant)
	must(t, err)
	sendTCG(staff, tcgHeader+tcgBolt("0", "2.25")).AssertValid()
	staff.PutJSON(tcgFile(t, ctx)+"/sales", obj{"sold": obj{}}).AssertValid()

	staff.Get(tcgPage).AssertProp("file.oversold.0.quantity", 1).AssertProp("file.oversold.0.title", "Lightning Bolt (Magic 2010 #146), Near Mint / Normal")
	if onHand, committed := level(t, ctx, variant); onHand != 1 || committed != 1 {
		t.Fatalf("on hand: %d, committed: %d", onHand, committed)
	}
}

func TestStaffChooseWhatToListOnTCGplayer(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	staff := tcgStaff(t, client)
	variant := addSingles(t, ctx, "a", bolt(), nearMint(10, 225)).VariantIDs[0]
	sendTCG(staff, tcgHeader+tcgBolt("6", "2.25")).AssertValid()

	set := func(keep, most, percent, minimum int) {
		t.Helper()
		staff.PutJSON(tcgPage+"/settings", obj{"keep": keep, "most": most, "percent": percent, "minimum_price": minimum}).AssertValid()
	}

	set(2, 4, 120, 0)
	if r := download(t, staff)["991"]; r[13] != "-2" || r[14] != "2.70" {
		t.Fatalf("row: %v", r)
	}

	// What somebody downloaded doesn't change behind their back...
	set(0, 0, 100, 0)
	if r := download(t, staff)["991"]; r[13] != "-2" {
		t.Fatalf("row: %v", r)
	}
	staff.PutJSON(tcgFile(t, ctx), obj{"live": true}).AssertValid()

	// Too cheap, so it goes off, at the price that it has...
	set(0, 0, 100, 500)
	sendTCG(staff, tcgHeader+tcgBolt("4", "2.70")).AssertValid()
	staff.Get(tcgPage).AssertProp("summary.ended", 1)
	if r := download(t, staff)["991"]; r[13] != "-4" || r[14] != "2.70" {
		t.Fatalf("row: %v", r)
	}
	staff.PutJSON(tcgFile(t, ctx), obj{"live": false}).AssertValid()

	// A draft isn't for sale anywhere...
	set(0, 0, 100, 0)
	_, err := db.Exec(ctx, "update products set status = 'draft' where id = (select product_id from variants where id = ?)", variant)
	must(t, err)
	sendTCG(staff, tcgHeader+tcgBolt("4", "2.70")).AssertValid()
	staff.Get(tcgPage).AssertProp("summary.ended", 1)

	staff.PutJSON(tcgPage+"/settings", obj{"keep": -1, "percent": 100}).AssertInvalid("keep")
}

func TestTCGplayerRowsThatFitTwoWaysAreLeftOut(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	staff := tcgStaff(t, client)
	addSingles(t, ctx, "a", bolt(), nearMint(5, 225))
	charizard := card.Card{Source: models.CardByHand, Game: card.Game{ID: "pokemon", Name: "Pokémon"}, SetName: "Base Set", Number: "4", Name: "Charizard", Language: "ja"}
	addSingles(t, ctx, "b", charizard, singles.Copies{Condition: "nm", Finish: "Holofoil", Quantity: 3, Price: new(int64(90000))})

	sendTCG(staff, tcgHeader+tcgBolt("0", "")+
		"996,Magic,Magic 2010,Lightning Bolt (Promo),,146,C,Near Mint,,,,,0,0,,\n"+
		"993,Pokemon,Base Set,Charizard - 4/102,,004/102,R,Near Mint Holofoil - Japanese,,,,,0,0,,\n"+
		"997,Pokemon,Base Set,Charizard - 4/102,,004/102,R,Near Mint Holofoil,,,,,0,0,,\n").AssertValid()

	if rows := download(t, staff); len(rows) != 1 || rows["993"][13] != "2" || rows["993"][14] != "900.00" {
		t.Fatalf("rows: %v", rows)
	}
	staff.Get(tcgPage).AssertProp("unlisted.0.set", "Magic 2010")
}

func TestOtherFilesAreRefused(t *testing.T) {
	client := tests.New(t)
	staff := tcgStaff(t, client)

	for _, content := range []string{
		"",
		"Order #,FirstName,LastName\n1,Kit,Doe\n",
		tcgHeader + tcgBolt("two", "2.25"),
		tcgHeader + tcgBolt("2", "cheap"),
	} {
		sendTCG(staff, content).AssertInvalid("file")
	}
	client.AssertDatabaseCount("tcgplayer_files", 0)
	client.AssertDatabaseCount("tcgplayer_listings", 0)

	must(t, module.From(client.Context()).Configure(client.Context(), "tcgplayer", false, nil))
	staff.Get(tcgPage).AssertNotFound()
}

func TestEachStoreHasItsOwnTCGplayer(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	second, _ := secondStore(t, client)
	staff := tcgStaff(t, client)
	addSingles(t, ctx, "a", bolt(), nearMint(5, 225))
	sendTCG(staff, tcgHeader+tcgBolt("0", "")).AssertValid()
	path := tcgFile(t, ctx)

	there := limitedTo(client, models.RoleManager, second.ID)
	other := client.NewBrowser().ActingAs(&there).WithoutRedirects()
	other.Get(tcgPage).AssertOK().AssertProp("file", nil).AssertProp("unlisted", []any{})
	other.Get(path + "/upload.csv").AssertNotFound()
}
