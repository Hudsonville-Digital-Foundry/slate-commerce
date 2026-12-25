package feature_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// owedOrder is one for 10 colas at 1.50, that Corner Shop has 30 days to pay.
func owedOrder(t testing.TB, client *laraveltest.Client) (models.Order, models.Variant) {
	t.Helper()
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 500)
	cola := sell(t, ctx, "Cola", 300, 100)
	list := priceList(t, ctx, models.PriceList{Name: "Wholesale", PercentOff: 5000})
	company(t, ctx, models.Company{Name: "Corner Shop", PriceListID: &list.ID, PaymentDays: 30}, "shop@example.com")

	form := checkoutForm(2000)
	form["email"], form["provider"], form["po_number"] = "shop@example.com", checkout.PayLater, "PO-7"
	client.WithoutRedirects().WithHeader("X-Inertia", "true").
		PostJSON("/checkout/"+newCart(t, customer(t, client, "shop@example.com"), cola.ID, 10), form).AssertStatus(409)

	return onlyOrder(t, ctx), cola
}

func orderPath(order models.Order) string { return "/admin/orders/" + text(order.ID) }

func TestABusinessPaysAfterItsOrderIsSent(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	sent := mailtest.New(client)
	order, cola := owedOrder(t, client)

	if order.Status != models.OrderOpen || order.PaymentStatus != models.PaymentPending || order.PONumber != "PO-7" ||
		order.DueAt == nil || !order.DueAt.Equal(order.PlacedAt.AddDate(0, 0, 30)) || order.ExpiresAt != nil {
		t.Fatalf("the order is %+v", order)
	}
	if _, committed := level(t, ctx, cola.ID); committed != 10 {
		t.Fatalf("%d are held", committed)
	}

	must(t, client.Tick("deliver-events"))
	sent.AssertSent(func(m mails.Order, e *mail.Email) bool {
		return e.HasTo("shop@example.com") && m.Build().View == "mails.order-owed" && strings.Contains(e.HTML, "Please pay 20.00 USD by "+order.DueAt.Format("January 2, 2006")) &&
			strings.Contains(e.HTML, "PO-7")
	})

	page := "/checkout/orders/" + order.Token
	client.Get(page).AssertProp("order.owed", true).AssertProp("cart_url", "").AssertPropCount("payments", 1)
	customer(t, client, "shop@example.com").GetJSON(api+"/account/orders").AssertJSONPath("data.0.po_number", "PO-7").AssertJSONCount("data", 1)

	manager := signIn(client, models.RoleManager).WithoutRedirects()
	manager.Get("/admin").AssertProp("summary.unfulfilled", 1).AssertProp("summary.overdue", 0)
	manager.Get(orderPath(order)).AssertOK()
	manager.PostJSON(orderPath(order)+"/refunds", obj{"amount": 100}).AssertInvalid("order")
	manager.PostJSON(orderPath(order)+"/fulfillments", obj{}).AssertFound()
	if got := onlyOrder(t, ctx); got.Status != models.OrderOpen || got.FulfillmentStatus != models.Fulfilled {
		t.Fatalf("the order is %s and %s", got.Status, got.FulfillmentStatus)
	}

	client.Travel(30*24*time.Hour + time.Hour)
	manager.Get("/admin/orders?payment=overdue").AssertPropCount("orders.data", 0)
	client.Travel(24 * time.Hour)
	manager.Get("/admin/orders?payment=overdue").AssertPropCount("orders.data", 1)
	manager.Get("/admin").AssertProp("summary.unfulfilled", 0).AssertProp("summary.overdue", 1)
	manager.PostJSON(orderPath(order)+"/reminders", obj{}).AssertFound()
	must(t, client.Tick("deliver-events"))
	sent.AssertSent(func(m mails.Order, e *mail.Email) bool {
		return m.Reminder && strings.Contains(e.HTML, "hasn't been paid yet")
	})

	manager.PostJSON(orderPath(order)+"/payments", obj{"method": "stripe"}).AssertInvalid("method")
	manager.PostJSON(orderPath(order)+"/payments", obj{"method": "check", "note": "No. 1042"}).AssertFound()
	manager.PostJSON(orderPath(order)+"/payments", obj{"method": "check"}).AssertInvalid("order")
	manager.PostJSON(orderPath(order)+"/reminders", obj{}).AssertInvalid("order")

	paid := onlyOrder(t, ctx)
	must(t, model.Load(ctx, &paid, "payments"))
	if paid.Status != models.OrderCompleted || paid.PaymentStatus != models.PaymentPaid || len(paid.Payments) != 1 || paid.Payments[0].Note != "No. 1042" || paid.Payments[0].UserID == nil {
		t.Fatalf("the order is %+v", paid)
	}

	must(t, client.Tick("deliver-events"))
	sent.AssertSent(func(m mails.Order, e *mail.Email) bool {
		return m.Build().View == "mails.order-paid" && strings.HasPrefix(m.Build().Subject, "We received your payment")
	})

	// Staff return the money of a check themselves...
	manager.PostJSON(orderPath(order)+"/refunds", obj{"amount": 500}).AssertFound()
	if got := onlyOrder(t, ctx); got.RefundedTotal != 500 {
		t.Fatalf("refunded %d", got.RefundedTotal)
	}
}

