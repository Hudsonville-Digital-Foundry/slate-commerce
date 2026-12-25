package feature_test

import (
	"context"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/accounts"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const api = "/api/storefront"

// askForCode starts to sign in, and returns the token and the emailed code.
func askForCode(t testing.TB, client *laraveltest.Client, sent *mailtest.Fake, email string) (token, code string) {
	t.Helper()
	token = client.PostJSON(api+"/account/sign-ins", obj{"email": email}).AssertCreated().JSON[obj]()["token"].(string)

	sent.AssertSent(func(m mails.SignIn, _ *mail.Email) bool { code = m.Code; return true })

	return token, code
}

// customer signs someone in and returns a client that sends their session.
func customer(t testing.TB, client *laraveltest.Client, email string) *laraveltest.Client {
	t.Helper()
	token, code, err := accounts.StartSignIn(client.Context(), email)
	must(t, err)
	session, _, err := accounts.FinishSignIn(client.Context(), token, code)
	must(t, err)

	return client.WithHeader("Authorization", "Bearer "+session)
}

func customerByEmail(t testing.TB, ctx context.Context, email string) models.Customer {
	t.Helper()
	found, err := model.Query[models.Customer]().With("addresses").WhereEq("email", email).First(ctx)
	must(t, err)

	return found
}

func TestSomeoneSignsInWithACode(t *testing.T) {
	client := tests.New(t)
	sent := mailtest.New(client)
	token, code := askForCode(t, client, sent, "Robin@Example.com")

	client.PostJSON(api+"/account/sessions", obj{"token": token, "code": "nope"}).AssertInvalid("code")
	client.PostJSON(api+"/account/sessions", obj{"token": "another", "code": code}).AssertInvalid("code")

	// Codes are easier to read in two parts...
	session := client.PostJSON(api+"/account/sessions", obj{"token": token, "code": code[:3] + " " + code[3:]}).AssertCreated().
		AssertJSONPath("account.email", "robin@example.com").JSON[obj]()["token"].(string)
	client.PostJSON(api+"/account/sessions", obj{"token": token, "code": code}).AssertInvalid("code")

	robin := client.WithHeader("Authorization", "Bearer "+session)
	robin.GetJSON(api+"/account").AssertOK().AssertJSONPath("email", "robin@example.com").AssertHeader("Cache-Control", "private, no-store")
	if customerByEmail(t, client.Context(), "robin@example.com").SignedInAt == nil {
		t.Fatal("nothing says that Robin signed in")
	}

	robin.DeleteJSON(api + "/account/sessions").AssertNoContent()
	robin.GetJSON(api + "/account").AssertStatus(401)
	client.GetJSON(api + "/account").AssertStatus(401)
}

func TestCodesCannotBeGuessed(t *testing.T) {
	client := tests.New(t)
	sent := mailtest.New(client)
	token, code := askForCode(t, client, sent, "robin@example.com")

	for range 5 {
		client.PostJSON(api+"/account/sessions", obj{"token": token, "code": "x"}).AssertInvalid("code")
	}
	client.PostJSON(api+"/account/sessions", obj{"token": token, "code": code}).AssertInvalid("code")

	for range 5 {
		client.PostJSON(api+"/account/sign-ins", obj{"email": "robin@example.com"}).AssertCreated()
	}
	client.PostJSON(api+"/account/sign-ins", obj{"email": "ROBIN@example.com"}).AssertInvalid("email")
	client.PostJSON(api+"/account/sign-ins", obj{"email": "someone@example.com"}).AssertCreated()
}

func TestCodesAndSessionsEnd(t *testing.T) {
	client := tests.New(t)
	token, code := askForCode(t, client, mailtest.New(client), "robin@example.com")
	client.Travel(16 * time.Minute)
	client.PostJSON(api+"/account/sessions", obj{"token": token, "code": code}).AssertInvalid("code")

	robin := customer(t, client, "robin@example.com")
	client.Travel(80 * 24 * time.Hour)
	robin.GetJSON(api + "/account").AssertOK()
	client.Travel(80 * 24 * time.Hour)
	robin.GetJSON(api + "/account").AssertOK()
	client.Travel(91 * 24 * time.Hour)
	robin.GetJSON(api + "/account").AssertStatus(401)

	must(t, client.Tick("prune"))
	client.AssertDatabaseCount("customer_sessions", 0)
	client.AssertDatabaseCount("customer_sign_ins", 0)
}

func TestCustomersChooseMarketingEmailsInTheirAccount(t *testing.T) {
	client := tests.New(t)
	robin := customer(t, client, "robin@example.com")
	profile := obj{"first_name": "Robin", "last_name": "Vale", "accepts_marketing": false}

	robin.PutJSON(api+"/account", profile).AssertOK().AssertJSONPath("accepts_marketing", false)
	client.AssertDatabaseCount("marketing_consents", 0)
	client.AssertDatabaseCount("email_suppressions", 0)

	profile["accepts_marketing"] = true
	robin.PutJSON(api+"/account", profile).AssertOK().AssertJSONPath("accepts_marketing", true)
	robin.PutJSON(api+"/account", profile).AssertOK()
	client.AssertDatabaseCount("marketing_consents", 1)
	client.AssertDatabaseHas("marketing_consents", db.Values{"email": "robin@example.com", "source": "account", "granted": true})

	// The link in an email counts here too...
	must(t, marketing.Unsubscribe(client.Context(), "robin@example.com", marketing.SourceEmail))
	robin.GetJSON(api+"/account").AssertOK().AssertJSONPath("accepts_marketing", false)
	robin.PutJSON(api+"/account", profile).AssertOK().AssertJSONPath("accepts_marketing", true)
	client.AssertDatabaseCount("email_suppressions", 0)

	profile["accepts_marketing"] = false
	robin.PutJSON(api+"/account", profile).AssertOK().AssertJSONPath("accepts_marketing", false)
	client.AssertDatabaseHas("email_suppressions", db.Values{"email": "robin@example.com"})
}

func TestCustomersChangeTheirProfileAndAddresses(t *testing.T) {
	client := tests.New(t)
	robin, other := customer(t, client, "robin@example.com"), customer(t, client, "other@example.com")

	robin.PutJSON(api+"/account", obj{"first_name": " Robin ", "last_name": "Vale", "accepts_marketing": true, "email": "x@example.com"}).AssertOK().
		AssertJSONPath("first_name", "Robin").AssertJSONPath("accepts_marketing", true).AssertJSONPath("email", "robin@example.com")

	home := checkoutForm(0)["address"].(obj)
	work := obj{"first_name": "Robin", "last_name": "Vale", "address1": "2 Work Rd", "city": "Holland", "region": "mi", "country": "us"}
	robin.PostJSON(api+"/account/addresses", obj{"first_name": "Robin"}).AssertInvalid("address1", "last_name", "city", "country")
	robin.PostJSON(api+"/account/addresses", home).AssertOK().AssertJSONPath("addresses.0.is_default", true)

	robin.PostJSON(api+"/account/addresses", work).AssertOK().AssertJSONPath("addresses.1.region", "MI").AssertJSONPath("addresses.1.is_default", false)

	book := customerByEmail(t, client.Context(), "robin@example.com").Addresses
	first, second := api+"/account/addresses/"+text(book[0].ID), api+"/account/addresses/"+text(book[1].ID)
	work["is_default"], work["city"] = true, "Zeeland"

	other.PutJSON(second, work).AssertNotFound()
	other.DeleteJSON(second).AssertNotFound()
	robin.PutJSON(second, work).AssertOK().AssertJSONPath("addresses.0.city", "Zeeland").AssertJSONPath("addresses.1.is_default", false)
	robin.DeleteJSON(second).AssertOK().AssertJSONPath("addresses.0.is_default", true).AssertJSONCount("addresses", 1)
	robin.DeleteJSON(first).AssertOK().AssertJSONCount("addresses", 0)
}

func TestCustomersSeeTheirOrders(t *testing.T) {
	client := tests.New(t)
	order, shirt := paidOrder(t, client, 5, 2)

	// This one was never paid...
	client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON("/checkout/"+newCart(t, client, shirt.ID, 1), checkoutForm(1500)).AssertStatus(409)

	robin := customer(t, client, order.Email)
	robin.GetJSON(api+"/account/orders").AssertOK().AssertJSONCount("data", 1).AssertJSONPath("data.0.number", order.Number).
		AssertJSONPath("data.0.url", "http://localhost:8000/checkout/orders/"+order.Token).AssertJSONPath("data.0.items.0.quantity", 2)
	customer(t, client, "other@example.com").GetJSON(api+"/account/orders").AssertJSONCount("data", 0)
	client.GetJSON(api + "/account/orders").AssertStatus(401)
}

func TestTheCheckoutKnowsWhoIsSignedIn(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	shirt := sell(t, ctx, "Shirt", 2500, 5)
	robin := customer(t, client, "robin@example.com")

	cart := newCart(t, client, shirt.ID, 1)
	client.Get("/checkout/"+cart).AssertProp("customer", nil)
	client.PutJSON(api+"/carts/"+cart+"/customer", obj{}).AssertStatus(401)
	robin.PutJSON(api+"/carts/"+cart+"/customer", obj{}).AssertOK()
	client.Get("/checkout/"+cart).AssertProp("customer.email", "robin@example.com")

	// The order stays Robin's when the receipt goes somewhere else...
	place(t, client, cart, 2500)
	order, account := onlyOrder(t, ctx), customerByEmail(t, ctx, "robin@example.com")
	if order.Email != "shopper@example.com" || *order.CustomerID != account.ID || len(account.Addresses) != 1 || account.FirstName != "Robin" {
		t.Fatalf("order: %+v, account: %+v", order, account)
	}

	// A cart that starts after signing in is theirs right away, until they sign out...
	next := newCart(t, robin, shirt.ID, 1)
	client.Get("/checkout/"+next).AssertProp("customer.addresses.0.address1", "1 Main St")
	client.DeleteJSON(api + "/carts/" + next + "/customer").AssertOK()
	client.Get("/checkout/"+next).AssertProp("customer", nil)

	// The store doesn't deliver to this country, so the address can't be chosen...
	must(t, model.Create(ctx, &models.ShippingRate{Name: "Canada", Active: true, Countries: db.NewJSON([]string{"CA"})}))
	_, err := model.Query[models.ShippingRate]().WhereEq("name", "Standard").Delete(ctx)
	must(t, err)
	client.Get("/checkout/"+newCart(t, robin, shirt.ID, 1)).AssertProp("customer.addresses", []any{})
}
