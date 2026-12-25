package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// fakeShippo plays Shippo's side of one parcel.
type fakeShippo struct {
	*httpclienttest.Fake
	silent bool   // Buys the label, but its answer gets lost.
	sold   []obj  // The labels that it sold.
	buys   string // The status of a label that is bought.
	refund string // The status of a refund.
}

func newShippo(t testing.TB, client *laraveltest.Client) *fakeShippo {
	t.Helper()
	s := &fakeShippo{Fake: httpclienttest.New(client).PreventStrayRequests(), buys: "SUCCESS", refund: "PENDING"}

	s.Respond("api.goshippo.com/carrier_accounts*", httpclienttest.JSON(obj{"results": []obj{}})).
		Respond("api.goshippo.com/shipments", httpclienttest.JSON(obj{"messages": []obj{}, "rates": []obj{
			{"object_id": "R2", "amount": "9.10", "currency": "USD", "provider": "UPS", "servicelevel": obj{"name": "Ground"}, "estimated_days": 3},
			{"object_id": "R1", "amount": "5.35", "currency": "USD", "provider": "USPS", "servicelevel": obj{"name": "Ground Advantage"}, "estimated_days": 4},
		}})).
		Respond("api.goshippo.com/transactions/T1", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			return httpclienttest.JSON(s.sold[0])
		})).
		Respond("api.goshippo.com/refunds", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			s.sold[0]["status"] = map[string]string{"PENDING": "REFUNDPENDING", "SUCCESS": "REFUNDED", "ERROR": "REFUNDREJECTED"}[s.refund]

			return httpclienttest.JSON(obj{"object_id": "F1", "status": s.refund}).WithStatus(201)
		})).
		Respond("api.goshippo.com/transactions*", httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
			if r.Method == http.MethodGet {
				return httpclienttest.JSON(obj{"results": s.sold})
			}

			label := obj{"object_id": "T1", "status": s.buys, "metadata": r.Data()["metadata"], "messages": []obj{}}
			if s.buys == "SUCCESS" {
				label["tracking_number"], label["tracking_url_provider"], label["label_url"] = "9400", "https://track.example/9400", "https://files.example/T1.pdf"
			} else {
				label["messages"] = []obj{{"source": "USPS", "text": "The address is wrong."}}
			}
			s.sold = append(s.sold, label)

			if s.silent {
				return httpclienttest.JSON(obj{}).WithStatus(502)
			}

			return httpclienttest.JSON(label).WithStatus(201)
		}))

	enable(t, client.Context(), "shippo", module.Settings{"token": "shippo_test_1", "email": "shop@example.com"})

	return s
}

func (s *fakeShippo) assertPosted(t testing.TB, path string, times int) {
	t.Helper()

	sent := 0
	s.AssertNotSent(func(r *httpclienttest.Request) bool {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL, path) {
			sent++
		}

		return false
	})
	if sent != times {
		t.Fatalf("%s was posted to %d times, not %d", path, sent, times)
	}
}

// packingDesk gives the store an address to send from.
func packingDesk(t testing.TB, client *laraveltest.Client) {
	t.Helper()

	signIn(client, models.RoleManager).WithoutRedirects().PutJSON("/admin/settings/locations/"+text(mainLocation(t, client.Context())), obj{
		"name": "Shop", "sells_online": true, "address": obj{"address1": "2 Oak St", "city": "Holland", "region": "MI", "postal_code": "49423", "country": "us", "phone": "6165550100"},
	}).AssertFound()
}

func parcel(t testing.TB, client *laraveltest.Client, change obj) obj {
	t.Helper()

	form := obj{
		"location_id": mainLocation(t, client.Context()), "length": 12, "width": 9.5, "height": 4, "unit": "in", "weight": 1, "weight_unit": "lb",
		"quantities": obj{},
	}
	for key, value := range change {
		form[key] = value
	}

	return form
}

// quoted asks for prices, and returns what to send to buy the cheapest.
func quoted(t testing.TB, staff *laraveltest.Client, order models.Order, change obj) obj {
	t.Helper()

	quote := staff.PostJSON("/admin/orders/"+text(order.ID)+"/label-quotes", parcel(t, staff, change)).AssertCreated().JSON[obj]()
	rate := quote["rates"].([]any)[0].(obj)
	if rate["ref"] != "R1" || rate["amount"] != 535.0 || rate["carrier"] != "USPS" || rate["service"] != "Ground Advantage" {
		t.Fatalf("the cheapest rate: %v", rate)
	}

	return obj{"quote": quote["id"], "provider": rate["provider"], "rate": rate["ref"]}
}

