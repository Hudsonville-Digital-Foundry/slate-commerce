package feature_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/wholesale"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const applications = "/admin/wholesale/applications"

func takeApplications(t testing.TB, ctx context.Context, values db.Values) {
	t.Helper()
	enable(t, ctx, "wholesale", nil)
	settings, err := wholesale.LoadSettings(ctx)
	must(t, err)
	values["takes_applications"] = true
	must(t, model.Update(ctx, &settings, values))
}

func applicationOf(email string) obj {
	return obj{
		"name": "Corner Shop", "email": email, "address": checkoutForm(0)["address"], "website": "corner.example.com",
		"tax_certificate": "MI-1", "message": "Two cases a week.",
	}
}

func apply(t testing.TB, client *laraveltest.Client, email string) models.CompanyApplication {
	t.Helper()
	client.PostJSON(api+"/wholesale-applications", applicationOf(email)).AssertNoContent()
	found, err := model.Query[models.CompanyApplication]().OrderByDesc("id").First(client.Context())
	must(t, err)

	return found
}

func TestAnApprovedBusinessOrdersAtItsOwnPrices(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	cola := sell(t, ctx, "Cola", 300, 100)
	list := priceList(t, ctx, models.PriceList{Name: "Wholesale", PercentOff: 5000})

	client.GetJSON(api+"/store").AssertJSONPath("wholesale_text", nil)
	client.PostJSON(api+"/wholesale-applications", applicationOf("shop@example.com")).AssertNotFound()

	takeApplications(t, ctx, db.Values{"introduction": "Sell our sodas.", "notify_email": "sales@example.com", "price_list_id": list.ID})
	client.GetJSON(api+"/store").AssertJSONPath("wholesale_text", "Sell our sodas.")
	client.PostJSON(api+"/wholesale-applications", obj{"email": "shop@example.com"}).AssertInvalid("name", "address.address1")

	application := apply(t, client, "Shop@example.com")
	must(t, client.Tick("deliver-events"))
	sent.AssertSent(func(m mails.Application, e *mail.Email) bool {
		return e.HasTo("sales@example.com") && e.ReplyTo[0].Email == "shop@example.com" && strings.Contains(e.HTML, "Two cases a week.")
	})

	// Applying gives nobody an account...
	customer(t, client, "shop@example.com").GetJSON(api+"/account").AssertJSONPath("company", nil)

	manager := signIn(client, models.RoleManager).WithoutRedirects()
	manager.Get("/admin").AssertProp("summary.applications", 1)
	path := applications + "/" + text(application.ID)
	manager.Get(path).AssertOK().AssertProp("application.message", "Two cases a week.").AssertProp("price_list_id", list.ID)
	approval := obj{"name": "Corner Shop", "price_list_id": list.ID, "tax_exempt": true, "tax_certificate": "MI-1", "reply": "Welcome!"}
	manager.PostJSON(path+"/approval", approval).AssertFound()
	manager.PostJSON(path+"/approval", approval).AssertInvalid("application")
	manager.PostJSON(path+"/rejection", obj{}).AssertInvalid("application")

	must(t, client.Tick("deliver-events"))
	sent.AssertSentTimes[mails.Application](2)
	sent.AssertSent(func(m mails.Application, e *mail.Email) bool {
		return e.HasTo("shop@example.com") && m.Build().View == "mails.application-approved" && strings.Contains(e.HTML, "Welcome!")
	})

	shop := customer(t, client, "shop@example.com")
	shop.GetJSON(api+"/account").AssertJSONPath("company.name", "Corner Shop").AssertJSONPath("company.tax_exempt", true)
	shop.GetJSON(api+"/account/prices?products="+text(cola.ProductID)).AssertJSONPath("data.0.price", 150)
}

func TestStaffDeclineAnApplication(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	takeApplications(t, ctx, db.Values{})
	quiet, told := apply(t, client, "spam@example.com"), apply(t, client, "shop@example.com")
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	manager.PostJSON(applications+"/"+text(quiet.ID)+"/rejection", obj{"tell": false}).AssertFound()
	manager.PostJSON(applications+"/"+text(told.ID)+"/rejection", obj{"tell": true, "reply": "We don't deliver there yet."}).AssertFound()
	must(t, client.Tick("deliver-events"))
	sent.AssertSentTimes[mails.Application](1)
	sent.AssertSent(func(m mails.Application, e *mail.Email) bool {
		return e.HasTo("shop@example.com") && m.Build().View == "mails.application-declined"
	})
	customer(t, client, "shop@example.com").GetJSON(api+"/account").AssertJSONPath("company", nil)

	// They can change their mind...
	manager.PostJSON(applications+"/"+text(told.ID)+"/approval", obj{"name": "Corner Shop"}).AssertFound()
	customer(t, client, "shop@example.com").GetJSON(api+"/account").AssertJSONPath("company.name", "Corner Shop")

	manager.DeleteJSON(applications + "/" + text(quiet.ID)).AssertFound()
	manager.Get(applications).AssertPropCount("applications.data", 1)
}

func TestApplyingTwiceDoesNotOpenTwoAccounts(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	takeApplications(t, ctx, db.Values{})
	first, second := apply(t, client, "shop@example.com"), apply(t, client, "shop@example.com")
	apply(t, client, "shop@example.com")
	client.PostJSON(api+"/wholesale-applications", applicationOf("SHOP@example.com")).AssertInvalid("email")

	manager := signIn(client, models.RoleManager).WithoutRedirects()
	manager.PostJSON(applications+"/"+text(first.ID)+"/approval", obj{"name": "Corner Shop"}).AssertFound()
	manager.PostJSON(applications+"/"+text(second.ID)+"/approval", obj{"name": "Corner Shop"}).AssertInvalid("email")

	if count, err := model.Query[models.Company]().Count(ctx); err != nil || count != 1 {
		t.Fatalf("%d accounts, %v", count, err)
	}
}

func TestWholesaleSettings(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "wholesale", nil)
	manager := signIn(client, models.RoleManager).WithoutRedirects()
	manager.PutJSON(applications+"/settings", obj{"notify_email": "nobody"}).AssertInvalid("notify_email")
	manager.PutJSON(applications+"/settings", obj{"takes_applications": true, "introduction": "Hello."}).AssertFound()
	client.GetJSON(api+"/store").AssertJSONPath("wholesale_text", "Hello.")
	signIn(client, models.RoleFulfillment).GetJSON(applications).AssertForbidden()
}
