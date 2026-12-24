package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/reviews"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const day = 24 * time.Hour

func restock(t testing.TB, client *laraveltest.Client, variantID, units int64, key string) {
	t.Helper()
	must(t, inventory.SetOnHand(client.Context(), units, inventory.Movement{
		VariantID: variantID, LocationID: mainLocation(t, client.Context()), Key: key,
	}))
}

func TestNewSubscribersAreWelcomedOnce(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	shirt := sell(t, ctx, "Shirt", 2500, 5)
	sell(t, ctx, "Sold out", 2500, 0)
	must(t, marketing.Subscribe(ctx, "early@example.com", marketing.SourceSignup, ""))
	client.Travel(time.Minute)
	switchOn(t, client.Context(), models.FlowWelcome, models.AudienceEveryone)
	client.AssertDatabaseHas("marketing_flows", db.Values{"kind": "welcome", "audience": "subscribers"})

	ctx = client.Context()
	must(t, model.Create(ctx, &models.Customer{Email: new("robin@example.com"), FirstName: "Robin"}))
	must(t, marketing.Subscribe(ctx, "robin@example.com", marketing.SourceSignup, ""))
	must(t, marketing.Subscribe(ctx, "staff@example.com", marketing.SourceStaff, ""))
	must(t, marketing.Subscribe(ctx, "gone@example.com", marketing.SourceSignup, ""))
	must(t, marketing.Unsubscribe(ctx, "gone@example.com", marketing.SourceEmail))

	work(t, client, time.Minute)
	sent.AssertSentTimes[marketing.Email](1)
	sent.AssertSent(func(_ marketing.Email, email *mail.Email) bool {
		return email.HasTo("robin@example.com") && strings.Contains(email.HTML, "Hi Robin,") && strings.Contains(email.HTML, "Shirt") &&
			!strings.Contains(email.HTML, "Sold out") && strings.Contains(email.HTML, "because you signed up") && email.Headers["List-Unsubscribe"] != ""
	})

	link := "/email/" + lastMessage(t, client.Context()).Token
	client.WithoutRedirects().Get(link + "/products/" + text(shirt.ProductID)).AssertRedirectContains("/products/shirt")
	client.WithoutRedirects().Get(link + "/products/999999").AssertRedirectContains("")
	client.WithoutRedirects().Get(link + "/go").AssertRedirectContains("")

	must(t, marketing.Unsubscribe(client.Context(), "robin@example.com", marketing.SourceEmail))
	client.Travel(30 * day)
	must(t, marketing.Subscribe(client.Context(), "robin@example.com", marketing.SourceSignup, ""))
	work(t, client, time.Minute)
	sent.AssertSentTimes[marketing.Email](1)
}

func TestBuyersHearFromTheStoreAfterwards(t *testing.T) {
	client := tests.New(t).Freeze()
	sent := mailtest.New(client)
	switchOn(t, client.Context(), models.FlowAfterPurchase, models.AudienceSubscribers)
	switchOn(t, client.Context(), models.FlowReviewRequest, models.AudienceSubscribers)
	switchOn(t, client.Context(), models.FlowWinBack, models.AudienceSubscribers)
	order, _ := paidOrder(t, client, 5, 2)
	sell(t, client.Context(), "Mug", 1200, 5)
	must(t, marketing.Subscribe(client.Context(), order.Email, marketing.SourceStaff, ""))

	is := func(subject string) func(marketing.Email, *mail.Email) bool {
		return func(m marketing.Email, _ *mail.Email) bool { return m.Subject == subject }
	}

	// What they bought isn't suggested to them...
	work(t, client, 10*day+time.Minute)
	sent.AssertSentTimes[marketing.Email](1)
	sent.AssertSent(func(m marketing.Email, email *mail.Email) bool {
		return m.Subject == "How is your order?" && len(m.Suggestions) == 1 && m.Suggestions[0].Title == "Mug"
	})

	// A review counts from when the order was sent...
	signIn(client.NewBrowser(), models.RoleManager).WithoutRedirects().
		PostJSON("/admin/orders/"+text(order.ID)+"/fulfillments", obj{}).AssertFound()
	work(t, client, 13*day)
	sent.AssertSentTimes[marketing.Email](1)
	work(t, client, day+time.Minute)
	sent.AssertSent(is("What do you think of your order?"))
	link := "/email/" + lastMessage(t, client.Context()).Token
	client.WithoutRedirects().Get(link + "/go").AssertRedirectContains("/checkout/orders/" + order.Token + "#reviews")

	work(t, client, 35*day)
	sent.AssertSentTimes[marketing.Email](2)
	work(t, client, day)
	work(t, client, day)
	sent.AssertSent(is("It's been a while"))
	work(t, client, 90*day)
	sent.AssertSentTimes[marketing.Email](3)
}

