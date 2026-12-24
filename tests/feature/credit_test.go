package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// creditCart makes a cart of 25 dollars with delivery, for a customer who has
// some store credit.
func creditCart(t *testing.T, client *laraveltest.Client, amount int64) (models.Customer, models.Variant, string) {
	t.Helper()

	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 500)
	shirt := sell(t, ctx, "Shirt", 1000, 5)
	sam := person(t, ctx, "sam@example.com")
	must(t, credit.Add(ctx, credit.Entry{CustomerID: sam.ID, Amount: amount, Kind: models.CreditAdjusted, Key: "start"}))

	token := newCart(t, client, shirt.ID, 2)
	cart, err := model.Query[models.Cart]().WhereEq("token", token).First(ctx)
	must(t, err)
	must(t, checkout.SetCustomer(ctx, cart, &sam.ID))

	return sam, shirt, token
}

func creditForm(used int64) obj {
	form := checkoutForm(2500)
	form["use_store_credit"], form["expected_credit"] = true, used

	return form
}

func TestStoreCreditPaysPartOfAnOrder(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sam, shirt, token := creditCart(t, client, 1000)

	client.PostJSON(api+"/carts/"+token+"/quote", obj{"address": obj{"country": "US"}, "use_store_credit": true}).
		AssertJSONPath("store_credit_available", 1000).AssertJSONPath("store_credit", 1000).AssertJSONPath("total", 2500).AssertJSONPath("amount_due", 1500)
	client.PostJSON("/checkout/"+token, creditForm(900)).AssertInvalid("cart")

	// Someone who goes back and pays again gets their credit back in between...
	client.WithoutRedirects().PostJSON("/checkout/"+token, creditForm(1000))
	if got := balance(t, ctx, sam.ID); got != 0 {
		t.Fatalf("balance is %d", got)
	}
	client.Get("/checkout/"+token).AssertProp("quote.store_credit_available", 1000)
	page := client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+token, creditForm(1000)).Header.Get("X-Inertia-Location")
	pay(client, strings.TrimPrefix(page, "http://localhost:8000"), "yes")
	client.Get("/checkout/orders/"+onlyOrder(t, ctx).Token).AssertOK().AssertProp("order.store_credit", 1000)

	order := onlyOrder(t, ctx)
	if order.PaymentStatus != models.PaymentPaid || order.Total != 2500 || order.Attention != "" || balance(t, ctx, sam.ID) != 0 {
		t.Fatalf("order: %+v", order)
	}

	// The card gets its 15 dollars back before store credit gets anything...
	manager := signIn(client, models.RoleManager)
	path := "/admin/orders/" + text(order.ID)
	refund := obj{"key": "click", "amount": 1800, "restock": obj{text(order.Items[0].ID): 1}}
	manager.WithoutRedirects().PostJSON(path+"/refunds", refund).AssertFound()
	manager.WithoutRedirects().PostJSON(path+"/refunds", refund).AssertFound()
	client.AssertDatabaseHas("refunds", db.Values{"amount": 1500, "as_credit": false, "status": "succeeded"})
	client.AssertDatabaseHas("refunds", db.Values{"amount": 300, "as_credit": true, "status": "succeeded"})
	client.AssertDatabaseCount("refunds", 2)
	if got := balance(t, ctx, sam.ID); got != 300 {
		t.Fatalf("balance is %d", got)
	}
	if onHand, committed := level(t, ctx, shirt.ID); onHand != 5 || committed != 1 {
		t.Fatalf("%d on hand, %d committed", onHand, committed)
	}

	manager.PostJSON(path+"/refunds", obj{"amount": 701}).AssertInvalidMessage("amount", "You can refund up to 7.00 USD.")
	manager.WithoutRedirects().PostJSON(path+"/cancel", obj{}).AssertFound()
	if got := onlyOrder(t, ctx); got.Status != models.OrderCanceled || got.PaymentStatus != models.PaymentRefunded || balance(t, ctx, sam.ID) != 1000 {
		t.Fatalf("order: %+v", got)
	}
}

func TestStoreCreditPaysAWholeOrder(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sam, _, token := creditCart(t, client, 9000)

	form := creditForm(2500)
	form["provider"] = ""
	client.WithoutRedirects().PostJSON("/checkout/"+token, form)

	order := onlyOrder(t, ctx)
	if order.PaymentStatus != models.PaymentPaid || balance(t, ctx, sam.ID) != 6500 {
		t.Fatalf("order: %+v", order)
	}

	signIn(client, models.RoleManager).WithoutRedirects().PostJSON("/admin/orders/"+text(order.ID)+"/cancel", obj{}).AssertFound()
	if got := onlyOrder(t, ctx); got.Status != models.OrderCanceled || balance(t, ctx, sam.ID) != 9000 {
		t.Fatalf("order: %+v", got)
	}
}

