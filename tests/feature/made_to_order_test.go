package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/prints"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// makes adds something with leftovers in stock that is printed after that, one
// at a time.
func makes(t testing.TB, client *laraveltest.Client, title string, stock int64) models.Variant {
	t.Helper()
	ctx := client.Context()

	kit := sell(t, ctx, title, 1000, stock)
	must(t, resave(t, ctx, kit, func(p *catalog.Product) { p.Variants[0].MadeToOrder = new(true) }))
	must(t, prints.Choose(ctx, 0, prints.Choice{VariantID: kit.ID, FileID: 1, Makes: 1, Needs: 1}))

	return kit
}

func inShop(t testing.TB, client *laraveltest.Client, handle string) obj {
	t.Helper()

	return client.GetJSON("/api/storefront/products/" + handle).AssertOK().JSON[obj]()["variants"].([]any)[0].(obj)
}

func TestLeftoversAreSoldBeforeMoreIsPrinted(t *testing.T) {
	for name, c := range map[string]struct{ stock, quantity, held, made int64 }{
		"all in stock": {5, 2, 2, 0},
		"some of it":   {1, 3, 1, 2},
		"none of it":   {0, 2, 0, 2},
	} {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t)
			ctx := client.Context()
			newBambuddy(t, client)
			kit := makes(t, client, "Boxcar", c.stock)

			order := buy(t, client, kit.ID, c.quantity)
			wantLevel(t, ctx, kit.ID, c.stock, c.held)
			if made := order.Items[0].MadeQuantity; made != c.made {
				t.Fatalf("%d are made to order, not %d", made, c.made)
			}

			var printing int64
			for _, job := range jobsOf(t, client) {
				printing += job.Prints
			}
			if printing != c.made {
				t.Fatalf("%d prints for %d", printing, c.made)
			}

			manager := signIn(client, models.RoleManager)
			manager.Get("/admin/orders/"+text(order.ID)).AssertProp("prints.printable", false)

			_, err := orders.Fulfill(ctx, order.ID, orders.Shipment{}, nil)
			must(t, err)
			wantLevel(t, ctx, kit.ID, c.stock-c.held, 0)
		})
	}
}

func TestShoppersKnowWhatIsMadeToOrder(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	newBambuddy(t, client)
	makes(t, client, "Ready", 2)
	made := makes(t, client, "Later", 0)
	sell(t, ctx, "Gone", 1000, 0)
	signIn(client, models.RoleManager).WithoutRedirects().
		PutJSON("/admin/website/settings", obj{"product_path": "/products/{handle}", "stock_counts": "always", "low_stock": 3}).AssertFound()

	for handle, want := range map[string]obj{
		"ready": {"available": true, "availability": "in_stock", "made_to_order": true, "units_left": 2.0},
		"later": {"available": true, "availability": "made_to_order", "made_to_order": true, "units_left": nil},
		"gone":  {"available": false, "availability": "sold_out", "made_to_order": false, "units_left": 0.0},
	} {
		got := inShop(t, client, handle)
		for field, value := range want {
			if got[field] != value {
				t.Errorf("%s: %s is %v, not %v", handle, field, got[field], value)
			}
		}
	}

	cart := newCart(t, client, made.ID, 2)
	line := client.GetJSON("/api/storefront/carts/" + cart).AssertOK().JSON[obj]()["lines"].([]any)[0].(obj)
	if line["made_quantity"] != 2.0 {
		t.Fatalf("the cart says %v", line)
	}
}

func TestAnUnpaidOrderGivesLeftoversBack(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	newBambuddy(t, client)
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	kit := makes(t, client, "Boxcar", 1)

	page := place(t, client, newCart(t, client, kit.ID, 1), 1000)
	wantLevel(t, ctx, kit.ID, 1, 1)
	if got := inShop(t, client, "boxcar")["availability"]; got != "made_to_order" {
		t.Fatalf("someone else holds the last one, but it is %v", got)
	}

	pay(client, page, "no")
	deliver(t, client)
	client.GetJSON("/checkout/orders/" + onlyOrder(t, ctx).Token)
	if jobs := jobsOf(t, client); len(jobs) != 0 {
		t.Fatalf("jobs: %+v", jobs)
	}
}