func TestAnOwedOrderIsPaidOnline(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, _ := owedOrder(t, client)
	page := "/checkout/orders/" + order.Token
	start := func() string {
		res := client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON(page+"/payments", obj{"provider": "test_payments"}).AssertStatus(409)

		return strings.TrimPrefix(res.Header.Get("X-Inertia-Location"), "http://localhost:8000")
	}

	client.PostJSON(page+"/payments", obj{"provider": "nobody"}).AssertInvalid("provider")

	// Leaving the payment page doesn't end the order...
	pay(client, start(), "no")
	client.Get(page).AssertProp("order.owed", true)

	pay(client, start(), "yes")
	client.Get(page).AssertProp("order.owed", false).AssertProp("order.payment_status", models.PaymentPaid)

	got := onlyOrder(t, ctx)
	must(t, model.Load(ctx, &got, "payments"))
	paid := 0
	for _, p := range got.Payments {
		if p.Status == "paid" {
			paid++
		}
	}
	if got.Status != models.OrderOpen || paid != 1 {
		t.Fatalf("the order is %s with %d payments", got.Status, paid)
	}
}

func TestAnOwedOrderIsCanceled(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, cola := owedOrder(t, client)
	client.WithoutRedirects().WithHeader("X-Inertia", "true").
		PostJSON("/checkout/orders/"+order.Token+"/payments", obj{"provider": "test_payments"}).AssertStatus(409)

	signIn(client, models.RoleManager).WithoutRedirects().PostJSON(orderPath(order)+"/cancel", obj{}).AssertFound()

	got := onlyOrder(t, ctx)
	must(t, model.Load(ctx, &got, "payments"))
	if got.Status != models.OrderCanceled || got.PaymentStatus != models.PaymentVoided || got.Payments[0].Status != "canceled" {
		t.Fatalf("the order is %+v", got)
	}
	if _, committed := level(t, ctx, cola.ID); committed != 0 {
		t.Fatalf("%d are still held", committed)
	}
}

func TestOnlyAccountsWithTermsPayLater(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "test_payments", nil)
	flatRate(t, client.Context(), 500)
	cola := sell(t, client.Context(), "Cola", 300, 100)
	company(t, client.Context(), models.Company{Name: "Corner Shop"}, "shop@example.com")

	form := checkoutForm(800)
	form["provider"] = checkout.PayLater
	client.PostJSON("/checkout/"+newCart(t, client, cola.ID, 1), form).AssertInvalid("provider")
	client.PostJSON("/checkout/"+newCart(t, customer(t, client, "shop@example.com"), cola.ID, 1), form).AssertInvalid("provider")
}