func onlyLabel(t testing.TB, client *laraveltest.Client) models.ShippingLabel {
	t.Helper()

	label, err := model.Query[models.ShippingLabel]().OrderByDesc("id").First(client.Context())
	must(t, err)

	return label
}

func TestStaffBuyPrintAndVoidALabel(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, shirt := paidOrder(t, client, 5, 3)
	shippo := newShippo(t, client)
	packingDesk(t, client)
	path := "/admin/orders/" + text(order.ID)
	staff := signIn(client, models.RoleFulfillment)

	staff.Get(path).AssertProp("desk.sells", true).AssertPropCount("desk.locations", 1)
	choice := quoted(t, staff, order, obj{"quantities": obj{text(order.Items[0].ID): 2}})
	shippo.AssertSent(func(r *httpclienttest.Request) bool {
		var sent struct {
			From, To map[string]string
			Parcels  []map[string]string
		}
		raw := map[string]json.RawMessage{}
		if !strings.HasSuffix(r.URL, "/shipments") || json.Unmarshal(r.Body, &raw) != nil {
			return false
		}
		must(t, json.Unmarshal(raw["address_from"], &sent.From))
		must(t, json.Unmarshal(raw["address_to"], &sent.To))
		must(t, json.Unmarshal(raw["parcels"], &sent.Parcels))
		box := sent.Parcels[0]

		return sent.From["name"] == "Corner Shop" && sent.From["country"] == "US" && sent.From["email"] == "shop@example.com" && sent.To["name"] == "Robin Vale" &&
			sent.To["zip"] == "49426" && box["width"] == "9.5" && box["weight"] == "1" && box["mass_unit"] == "lb" &&
			r.HasHeader("Authorization", "ShippoToken shippo_test_1")
	})

	// A double click buys one label...
	staff.WithoutRedirects().PostJSON(path+"/labels", choice).AssertFound()
	staff.WithoutRedirects().PostJSON(path+"/labels", choice).AssertFound()
	shippo.assertPosted(t, "/transactions", 1)

	label := onlyLabel(t, client)
	if label.Status != models.LabelBought || label.Amount != 535 || label.FulfillmentID == nil {
		t.Fatalf("label: %+v", label)
	}
	client.AssertDatabaseHas("fulfillments", db.Values{"id": *label.FulfillmentID, "tracking_company": "USPS", "tracking_number": "9400", "status": "sent"})
	if got := onlyOrder(t, ctx); got.FulfillmentStatus != models.PartiallyFulfilled || got.Items[0].FulfilledQuantity != 2 {
		t.Fatalf("order: %+v", got)
	}
	if onHand, committed := level(t, ctx, shirt.ID); onHand != 3 || committed != 1 {
		t.Fatalf("%d on hand, %d committed", onHand, committed)
	}

	staff.WithoutRedirects().Get(path + "/labels/" + text(label.ID)).AssertRedirect("https://files.example/T1.pdf")

	staff.WithoutRedirects().Delete(path + "/labels/" + text(label.ID)).AssertFound()
	if label = onlyLabel(t, client); label.Status != models.LabelVoided || label.Refund != models.LabelRefundPending {
		t.Fatalf("label: %+v", label)
	}
	if got := onlyOrder(t, ctx); got.FulfillmentStatus != models.Unfulfilled || got.Items[0].FulfilledQuantity != 0 {
		t.Fatalf("order: %+v", got)
	}
	if onHand, committed := level(t, ctx, shirt.ID); onHand != 5 || committed != 3 {
		t.Fatalf("%d on hand, %d committed", onHand, committed)
	}
	client.Get("/checkout/orders/"+order.Token).AssertPropCount("order.fulfillments", 0)
	staff.Delete(path + "/labels/" + text(label.ID)).AssertInvalid("label")

	// The carrier agrees days later...
	shippo.sold[0]["status"] = "REFUNDED"
	client.Travel(7 * time.Hour)
	must(t, client.Tick("settle-labels"))
	if label = onlyLabel(t, client); label.Refund != models.LabelRefunded {
		t.Fatalf("label: %+v", label)
	}
}