func TestFlowsLeavePeopleAlone(t *testing.T) {
	for name, test := range map[string]struct {
		kind    string
		after   time.Duration
		prepare func(*testing.T, *laraveltest.Client, models.Order)
	}{
		"who never agreed": {models.FlowAfterPurchase, 10*day + time.Minute, func(t *testing.T, client *laraveltest.Client, order models.Order) {}},
		"who canceled": {models.FlowAfterPurchase, 10*day + time.Minute, func(t *testing.T, client *laraveltest.Client, order models.Order) {
			must(t, marketing.Subscribe(client.Context(), order.Email, marketing.SourceStaff, ""))
			must(t, model.Update(client.Context(), &order, db.Values{"status": "canceled"}))
		}},
		"who reviewed everything": {models.FlowReviewRequest, 14*day + time.Minute, func(t *testing.T, client *laraveltest.Client, order models.Order) {
			must(t, marketing.Subscribe(client.Context(), order.Email, marketing.SourceStaff, ""))
			signIn(client.NewBrowser(), models.RoleManager).WithoutRedirects().
				PostJSON("/admin/orders/"+text(order.ID)+"/fulfillments", obj{}).AssertFound()
			_, err := reviews.Submit(client.Context(), *order.Items[0].ProductID, customerByEmail(t, client.Context(), order.Email), reviews.Review{Rating: 5})
			must(t, err)
		}},
		"who ordered again": {models.FlowWinBack, 60*day + time.Minute, func(t *testing.T, client *laraveltest.Client, order models.Order) {
			must(t, marketing.Subscribe(client.Context(), order.Email, marketing.SourceStaff, ""))
			client.Travel(day)
			must(t, model.Create(client.Context(), &models.Order{
				Number: "POS-1", Token: "another", Source: "square", Currency: "USD", Email: order.Email, CustomerID: order.CustomerID,
				Status: "completed", PaymentStatus: "paid", FulfillmentStatus: "fulfilled",
				PlacedAt: order.PaidAt.Add(day), PaidAt: new(order.PaidAt.Add(day)),
			}))
			client.Travel(-day)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t).Freeze()
			sent := mailtest.New(client)
			switchOn(t, client.Context(), test.kind, models.AudienceSubscribers)
			paidOrder(t, client, 5, 2)

			test.prepare(t, client, onlyOrder(t, client.Context()))
			work(t, client, test.after)
			sent.AssertSentTimes[marketing.Email](0)
		})
	}
}

func TestShoppersHearThatAProductIsBack(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	shirt, mug := sell(t, ctx, "Shirt", 2500, 0), sell(t, ctx, "Mug", 1200, 3)
	ask := func(email string, variantID int64) *laraveltest.Client {
		client.PostJSON(api+"/stock-alerts", obj{"email": email, "variant_id": variantID}).AssertNoContent()

		return client
	}

	client.GetJSON(api+"/store").AssertJSONPath("stock_alerts", false)
	client.PostJSON(api+"/stock-alerts", obj{"email": "a@example.com", "variant_id": shirt.ID}).AssertInvalid("email")
	flow := switchOn(t, ctx, models.FlowBackInStock, models.AudienceSubscribers)
	client.GetJSON(api+"/store").AssertJSONPath("stock_alerts", true)

	client.PostJSON(api+"/stock-alerts", obj{"email": "nobody", "variant_id": shirt.ID}).AssertInvalid("email")
	client.PostJSON(api+"/stock-alerts", obj{"email": "a@example.com", "variant_id": mug.ID}).AssertInvalid("variant_id")
	client.PostJSON(api+"/stock-alerts", obj{"email": "a@example.com", "variant_id": 999999}).AssertInvalid("variant_id")
	ask("A@example.com", shirt.ID)
	ask("a@example.com", shirt.ID)
	ask("b@example.com", shirt.ID)
	client.AssertDatabaseCount("stock_alerts", 2)
	signIn(client.NewBrowser(), models.RoleManager).Get("/admin/marketing/flows/"+text(flow.ID)).
		AssertProp("wanted.0.title", "Shirt").AssertProp("wanted.0.people", 2)

	work(t, client, time.Minute)
	sent.AssertSentTimes[marketing.Email](0)

	// Nobody who unsubscribed gets this either...
	must(t, marketing.Unsubscribe(client.Context(), "b@example.com", marketing.SourceEmail))
	restock(t, client, shirt.ID, 4, "delivery")
	work(t, client, time.Minute)
	sent.AssertSentTimes[marketing.Email](1)
	sent.AssertSent(func(m marketing.Email, email *mail.Email) bool {
		return email.HasTo("a@example.com") && m.Subject == "Shirt is back in stock" && strings.Contains(email.HTML, "25.00 USD")
	})

	message, err := model.Query[models.MarketingMessage]().WhereEq("email", "a@example.com").First(client.Context())
	must(t, err)
	client.WithoutRedirects().Get("/email/" + message.Token + "/go").AssertRedirectContains("/products/shirt?variant=" + text(shirt.ID))

	// One email for each time that they ask...
	restock(t, client, shirt.ID, 0, "gone")
	restock(t, client, shirt.ID, 4, "again")
	work(t, client, time.Hour)
	sent.AssertSentTimes[marketing.Email](1)
	restock(t, client, shirt.ID, 0, "gone again")
	ask("a@example.com", shirt.ID)
	restock(t, client, shirt.ID, 1, "one more")
	work(t, client, time.Hour)
	sent.AssertSentTimes[marketing.Email](2)

	client.Travel(400 * day)
	must(t, client.Tick("prune"))
	client.AssertDatabaseEmpty("stock_alerts")
}