func TestStaffEnterAnOrder(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	must(t, model.Create(ctx, &models.TaxRate{Name: "Sales tax", Country: "US", Region: "MI", RatePPM: 60_000}))
	cola, ginger := sell(t, ctx, "Cola", 300, 100), sell(t, ctx, "Ginger beer", 400, 5)
	list := priceList(t, ctx, models.PriceList{Name: "Wholesale", PercentOff: 5000, MinimumOrder: 100_000})
	onList(t, ctx, list, cola, 24, 12, pricing.Tier{Quantity: 1, Price: 100})
	company(t, ctx, models.Company{Name: "Corner Shop", PriceListID: &list.ID, PaymentDays: 14}, "shop@example.com")
	buyer := customerByEmail(t, ctx, "shop@example.com")
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	manager.Get("/admin/orders/create?search=corner").AssertPropCount("customers", 1)
	manager.Get("/admin/orders/create?customer="+text(buyer.ID)).AssertProp("customer.company.payment_days", 14)
	manager.GetJSON("/admin/orders/variants?search=COLA").AssertOK().AssertJSONCount("", 1).AssertJSONPath("0.available", 100)

	// 5 colas at the account's price, although it orders in cases, and 2 ginger beers at an agreed one...
	entry := obj{
		"customer_id": buyer.ID, "shipping_total": 700, "po_number": "PO-8", "address": home(),
		"lines": []obj{{"variant_id": cola.ID, "quantity": 5}, {"variant_id": ginger.ID, "quantity": 2, "unit_price": 150}},
	}
	manager.PostJSON("/admin/orders/quotes", entry).AssertOK().
		AssertJSONPath("subtotal", 800).AssertJSONPath("tax_total", 48).AssertJSONPath("total", 1548).AssertJSONCount("problems", 0)
	manager.PostJSON("/admin/orders", entry).AssertFound()

	order := onlyOrder(t, ctx)
	if order.Total != 1548 || order.PlacedByID == nil || order.PONumber != "PO-8" || !order.Sendable() || order.CompanyID == nil || order.ShippingTotal != 700 {
		t.Fatalf("the order is %+v", order)
	}
	manager.Get(orderPath(order)).AssertOK().AssertProp("order.po_number", "PO-8")
	manager.Get("/admin/orders/create?customer="+text(buyer.ID)).AssertProp("customer.addresses.0.city", "Hudsonville")
	must(t, client.Tick("deliver-events"))
	sent.AssertSentTimes[mails.Order](1)

	entry["lines"] = []obj{{"variant_id": cola.ID, "quantity": 1}, {"variant_id": ginger.ID, "quantity": 4}}
	manager.PostJSON("/admin/orders", entry).AssertInvalid("lines.1.quantity")
	entry["lines"] = []obj{}
	manager.PostJSON("/admin/orders", entry).AssertInvalid("lines")

	signIn(client, models.RoleFulfillment).PostJSON("/admin/orders", entry).AssertForbidden()
}

func TestAnOrderForSomeoneWithoutTermsIsPaidBeforeItIsSent(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	cola := sell(t, ctx, "Cola", 300, 100)
	shopper, err := checkout.Customer(ctx, "shopper@example.com", models.Address{})
	must(t, err)
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	entry := obj{"customer_id": shopper.ID, "address": home(), "lines": []obj{{"variant_id": cola.ID, "quantity": 1}}}
	manager.PostJSON("/admin/orders", entry).AssertFound()
	order := onlyOrder(t, ctx)
	manager.PostJSON(orderPath(order)+"/fulfillments", obj{}).AssertInvalid("order")
	manager.PostJSON(orderPath(order)+"/payments", obj{"method": "cash"}).AssertFound()
	manager.PostJSON(orderPath(order)+"/fulfillments", obj{}).AssertFound()

	_, err = checkout.Enter(ctx, checkout.Entry{CustomerID: shopper.ID, Lines: []checkout.EntryLine{{VariantID: cola.ID}}})
	if problem, ok := errors.AsType[*checkout.Problem](err); !ok || problem.Field != "lines.0.quantity" {
		t.Fatalf("got %v", err)
	}
}

