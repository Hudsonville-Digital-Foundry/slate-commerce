package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// fakeSquare answers like Square does, with one location and what a test puts in it.
type fakeSquare struct {
	*httpclienttest.Fake

	items, counts, changes, sales []obj
	upserts, sent                 []obj
	nextID                        int
}

func newSquare(client *laraveltest.Client) *fakeSquare {
	f := &fakeSquare{Fake: httpclienttest.New(client).PreventStrayRequests()}

	f.Respond("/v2/locations", httpclienttest.JSON(obj{"locations": []obj{
		{"id": "L1", "name": "Shop floor", "status": "ACTIVE", "currency": "USD"},
		{"id": "L0", "name": "Closed", "status": "INACTIVE", "currency": "USD"},
	}}))
	f.answer("/v2/catalog/list*", func(obj) obj { return obj{"objects": f.items} })
	f.answer("/v2/inventory/counts/batch-retrieve", func(obj) obj { return obj{"counts": f.counts} })
	f.answer("/v2/inventory/changes/batch-retrieve", func(obj) obj { return obj{"changes": f.changes} })
	f.answer("/v2/orders/search", func(obj) obj { return obj{"orders": f.sales} })
	f.answer("/v2/inventory/changes/batch-create", func(body obj) obj {
		for _, change := range body["changes"].([]any) {
			f.sent = append(f.sent, change.(obj))
		}

		return obj{}
	})
	f.answer("/v2/catalog/batch-retrieve", func(body obj) obj {
		found := []obj{}
		for _, item := range f.items {
			if item["id"] == body["object_ids"].([]any)[0] {
				found = append(found, item)
			}
		}

		return obj{"objects": found}
	})
	f.answer("/v2/catalog/batch-upsert", func(body obj) obj {
		item := body["batches"].([]any)[0].(obj)["objects"].([]any)[0].(obj)
		f.upserts = append(f.upserts, item)

		mappings := []obj{}
		for _, id := range append([]any{item["id"]}, variationIDs(item)...) {
			if strings.HasPrefix(id.(string), "#") {
				f.nextID++
				mappings = append(mappings, obj{"client_object_id": id, "object_id": fmt.Sprintf("NEW%d", f.nextID)})
			}
		}

		return obj{"id_mappings": mappings}
	})

	return f
}

func variationIDs(item obj) []any {
	var ids []any
	for _, v := range item["item_data"].(obj)["variations"].([]any) {
		ids = append(ids, v.(obj)["id"])
	}

	return ids
}

func (f *fakeSquare) answer(path string, with func(body obj) obj) {
	f.Respond(path, httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		return httpclienttest.JSON(with(req.Data()))
	}))
}

func squareItem(id, name, sku string, price int64) obj {
	return obj{"id": id, "type": "ITEM", "version": 7, "item_data": obj{
		"name": name, "tax_ids": []string{"TAX"},
		"variations": []obj{{"id": id + "-V", "type": "ITEM_VARIATION", "version": 8, "item_variation_data": obj{
			"name": "Regular", "sku": sku, "price_money": obj{"amount": price, "currency": "USD"},
		}}},
	}}
}

func deliverEvents(t testing.TB, client *laraveltest.Client) {
	t.Helper()
	must(t, client.Tick("deliver-events"))
}

func connectSquare(t testing.TB, client *laraveltest.Client, firstCounts string) {
	t.Helper()
	enable(t, client.Context(), "square", module.Settings{
		"access_token": "token", "environment": "sandbox", "first_counts": firstCounts, "webhook_key": "hook",
	})
	must(t, client.Tick("module:square:sync"))
}

