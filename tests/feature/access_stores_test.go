package feature_test

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/alerts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/stores"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/policies"
	"github.com/hudsonville-digital-foundry/slate-commerce/reports"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// limitedTo makes a member of staff who only works on some stores.
func limitedTo(client *laraveltest.Client, role string, ids ...int64) models.User {
	return client.Create(factories.User, func(u *models.User) { u.Role, u.StoreIDs = role, new(db.NewJSON(ids)) })
}

func TestPeopleOnlySeeTheirStores(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	second, _ := secondStore(t, client)
	here, there := limitedTo(client, models.RoleManager, models.FirstStore), limitedTo(client, models.RoleManager, second.ID)
	for _, user := range []*models.User{&here, &there} {
		must(t, model.Update(ctx, user, db.Values{"alerts": db.NewJSON([]string{alerts.Orders})}))
	}
	order, shirt := paidOrder(t, client, 5, 1)
	path := "/admin/orders/" + text(order.ID)
	asHere, asThere := client.NewBrowser().ActingAs(&here).WithoutRedirects(), client.NewBrowser().ActingAs(&there).WithoutRedirects()

	asHere.Get(path).AssertOK()
	asHere.Get("/admin/orders").AssertProp("orders.total", 1)
	asHere.Get("/admin").AssertProp("summary.sales", order.Total)

	asThere.Get(path).AssertNotFound()
	asThere.PutJSON(path, obj{"note": "Hello"}).AssertNotFound()
	asThere.PostJSON(path+"/cancel", obj{}).AssertNotFound()
	for _, query := range []string{"", "?store_id=1"} {
		asThere.Get("/admin/orders"+query).AssertProp("orders.total", 0)
		asThere.Get("/admin"+query).AssertProp("summary.sales", 0).AssertProp("summary.unfulfilled", 0).AssertProp("recent", []any{})
	}
	asThere.Get("/admin/customers/"+text(*order.CustomerID)).AssertOK().AssertProp("orders.total", 0)

	// The movement stays, because stores share their stock...
	asThere.Get("/admin/inventory/"+text(shirt.ID)).AssertOK().AssertProp("movements.data.0.order", nil)

	// They work on their own store, whatever an address or a form says...
	asThere.Get("/admin/orders?store=1").AssertProp("store.id", second.ID).AssertProp("stores", []any{map[string]any{"id": second.ID, "name": second.Name}})
	asThere.WithHeader("X-Store", "1").PostJSON("/admin/discounts", obj{}).AssertInvalid("store")
	for _, page := range []string{"staff", "modules", "sync", "integrations", "stores", "monitor", "updates"} {
		client.NewBrowser().ActingAs(new(limitedTo(client, models.RoleManager, second.ID))).Get("/admin/" + page).AssertForbidden()
	}

	_, err := db.Exec(ctx, "update order_items set cost = 400 where order_id = ?", order.ID)
	must(t, err)
	for _, about := range []struct {
		source, figure string
		here           float64
	}{{"orders", "sales", float64(order.Total)}, {"items", "profit", 600}, {"items", "cost", 400}} {
		question := reports.Question{Source: about.source, Figures: []reports.Ask{{ID: about.figure}}}
		for user, want := range map[*models.User]float64{&here: about.here, &there: 0} {
			may, err := access.Of(ctx, *user)
			must(t, err)
			answer, err := reports.From(ctx).Ask(ctx, reports.ViewerOf(*user, may), question, reports.Scope{Zone: "UTC", Rows: 10})
			must(t, err)
			if got := answer.Rows[0][0]; got != want {
				t.Errorf("a report about %s says %v, want %v", about.figure, got, want)
			}
		}
	}

	deliverEvents(t, client)
	sent.AssertSentTimes[mails.Alert](1)
	sent.AssertSent(func(_ mails.Alert, e *mail.Email) bool { return e.HasTo(here.Email) })
}

func TestStaffAreLimitedToStores(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	second, _ := secondStore(t, client)
	owner := signIn(client, models.RoleOwner).WithoutRedirects()

	form := obj{"name": "Robin", "email": "robin@example.com", "role": models.RoleManager, "password": strongPassword, "store_ids": []int64{}}
	owner.PostJSON("/admin/staff", form).AssertInvalid("store_ids")
	form["store_ids"] = []int64{999}
	owner.PostJSON("/admin/staff", form).AssertInvalid("store_ids")
	form["store_ids"] = []int64{second.ID, 999}
	owner.PostJSON("/admin/staff", form).AssertFound()

	robin := staffByEmail(t, client, "robin@example.com")
	if robin.StoreIDs == nil || !slices.Equal(robin.StoreIDs.V, []int64{second.ID}) {
		t.Fatalf("Robin works on %v", robin.StoreIDs)
	}

	// Without their only store, Robin would see nothing at all...
	if stores.Delete(ctx, second) == nil {
		t.Error("the store of someone who only works there was deleted")
	}

	// Owners work on every store...
	form["role"] = models.RoleOwner
	owner.PutJSON("/admin/staff/"+text(robin.ID), form).AssertFound()
	if robin = staffByEmail(t, client, "robin@example.com"); robin.StoreIDs != nil {
		t.Errorf("an owner only works on %v", robin.StoreIDs.V)
	}
}