func TestStripeTaxHearsAboutOrdersThatArePaidLater(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	stripe, mug := taxStore(t, client)
	company(t, ctx, models.Company{Name: "Corner Shop", PaymentDays: 120}, "shop@example.com")
	buyer := customerByEmail(t, ctx, "shop@example.com")
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	entry := obj{"customer_id": buyer.ID, "address": home(), "lines": []obj{{"variant_id": mug.ID, "quantity": 1}}}
	manager.PostJSON("/admin/orders", entry).AssertFound()
	order := onlyOrder(t, ctx)
	must(t, client.Tick("deliver-events"))
	if len(stripe.sales) != 1 || order.TaxTotal == 0 {
		t.Fatalf("sales: %v", stripe.sales)
	}

	manager.PostJSON(orderPath(order)+"/cancel", obj{}).AssertFound()
	must(t, client.Tick("deliver-events"))
	if len(stripe.sales) != 1 || len(stripe.reversals) != 1 || stripe.reversals[0]["mode"] != "full" || stripe.reversals[0]["original_transaction"] != "tax_sale1" {
		t.Fatalf("%d sales, reversals: %v", len(stripe.sales), stripe.reversals)
	}
}

func TestStoreCreditStaysWhenABusinessPaysLater(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 500)
	cola := sell(t, ctx, "Cola", 300, 100)
	company(t, ctx, models.Company{Name: "Corner Shop", PaymentDays: 30}, "shop@example.com")
	buyer, err := model.Query[models.Customer]().WhereEq("email", "shop@example.com").First(ctx)
	must(t, err)
	must(t, credit.Add(ctx, credit.Entry{CustomerID: buyer.ID, Amount: 1000, Kind: models.CreditAdjusted, Key: "start"}))

	form := checkoutForm(3500)
	form["email"], form["provider"], form["use_store_credit"] = "shop@example.com", checkout.PayLater, true
	client.WithoutRedirects().WithHeader("X-Inertia", "true").
		PostJSON("/checkout/"+newCart(t, customer(t, client, "shop@example.com"), cola.ID, 10), form).AssertStatus(409)

	if order := onlyOrder(t, ctx); !order.Owed() || order.Total != 3500 {
		t.Fatalf("the order is %+v", order)
	}
	must(t, model.Refresh(ctx, &buyer))
	if buyer.StoreCredit != 1000 {
		t.Fatalf("%d of store credit is left", buyer.StoreCredit)
	}
}

func TestAnEnteredOrderBelongsToTheChosenStore(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	enable(t, ctx, "test_payments", nil)
	second, _ := secondStore(t, client)
	cola := sell(t, ctx, "Cola", 300, 100)
	offerIn(t, ctx, cola, second.ID)
	company(t, ctx, models.Company{Name: "Corner Shop", PaymentDays: 30}, "shop@example.com")
	buyer := customerByEmail(t, ctx, "shop@example.com")

	signIn(client, models.RoleManager).WithoutRedirects().WithHeader("X-Store", text(second.ID)).PostJSON("/admin/orders", obj{
		"customer_id": buyer.ID, "address": home(), "lines": []obj{{"variant_id": cola.ID, "quantity": 10}},
	}).AssertFound()

	order := onlyOrder(t, ctx)
	if order.StoreID != second.ID {
		t.Fatalf("the order is of store %d", order.StoreID)
	}
	must(t, client.Tick("deliver-events"))
	sent.AssertSent(func(_ mails.Order, email *mail.Email) bool {
		return email.From.Email == "hello@sodas.example.com" && strings.Contains(email.HTML, sodas+"/checkout/orders/"+order.Token)
	})

	client.Get("/checkout/orders/" + order.Token).AssertNotFound()
	client.WithoutRedirects().PostJSON("/checkout/orders/"+order.Token+"/payments", obj{"provider": "test_payments"}).AssertNotFound()
	client.WithoutRedirects().WithHeader("X-Inertia", "true").PostJSON(sodas+"/checkout/orders/"+order.Token+"/payments", obj{"provider": "test_payments"}).AssertStatus(409)

	client.Travel(32 * 24 * time.Hour)
	manager := signIn(client, models.RoleManager)
	manager.Get("/admin?store_id="+text(second.ID)).AssertProp("summary.overdue", 1)
	manager.Get("/admin?store_id=1").AssertProp("summary.overdue", 0)
}