func TestSquareIsConnectedBySKU(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	square := newSquare(client)
	square.items = []obj{squareItem("I1", "Old shirt name", "shirt", 900), squareItem("I2", "Mug", "mug", 1200)}
	square.counts = []obj{
		{"catalog_object_id": "I1-V", "location_id": "L1", "state": "IN_STOCK", "quantity": "7"},
		{"catalog_object_id": "I2-V", "location_id": "L1", "state": "IN_STOCK", "quantity": "3"},
	}
	shirt := sell(t, ctx, "Shirt", 1000, 5)
	hat := sell(t, ctx, "Hat", 500, 2)
	connectSquare(t, client, "square")

	if onHand, _ := level(t, ctx, shirt.ID); onHand != 7 {
		t.Fatalf("Square counted 7 shirts, and Slate has %d", onHand)
	}

	// What only Square had becomes a draft with its stock...
	mug, err := model.Query[models.Product]().WhereEq("handle", "mug").With("variants").First(ctx)
	must(t, err)
	if mug.Status != models.ProductDraft || mug.Variants[0].Price != 1200 {
		t.Fatalf("mug: %+v", mug)
	}
	if onHand, _ := level(t, ctx, mug.Variants[0].ID); onHand != 3 {
		t.Fatalf("%d mugs", onHand)
	}

	// Slate's products are written over Square's, without losing what only Square knows...
	if len(square.upserts) != 2 {
		t.Fatalf("%d upserts", len(square.upserts))
	}
	data := square.upserts[0]["item_data"].(obj)
	if data["name"] != "Shirt" || data["tax_ids"] == nil || square.upserts[0]["version"] == nil {
		t.Fatalf("shirt sent as %v", square.upserts[0])
	}

	// ...and what only Slate had is created with its count.
	links, err := module.Links(ctx, "square", "variation")
	must(t, err)
	if links["I1-V"] != shirt.ID || links["NEW2"] != hat.ID {
		t.Fatalf("links: %v", links)
	}
	if len(square.sent) != 1 || square.sent[0]["physical_count"].(obj)["quantity"] != "2" {
		t.Fatalf("counts sent: %v", square.sent)
	}
}

func TestStockMovesBothWaysWithSquare(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	square := newSquare(client)
	square.items = []obj{squareItem("I1", "Shirt", "shirt", 1000)}
	square.counts = []obj{{"catalog_object_id": "I1-V", "location_id": "L1", "state": "IN_STOCK", "quantity": "10"}}
	shirt := sell(t, ctx, "Shirt", 1000, 0)
	connectSquare(t, client, "square")
	deliverEvents(t, client)
	if len(square.sent) != 0 {
		t.Fatalf("the first count was sent back: %v", square.sent)
	}

	// An online order is sent as a change, and isn't applied again when Square lists it...
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	pay(client, place(t, client, newCart(t, client, shirt.ID, 2), 2000), "yes")
	deliverEvents(t, client)

	if len(square.sent) != 1 {
		t.Fatalf("sent %v", square.sent)
	}
	adjustment := square.sent[0]["adjustment"].(obj)
	if adjustment["quantity"] != "2" || adjustment["to_state"] != "SOLD" || adjustment["location_id"] != "L1" {
		t.Fatalf("sent %v", adjustment)
	}

	own := obj{"id": "C1"}
	for key, value := range adjustment {
		own[key] = value
	}
	square.changes = []obj{
		{"type": "ADJUSTMENT", "adjustment": own},
		{"type": "ADJUSTMENT", "adjustment": obj{"id": "C2", "catalog_object_id": "I1-V", "location_id": "L1", "from_state": "IN_STOCK", "to_state": "SOLD", "quantity": "3"}},
	}
	must(t, client.Tick("module:square:sync"))
	must(t, client.Tick("module:square:sync"))

	if onHand, committed := level(t, ctx, shirt.ID); onHand != 7 || committed != 2 {
		t.Fatalf("%d on hand, %d committed", onHand, committed)
	}

	// Sales in person don't travel back to Square...
	deliverEvents(t, client)
	if len(square.sent) != 1 {
		t.Fatalf("sent %v", square.sent)
	}

	// A count in Square is about what can still be sold...
	square.changes = append(square.changes, obj{"type": "PHYSICAL_COUNT", "physical_count": obj{
		"id": "C3", "catalog_object_id": "I1-V", "location_id": "L1", "state": "IN_STOCK", "quantity": "4",
	}})
	must(t, client.Tick("module:square:sync"))
	if onHand, _ := level(t, ctx, shirt.ID); onHand != 6 {
		t.Fatalf("%d on hand after counting", onHand)
	}
}