func TestProductsKeepTheStoresThatSomeoneDoesNotSee(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	second, there := secondStore(t, client)
	shirt := sell(t, ctx, "Shirt", 1000, 5)
	offerIn(t, ctx, shirt, models.FirstStore, second.ID)

	games := models.Collection{StoreID: models.FirstStore, Handle: "games", Title: "Games", Sort: models.SortNewest}
	must(t, model.Create(ctx, &games))
	_, err := db.Exec(ctx, "insert into collection_product (collection_id, product_id) values (?, ?)", games.ID, shirt.ProductID)
	must(t, err)

	user := limitedTo(client, models.RoleManager, second.ID)
	staff := client.NewBrowser().ActingAs(&user).WithoutRedirects()
	path := "/admin/products/" + text(shirt.ProductID)

	input := staff.Get(path).AssertOK().AssertProp("collections", []any{}).Prop[obj]("product")
	input["store_ids"], input["collection_ids"] = []int64{second.ID}, []int64{}
	staff.PutJSON(path, input).AssertFound()

	for _, about := range []string{"product_store where product_id = ? and store_id = 1", "collection_product where product_id = ?"} {
		if left, err := db.SelectOne[int64](there, "select count(*) from "+about, shirt.ProductID); err != nil || left != 1 {
			t.Errorf("%s: %d, %v", about, left, err)
		}
	}
}

// shared are the records that every store has in common, or that have rules of
// their own for who may see them.
var shared = []string{
	"/products/{product}", "/videos/{video}", "/inventory/{variant}", "/singles/{single}", "/reviews/{review}", "/customers/{customer}",
	"/subscription-plans/{subscription_plan}", "/wholesale/accounts/{company}", "/wholesale/price-lists/{price_list}", "/rewards/customers/{customer}",
	"/consignors/{customer}", "/guides/{repair_guide}", "/parts/{part}", "/parts/orders/{part_order}", "/suppliers/{supplier}",
	"/print-files/library/{file}", "/print-files/{print_file}", "/marketing/social/products/{product}", "/marketing/templates/{template}",
	"/settings/locations/{location}", "/settings/boxes/{box}", "/settings/tax-rates/{tax_rate}", "/reports/{report}", "/dashboards/{dashboard}", "/report-emails/{email}",
	"/choose-password/{token}", "/first-account/{token}", "/setup/{step}", "/assistants/{connection}",
	// Only for people who work on every store...
	"/sync/", "/modules/", "/stores/", "/staff/", "/integrations/", "/backups/",
}

func TestEveryRecordOfAStoreIsKeptToIt(t *testing.T) {
	client := tests.New(t)

	var routes []struct{ URI string }
	must(t, json.Unmarshal([]byte(client.Command("route:list --json").AssertSuccessful().Stdout), &routes))

	guarded := 0
	for _, route := range routes {
		uri, admin := strings.CutPrefix(route.URI, "/admin")
		if !admin || !regexp.MustCompile(`\{\w+\}`).MatchString(uri) {
			continue
		}

		query, _ := policies.OwnerOf(route.URI)
		if query == "" {
			if !slices.ContainsFunc(shared, func(start string) bool { return strings.HasPrefix(uri, start) }) {
				t.Errorf("%s: say in policies.owned which store the record belongs to, or list it here as shared", uri)
			}

			continue
		}

		if _, err := db.Select[int64](client.Context(), query, 1); err != nil {
			t.Errorf("%s: %v", uri, err)
		}
		guarded++
	}

	if guarded < 80 {
		t.Fatalf("only %d addresses are guarded", guarded)
	}
}

func TestDeskWorkStaysInItsStore(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	second, _ := secondStore(t, client)
	for _, id := range []string{"singles", "repairs", "trade_ins", "consignment", "subscriptions", "wholesale"} {
		enable(t, ctx, id, nil)
	}

	lot := models.Lot{StoreID: models.FirstStore, Name: "Box", Status: models.LotOpen}
	must(t, model.Create(ctx, &lot))
	sam := person(t, ctx, "sam@example.com")
	owner := signIn(client, models.RoleOwner).WithoutRedirects()
	owner.PostJSON("/admin/repairs", ticket(t, ctx, sam.ID)).AssertFound()
	repair := theRepair(t, ctx)
	must(t, model.Update(ctx, &repair, db.Values{"findings": "The laser was dirty.", "updated_at": date.Now(ctx)}))

	user := limitedTo(client, models.RoleManager, second.ID)
	staff := client.NewBrowser().ActingAs(&user).WithoutRedirects()
	staff.Get("/admin/singles/lots").AssertOK().AssertProp("lots.total", 0)
	staff.Get("/admin/singles/lots/" + text(lot.ID)).AssertNotFound()
	staff.Get("/admin/singles/create?lot=" + text(lot.ID)).AssertForbidden()
	staff.Get("/admin/orders/create?lot=" + text(lot.ID)).AssertForbidden()
	staff.Get("/admin/repairs").AssertOK().AssertProp("repairs.total", 0)
	staff.Get("/admin/repairs/" + text(repair.ID)).AssertNotFound()
	for _, page := range []string{"trade-ins", "consignments", "consignors", "subscriptions", "wholesale", "wholesale/applications", "import", "products", "discounts", "website", "marketing", "settings", "account"} {
		staff.Get("/admin/" + page).AssertOK()
	}
}