func TestACanceledOrderReturnsLeftoversAndStopsThePrints(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	newBambuddy(t, client)
	kit := makes(t, client, "Boxcar", 1)
	order := buy(t, client, kit.ID, 3)

	_, err := orders.Cancel(ctx, order.ID, nil)
	must(t, err)
	deliver(t, client)
	wantLevel(t, ctx, kit.ID, 1, 0)
	onlyJob(t, client, models.PrintCanceling)
}

func TestWhatWasMadeToOrderComesBackAsStock(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	newBambuddy(t, client)
	kit := makes(t, client, "Boxcar", 0)
	order := buy(t, client, kit.ID, 2)
	_, err := orders.Fulfill(ctx, order.ID, orders.Shipment{}, nil)
	must(t, err)

	// The order knows that it was made, whatever staff choose for the next ones...
	must(t, resave(t, ctx, kit, func(p *catalog.Product) { p.Variants[0].MadeToOrder = new(false) }))

	signIn(client, models.RoleManager).WithoutRedirects().
		PostJSON("/admin/orders/"+text(order.ID)+"/refunds", obj{"amount": 1000, "restock": obj{text(order.Items[0].ID): 1}}).AssertFound()
	wantLevel(t, ctx, kit.ID, 1, 0)
	if got := inShop(t, client, "boxcar")["availability"]; got != "in_stock" {
		t.Fatalf("it is %v", got)
	}
}

func TestStockThatIsAddedLaterKeepsWaitingPrints(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	newBambuddy(t, client)
	kit := makes(t, client, "Boxcar", 0)
	order := buy(t, client, kit.ID, 1)

	// Counting it strictly from now on doesn't forget what was promised...
	must(t, resave(t, ctx, kit, func(p *catalog.Product) { p.Variants[0].MadeToOrder = new(false) }))
	must(t, prints.Stop(ctx, onlyJob(t, client, models.PrintWaiting)))
	must(t, prints.Plan(ctx, order.ID))
	if jobs := jobsOf(t, client); len(jobs) != 1 || jobs[0].Prints != 1 {
		t.Fatalf("jobs: %+v", jobs)
	}
}

func TestABundleUsesLeftoversAndPrintsTheRest(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	newBambuddy(t, client)
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	kit, paint := makes(t, client, "Boxcar", 1), sell(t, ctx, "Paint", 500, 3)
	set := bundleOf(t, ctx, "Starter set", 2000, in(kit, 1), in(paint, 1))
	pair := bundleOf(t, ctx, "Pair", 1800, in(kit, 2))

	if set.MadeToOrder || !pair.MadeToOrder {
		t.Fatalf("the paint runs out and the kits don't: %+v, %+v", set, pair)
	}
	if left := available(t, ctx, set); left != 3 {
		t.Fatalf("%d sets for sale", left)
	}
	if got := inShop(t, client, "starter-set"); got["availability"] != "in_stock" || got["made_to_order"] != true {
		t.Fatalf("the shop says %v", got)
	}
	if got := inShop(t, client, "pair"); got["availability"] != "made_to_order" {
		t.Fatalf("the shop says %v", got)
	}

	order := buyBundle(t, client, set, 3, 6000)
	wantLevel(t, ctx, kit.ID, 1, 1)
	wantLevel(t, ctx, paint.ID, 3, 3)
	must(t, prints.Plan(ctx, order.ID))
	if jobs := jobsOf(t, client); len(jobs) != 1 || jobs[0].Prints != 2 || onlyOrder(t, ctx).Items[0].MadeQuantity != 2 {
		t.Fatalf("jobs: %+v", jobs)
	}
	if got := inShop(t, client, "starter-set"); got["availability"] != "sold_out" {
		t.Fatalf("the shop says %v", got)
	}
}