func TestSquareSalesAreListedOnce(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	square := newSquare(client)
	connectSquare(t, client, "square")

	square.sales = []obj{{
		"id": "S1", "location_id": "L1", "closed_at": time.Now().UTC().Format(time.RFC3339),
		"total_money": obj{"amount": 1060, "currency": "USD"}, "total_tax_money": obj{"amount": 60, "currency": "USD"},
		"line_items": []obj{{"name": "Coffee", "quantity": "1", "base_price_money": obj{"amount": 1000}, "total_money": obj{"amount": 1060}}},
	}}
	must(t, client.Tick("module:square:sync"))
	must(t, client.Tick("module:square:sync"))

	client.AssertDatabaseCount("orders", 1)
	order := onlyOrder(t, ctx)
	if order.Source != "square" || order.Total != 1060 || order.Subtotal != 1000 || len(order.Items) != 1 {
		t.Fatalf("order: %+v", order)
	}
}

func squareSale(id string, total, tip int64) obj {
	return obj{
		"id": id, "location_id": "L1", "closed_at": time.Now().UTC().Format(time.RFC3339),
		"total_money": obj{"amount": total + tip, "currency": "USD"}, "total_tip_money": obj{"amount": tip, "currency": "USD"},
		"line_items": []obj{{
			"uid": id + "-1", "name": "Boxcar kit", "quantity": "2", "base_price_money": obj{"amount": total / 2}, "total_money": obj{"amount": total},
		}},
	}
}

func squareRefund(id, saleID, status string, amount, tip int64, items ...obj) obj {
	return obj{
		"id": id, "location_id": "L1", "created_at": time.Now().UTC().Format(time.RFC3339),
		"returns": []obj{{
			"source_order_id": saleID, "return_line_items": items,
			"return_amounts": obj{"total_money": obj{"amount": amount + tip}, "tip_money": obj{"amount": tip}},
		}},
		"refunds": []obj{{"reason": "Broken part", "status": status, "amount_money": obj{"amount": amount + tip}}},
	}
}

func TestSquareTipsAreNotSales(t *testing.T) {
	client := tests.New(t)
	square := newSquare(client)
	connectSquare(t, client, "square")

	square.sales = []obj{squareSale("S1", 4000, 600)}
	must(t, client.Tick("module:square:sync"))

	order := onlyOrder(t, client.Context())
	if order.Total != 4000 || order.Subtotal != 4000 || order.TipTotal != 600 {
		t.Fatalf("order: %+v", order)
	}
}

func TestSquareRefundsReachTheirSale(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	square := newSquare(client)
	connectSquare(t, client, "square")

	refunded := func(total int64, status string, returned int64) {
		t.Helper()
		must(t, client.Tick("module:square:sync"))
		must(t, client.Tick("module:square:sync"))

		order := onlyOrder(t, ctx)
		if order.RefundedTotal != total || order.PaymentStatus != status || order.Items[0].ReturnedQuantity != returned {
			t.Fatalf("refunded %d, %s, %d returned", order.RefundedTotal, order.PaymentStatus, order.Items[0].ReturnedQuantity)
		}
	}

	// Square may list a refund before its sale, and one of an item before one of an amount...
	partly := squareRefund("R1", "S1", "PENDING", 2000, 0, obj{"source_line_item_uid": "S1-1", "quantity": "1"})
	square.sales = []obj{partly, squareSale("S1", 4000, 600)}
	refunded(2000, models.PaymentPartiallyRefunded, 1)

	square.sales = append(square.sales, squareRefund("R2", "S1", "APPROVED", 2000, 600, obj{"quantity": "1"}))
	refunded(4000, models.PaymentRefunded, 1)
	client.AssertDatabaseCount("refunds", 2)
	client.AssertDatabaseHas("refunds", db.Values{"amount": 2000, "reason": "Broken part", "status": "succeeded"})

	// A bank can still turn a refund down.
	partly["refunds"].([]obj)[0]["status"] = "FAILED"
	refunded(2000, models.PaymentPartiallyRefunded, 0)
}

func TestSquareExchangesAreARefundAndASale(t *testing.T) {
	client := tests.New(t)
	square := newSquare(client)
	connectSquare(t, client, "square")

	exchange := squareSale("S2", 1000, 0)
	exchange["returns"] = squareRefund("", "S1", "APPROVED", 4000, 0, obj{"source_line_item_uid": "S1-1", "quantity": "2"})["returns"]
	square.sales = []obj{squareSale("S1", 4000, 0), exchange}
	must(t, client.Tick("module:square:sync"))

	client.AssertDatabaseCount("orders", 2)
	client.AssertDatabaseHas("orders", db.Values{"external_id": "S1", "refunded_total": 4000})
	client.AssertDatabaseHas("orders", db.Values{"external_id": "S2", "total": 1000, "refunded_total": 0})
}