func TestVoidingTheLabelOfACompletedOrderOpensItAgain(t *testing.T) {
	client := tests.New(t)
	order, _ := paidOrder(t, client, 5, 1)
	shippo := newShippo(t, client)
	packingDesk(t, client)
	path := "/admin/orders/" + text(order.ID)
	staff := signIn(client, models.RoleFulfillment)

	staff.WithoutRedirects().PostJSON(path+"/labels", quoted(t, staff, order, nil)).AssertFound()
	if got := onlyOrder(t, client.Context()); got.Status != models.OrderCompleted {
		t.Fatalf("status is %s", got.Status)
	}

	staff.WithoutRedirects().Delete(path + "/labels/" + text(onlyLabel(t, client).ID)).AssertFound()
	if got := onlyOrder(t, client.Context()); got.Status != models.OrderOpen {
		t.Fatalf("status is %s", got.Status)
	}

	// Its items can be sent with another label, and that one can be voided too...
	shippo.sold = nil
	staff.WithoutRedirects().PostJSON(path+"/labels", quoted(t, staff, order, nil)).AssertFound()
	if got := onlyOrder(t, client.Context()); got.Status != models.OrderCompleted {
		t.Fatalf("status is %s", got.Status)
	}

	shippo.sold[0]["status"] = "REFUNDREJECTED"
	staff.Delete(path + "/labels/" + text(onlyLabel(t, client).ID)).AssertInvalid("label")
	if got := onlyOrder(t, client.Context()); got.Status != models.OrderCompleted || got.FulfillmentStatus != models.Fulfilled {
		t.Fatalf("order: %+v", got)
	}
}

func TestALabelWhoseAnswerGotLostIsNotBoughtTwice(t *testing.T) {
	client := tests.New(t)
	order, _ := paidOrder(t, client, 5, 1)
	shippo := newShippo(t, client)
	packingDesk(t, client)
	path := "/admin/orders/" + text(order.ID)
	staff := signIn(client, models.RoleFulfillment)
	other := quoted(t, staff, order, nil)

	shippo.silent = true
	staff.WithoutRedirects().PostJSON(path+"/labels", quoted(t, staff, order, nil)).AssertFound()
	if label := onlyLabel(t, client); label.Status != models.LabelBuying {
		t.Fatalf("label: %+v", label)
	}
	staff.PostJSON(path+"/labels", other).AssertInvalid("rate")

	// Not while the first request may still be running...
	must(t, client.Tick("settle-labels"))
	if label := onlyLabel(t, client); label.Status != models.LabelBuying {
		t.Fatalf("label: %+v", label)
	}

	client.Travel(3 * time.Minute)
	must(t, client.Tick("settle-labels"))
	if label := onlyLabel(t, client); label.Status != models.LabelBought || label.Ref != "T1" || label.FulfillmentID == nil {
		t.Fatalf("label: %+v", label)
	}
	shippo.assertPosted(t, "/transactions", 1)
}

func TestALabelForAnOrderThatWasCanceledInTheMeantimeIsPointedOut(t *testing.T) {
	client := tests.New(t)
	order, _ := paidOrder(t, client, 5, 1)
	shippo := newShippo(t, client)
	packingDesk(t, client)
	path := "/admin/orders/" + text(order.ID)
	manager := signIn(client, models.RoleManager)

	shippo.silent = true
	manager.WithoutRedirects().PostJSON(path+"/labels", quoted(t, manager, order, nil)).AssertFound()
	manager.WithoutRedirects().Post(path+"/cancel", nil).AssertFound()

	client.Travel(3 * time.Minute)
	must(t, client.Tick("settle-labels"))
	label := onlyLabel(t, client)
	if label.Status != models.LabelBought || label.FulfillmentID != nil {
		t.Fatalf("label: %+v", label)
	}
	if got := onlyOrder(t, client.Context()); got.Status != models.OrderCanceled || !strings.Contains(got.Attention, "Void the label") {
		t.Fatalf("order: %+v", got)
	}

	manager.WithoutRedirects().Delete(path + "/labels/" + text(label.ID)).AssertFound()
	if label = onlyLabel(t, client); label.Status != models.LabelVoided {
		t.Fatalf("label: %+v", label)
	}
}