func TestLeftoversInTwoPlacesDontCompleteABundle(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	newBambuddy(t, client)
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	boxcar, caboose, paint := makes(t, client, "Boxcar", 1), makes(t, client, "Caboose", 0), sell(t, ctx, "Paint", 500, 1)
	attic := models.Location{Name: "Attic", SellsOnline: true, Position: 1}
	must(t, model.Create(ctx, &attic))
	for _, v := range []models.Variant{caboose, paint} {
		must(t, inventory.SetOnHand(ctx, 1, inventory.Movement{VariantID: v.ID, LocationID: attic.ID, Key: fmt.Sprintf("attic:%d", v.ID)}))
	}

	set := bundleOf(t, ctx, "Train", 2000, in(boxcar, 1), in(caboose, 1), in(paint, 1))
	order := buyBundle(t, client, set, 2, 4000)
	if made := order.Items[0].MadeQuantity; made != 2 {
		t.Fatalf("%d of the 2 trains wait for a print", made)
	}
}

func TestLinesShareLeftovers(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	newBambuddy(t, client)
	kit := makes(t, client, "Boxcar", 3)
	pair := bundleOf(t, ctx, "Pair", 1800, in(kit, 2))

	cart := newCart(t, client, kit.ID, 2)
	client.PostJSON("/api/storefront/carts/"+cart+"/items", obj{"variant_id": pair.ID, "quantity": 1}).AssertOK()
	quote := client.GetJSON("/api/storefront/carts/" + cart).AssertOK().JSON[obj]()

	made := map[any]any{}
	for _, line := range quote["lines"].([]any) {
		made[line.(obj)["title"]] = line.(obj)["made_quantity"]
	}
	if made["Pair"] != 0.0 || made["Boxcar"] != 1.0 || len(quote["problems"].([]any)) != 0 {
		t.Fatalf("made %v, problems %v", made, quote["problems"])
	}
}

func TestOnlyWhatIsCountedIsMadeToOrder(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	kit := sell(t, ctx, "Boxcar", 1000, 0)

	is := func(want bool, change func(*catalog.Variant)) {
		t.Helper()
		must(t, resave(t, ctx, kit, func(p *catalog.Product) { change(&p.Variants[0]) }))
		found, err := model.Find[models.Variant](ctx, kit.ID)
		must(t, err)
		if found.MadeToOrder != want {
			t.Fatalf("made to order is %v", found.MadeToOrder)
		}
	}

	is(true, func(v *catalog.Variant) { v.MadeToOrder = new(true) })
	is(true, func(v *catalog.Variant) { v.MadeToOrder = nil })
	is(false, func(v *catalog.Variant) { v.OneOfAKind = new(true) })
	is(false, func(v *catalog.Variant) { v.OneOfAKind, v.MadeToOrder, v.TrackInventory = new(false), new(true), false })
}

func TestTheEmailSaysWhatIsMadeToOrder(t *testing.T) {
	for want, i := range map[string]models.OrderItem{
		"":                            {Quantity: 2},
		"Made to order":               {Quantity: 2, MadeQuantity: 2},
		"1 in stock, 2 made to order": {Quantity: 3, MadeQuantity: 2},
	} {
		if got := i.MadeNote(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestTheConfirmationSaysWhatIsMadeToOrder(t *testing.T) {
	client := tests.New(t)
	sent := mailtest.New(client)
	newBambuddy(t, client)
	kit := makes(t, client, "Boxcar", 1)
	buy(t, client, kit.ID, 3)
	deliverEvents(t, client)

	sent.AssertSent(func(_ mails.Order, e *mail.Email) bool {
		has(t, e.HTML, "1 in stock, 2 made to order")
		has(t, e.Text, "1 in stock, 2 made to order")

		return true
	})
}