func TestSquareLeavesOutWhatWasSoldBeforeItWasConnected(t *testing.T) {
	client := tests.New(t)
	square := newSquare(client)
	connectSquare(t, client, "square")

	old := squareSale("S0", 4000, 0)
	old["closed_at"] = time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339)
	square.sales = []obj{old, squareRefund("R1", "S0", "APPROVED", 4000, 0)}
	must(t, client.Tick("module:square:sync"))

	client.AssertDatabaseEmpty("orders")
	client.AssertDatabaseEmpty("refunds")
}

func TestSquareListsDifferencesWithoutChangingStock(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	square := newSquare(client)
	square.items = []obj{squareItem("I1", "Shirt", "shirt", 1000)}
	square.counts = []obj{{"catalog_object_id": "I1-V", "location_id": "L1", "state": "IN_STOCK", "quantity": "10"}}
	shirt := sell(t, ctx, "Shirt", 1000, 0)
	connectSquare(t, client, "square")
	deliverEvents(t, client)

	square.counts[0]["quantity"] = "9"
	must(t, client.Tick("module:square:reconcile"))
	client.AssertDatabaseCount("sync_issues", 1)
	if onHand, _ := level(t, ctx, shirt.ID); onHand != 10 {
		t.Fatalf("%d on hand", onHand)
	}

	square.counts[0]["quantity"] = "10"
	must(t, client.Tick("module:square:reconcile"))
	client.AssertDatabaseEmpty("sync_issues")
}

func TestSquareWebhooksMustBeSigned(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	square := newSquare(client)
	square.items = []obj{squareItem("I1", "Shirt", "shirt", 1000)}
	shirt := sell(t, ctx, "Shirt", 1000, 5)
	connectSquare(t, client, "slate")
	square.changes = []obj{{"type": "ADJUSTMENT", "adjustment": obj{"id": "C1", "catalog_object_id": "I1-V", "location_id": "L1", "from_state": "IN_STOCK", "to_state": "SOLD", "quantity": "1"}}}

	body := obj{"type": "inventory.count.updated"}
	client.PostJSON("/api/webhooks/square", body).AssertForbidden()

	raw, err := json.Marshal(body)
	must(t, err)
	mac := hmac.New(sha256.New, []byte("hook"))
	mac.Write([]byte("http://localhost:8000/api/webhooks/square"))
	mac.Write(raw)
	client.WithHeader("X-Square-Hmacsha256-Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil))).
		PostJSON("/api/webhooks/square", json.RawMessage(raw)).AssertNoContent()

	if onHand, _ := level(t, ctx, shirt.ID); onHand != 4 {
		t.Fatalf("%d on hand", onHand)
	}
}

func TestProductChangesReachSquare(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	square := newSquare(client)
	square.items = []obj{squareItem("I1", "Shirt", "shirt", 1000)}
	shirt := sell(t, ctx, "Shirt", 1000, 5)
	connectSquare(t, client, "slate")
	deliverEvents(t, client)
	square.upserts = nil

	product, err := model.Query[models.Product]().With("variants", "media", "collections").Find(ctx, shirt.ProductID)
	must(t, err)
	input := catalog.Describe(product)
	input.Variants[0].Price = 1500
	_, err = catalog.Save(ctx, input)
	must(t, err)
	deliverEvents(t, client)

	if len(square.upserts) != 1 {
		t.Fatalf("%d upserts", len(square.upserts))
	}
	variation := square.upserts[0]["item_data"].(obj)["variations"].([]any)[0].(obj)["item_variation_data"].(obj)
	if variation["price_money"].(obj)["amount"] != float64(1500) {
		t.Fatalf("sent %v", variation)
	}

	// Deleting a product keeps it in Square, and its stock stops moving...
	must(t, catalog.Delete(ctx, product))
	deliverEvents(t, client)
	client.AssertDatabaseMissing("external_links", db.Values{"kind": "variation"})
}

func TestSquareMustSellInTheSameCurrency(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"STORE_CURRENCY": "CAD"}))
	newSquare(client)
	signIn(client, models.RoleOwner).
		PutJSON("/admin/modules/square", obj{"enabled": true, "values": obj{"access_token": "t"}}).
		AssertInvalidMessage("access_token", "Square sells in USD, but this store sells in CAD.")
}