func TestAnUnpaidOrderGivesStoreCreditBack(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sam, _, token := creditCart(t, client, 1000)

	client.WithoutRedirects().PostJSON("/checkout/"+token, creditForm(1000))
	_, err := checkout.CancelPending(ctx, onlyOrder(t, ctx))
	must(t, err)
	if got := balance(t, ctx, sam.ID); got != 1000 {
		t.Fatalf("balance is %d", got)
	}
}

func TestOnlySignedInShoppersUseStoreCredit(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sam, shirt, _ := creditCart(t, client, 1000)
	token := newCart(t, client, shirt.ID, 2)

	form := creditForm(1000)
	form["email"] = *sam.Email
	client.PostJSON("/checkout/"+token, form).AssertInvalid("cart")
	if got := balance(t, ctx, sam.ID); got != 1000 {
		t.Fatalf("balance is %d", got)
	}

	customer(t, client, *sam.Email).GetJSON(api+"/account").AssertJSONPath("store_credit", 1000).AssertJSONPath("currency", "USD")
}

func TestStaffChangeStoreCreditAndRefundToIt(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, _ := paidOrder(t, client, 5, 2)
	manager := signIn(client, models.RoleManager)
	path := "/admin/customers/" + text(*order.CustomerID)

	manager.WithoutRedirects().PostJSON("/admin/orders/"+text(order.ID)+"/refunds", obj{"amount": 2500, "as_credit": true}).AssertFound()
	if got := onlyOrder(t, ctx); got.PaymentStatus != models.PaymentRefunded || balance(t, ctx, *order.CustomerID) != 2500 {
		t.Fatalf("order: %+v", got)
	}

	signIn(client, models.RoleFulfillment).PostJSON(path+"/credit", obj{}).AssertForbidden()
	manager.PostJSON(path+"/credit", obj{"key": "a", "kind": "used", "amount": -2501, "note": "Sale 12"}).AssertInvalid("amount")
	manager.PostJSON(path+"/credit", obj{"key": "a", "kind": "used", "amount": 100, "note": "Sale 12"}).AssertInvalid("amount")
	manager.PostJSON(path+"/credit", obj{"key": "a", "kind": "used", "amount": -100}).AssertInvalid("note")
	for range 2 {
		manager.WithoutRedirects().PostJSON(path+"/credit", obj{"key": "a", "kind": "used", "amount": -500, "note": "Sale 12"}).AssertFound()
	}
	manager.Get(path).AssertProp("customer.store_credit", 2000).AssertProp("credit.0.note", "Sale 12")
}

func TestImportingStoreCreditTwiceAddsItOnce(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sam := person(t, ctx, "sam@example.com")
	file := `Name,Email,Phone,Balance
Sam Reed,SAM@example.com,,"$1,012.50"
Pat Lee,,+1 (260) 555-0199,8
Kim Vale,,,3.25
Lou Ray,lou@example.com,,-4
,,,5
Someone Else,,2605550100,6
Sam Reed,,260-555-0100,7
Jo,jo@example.com,,lots
`

	for range 2 {
		_, err := importer.Run(ctx, importer.Credit, "notes.csv", strings.NewReader(file))
		must(t, err)
	}

	if got := balance(t, ctx, sam.ID); got != 101250 {
		t.Fatalf("balance is %d", got)
	}
	client.AssertDatabaseCount("customers", 3)
	client.AssertDatabaseCount("credit_entries", 3)
	client.AssertDatabaseHas("customers", db.Values{"first_name": "Pat", "store_credit": 800})
	client.AssertDatabaseHas("imports", db.Values{"id": 1, "created": 3, "skipped": 5})
	client.AssertDatabaseHas("imports", db.Values{"id": 2, "created": 0, "skipped": 8})

	// Someone who had no email address keeps their credit when they get one...
	again, err := importer.Run(ctx, importer.Credit, "notes.csv", strings.NewReader("Name,Email,Phone,Balance\nPat Lee,pat@example.com,2605550199,9\n"))
	must(t, err)
	client.AssertDatabaseHas("customers", db.Values{"email": "pat@example.com", "store_credit": 800})
	if len(again.Problems.V) != 1 {
		t.Fatalf("problems: %v", again.Problems.V)
	}
}