func TestARefusedLabelSendsNothing(t *testing.T) {
	client := tests.New(t)
	order, _ := paidOrder(t, client, 5, 1)
	shippo := newShippo(t, client)
	packingDesk(t, client)
	path := "/admin/orders/" + text(order.ID)
	staff := signIn(client, models.RoleFulfillment)
	choice := quoted(t, staff, order, nil)

	shippo.buys = "ERROR"
	staff.PostJSON(path+"/labels", choice).AssertInvalidMessage("rate", "Shippo: USPS: The address is wrong.")
	if label := onlyLabel(t, client); label.Status != models.LabelFailed {
		t.Fatalf("label: %+v", label)
	}
	if got := onlyOrder(t, client.Context()); got.FulfillmentStatus != models.Unfulfilled {
		t.Fatalf("order: %+v", got)
	}

	shippo.buys = "SUCCESS"
	staff.WithoutRedirects().PostJSON(path+"/labels", choice).AssertFound()
	if label := onlyLabel(t, client); label.Status != models.LabelBought {
		t.Fatalf("label: %+v", label)
	}
}

func TestWhatALabelNeedsIsChecked(t *testing.T) {
	client := tests.New(t)
	order, _ := paidOrder(t, client, 5, 1)
	shippo := newShippo(t, client)
	quotes := "/admin/orders/" + text(order.ID) + "/label-quotes"
	staff := signIn(client, models.RoleFulfillment)

	client.WithoutRedirects().Post(quotes, nil).AssertFound()
	staff.PostJSON(quotes, parcel(t, client, nil)).AssertInvalid("location_id")
	packingDesk(t, client)
	staff.PostJSON(quotes, parcel(t, client, obj{"height": 0})).AssertInvalid("height")
	staff.PostJSON(quotes, parcel(t, client, obj{"weight": 0})).AssertInvalid("weight")
	staff.PostJSON(quotes, parcel(t, client, obj{"quantities": obj{text(order.Items[0].ID): 2}})).AssertInvalid("quantities")
	staff.PostJSON("/admin/orders/"+text(order.ID)+"/labels", obj{"quote": "old", "provider": "shippo", "rate": "R1"}).AssertInvalid("rate")

	abroad := order.ShippingAddress.V
	abroad.Country = "CA"
	must(t, model.Update(client.Context(), &order, db.Values{"shipping_address": db.NewJSON(abroad)}))
	staff.PostJSON(quotes, parcel(t, client, nil)).AssertInvalid("order")
	shippo.assertPosted(t, "/shipments", 0)
}

func TestShippoSettingsAreChecked(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).PreventStrayRequests().
		Respond("api.goshippo.com/carrier_accounts*", httpclienttest.JSON(obj{"detail": "Token does not exist"}).WithStatus(401))
	owner := signIn(client, models.RoleOwner)

	// A live token would spend money from a copy of a store...
	for _, token := range []string{"", "secret", "shippo_live_1", "shippo_test_1"} {
		owner.PutJSON("/admin/modules/shippo", obj{"enabled": true, "values": obj{"token": token}}).AssertInvalid("token")
	}
}

func TestManagersKeepBoxes(t *testing.T) {
	client := tests.New(t)
	manager := signIn(client, models.RoleManager)
	box := obj{"name": "Small box", "length": 8.25, "width": 6, "height": 4, "unit": "in", "weight_grams": 90}

	signIn(client, models.RoleFulfillment).PostJSON("/admin/settings/boxes", box).AssertForbidden()
	manager.PostJSON("/admin/settings/boxes", obj{"name": "Flat", "length": 8, "width": 6, "unit": "in"}).AssertInvalid("height")
	manager.WithoutRedirects().PostJSON("/admin/settings/boxes", box).AssertFound()
	client.AssertDatabaseHas("boxes", db.Values{"name": "Small box", "length": 8.25})
	manager.PutJSON("/admin/settings/locations/"+text(mainLocation(t, client.Context())), obj{"name": "Shop", "address": obj{"city": "Holland"}}).AssertInvalid("address")
}