func TestStaffChangeEachFlow(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sell(t, ctx, "Shirt", 2500, 5)
	must(t, addDiscount(ctx, models.Discount{Kind: models.DiscountPercentage, Value: 1000, Active: true}, "WELCOME"))
	manager := signIn(client, models.RoleManager)
	flows, err := model.Query[models.MarketingFlow]().With("steps").OrderBy("id").Get(ctx)
	must(t, err)

	for _, flow := range flows {
		path := "/admin/marketing/flows/" + text(flow.ID)
		manager.Get(path).AssertOK().AssertInertia("Admin/Marketing/Flow")
		manager.Get("/admin/marketing/steps/" + text(flow.Steps[0].ID) + "/preview").AssertOK().AssertDontSee("{first_name").AssertDontSee("{product}")

		step := obj{"delay_minutes": 100 * 24 * 60, "subject": "Hi", "heading": "Hi", "button": "Go", "discount_code": "welcome", "shows_products": true}
		res := manager.WithoutRedirects().PostJSON(path+"/steps", step)

		switch flow.Kind {
		case models.FlowAbandonedCart, models.FlowBirthday:
			res.AssertInvalid("delay_minutes")
		case models.FlowBackInStock:
			res.AssertInvalid("subject")
		default:
			res.AssertFound()
			client.AssertDatabaseHas("marketing_flow_steps", db.Values{"marketing_flow_id": flow.ID, "discount_code": "WELCOME", "shows_products": true})
		}
	}
}

func TestCustomersHearFromTheStoreOnTheirBirthday(t *testing.T) {
	client := tests.New(t).TravelTo(time.Date(2027, 7, 1, 12, 0, 0, 0, time.UTC))
	ctx := client.Context()
	sent := mailtest.New(client)
	startRewards(t, ctx, 1)
	changeProgram(t, ctx, db.Values{"time_zone": "America/Indiana/Indianapolis"})
	switchOn(t, ctx, models.FlowBirthday, models.AudienceSubscribers)
	for _, email := range []string{"sam@example.com", "kim@example.com"} {
		must(t, model.Create(ctx, &models.Customer{Email: &email, FirstName: "Sam", Birthday: "07-04"}))
	}
	must(t, marketing.Subscribe(ctx, "sam@example.com", marketing.SourceStaff, ""))

	at := func(year, hour, want int) {
		t.Helper()
		client.TravelTo(time.Date(year, 7, 4, hour, 5, 0, 0, time.UTC))
		must(t, client.Tick("marketing"))
		sent.AssertSentTimes[marketing.Email](want)
	}

	// Nine in the morning there is 13:00 UTC...
	at(2027, 12, 0)
	at(2027, 13, 1)
	at(2027, 14, 1)
	sent.AssertSent(func(m marketing.Email, email *mail.Email) bool {
		return m.Subject == "Happy birthday, Sam!" && email.HasTo("sam@example.com")
	})
	at(2028, 13, 2)
}
