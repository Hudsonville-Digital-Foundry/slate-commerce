package feature_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

func (s *syncTest) orders() []models.Order {
	s.t.Helper()

	orders, err := model.Query[models.Order]().With("items", "customer").OrderBy("placed_at").Get(s.ctx)
	must(s.t, err)

	return orders
}

// ordersWork fails the test when a connection couldn't copy its orders.
func (s *syncTest) ordersWork() {
	s.t.Helper()
	s.healthy()

	connections, err := model.Query[models.SyncConnection]().Get(s.ctx)
	must(s.t, err)

	for _, c := range connections {
		if c.OrdersError != "" || c.OrdersBehind {
			s.t.Fatalf("%s has orders left: %s", c.Name, c.OrdersError)
		}
	}
}

func TestSyncCopiesOrdersFromShopify(t *testing.T) {
	s := newSync(t)
	mails := mailtest.New(s.client)
	mug := sell(t, s.ctx, "MUG", 1200, 10)
	v := s.shopify.add("Mug", "MUG", "12.00", 10).variants[0]
	s.shopify.order("#1001", "2024-03-01T10:00:00Z", "28.50", v)
	s.shopify.order("#1002", "2026-12-22T11:00:00Z", "28.50", v)
	shopify, slate := s.connect("shopify"), s.connect("slate")
	s.run()
	s.rule(slate, models.SyncTwoWays, connector.Stock)
	s.start(slate, shopify)
	s.run()
	s.ordersWork()

	orders := s.orders()
	s.want("orders", len(orders), 2)

	o := orders[0]
	s.want("where it came from", o.Origin+" "+o.ExternalNumber+", "+o.OriginPlace, "Shopify #1001, Online Store")
	s.want("the address in Shopify", o.ExternalURL, "https://my-shop.myshopify.com/admin/orders/5000")
	s.want("placed", o.PlacedAt.UTC().Format(time.RFC3339), "2024-03-01T10:00:00Z")
	s.want("statuses", o.PaymentStatus+" "+o.FulfillmentStatus, "paid unfulfilled")
	s.want("amounts", fmt.Sprint(o.Subtotal, o.DiscountTotal, o.ShippingTotal, o.TaxTotal, o.Total), "2400 200 500 150 2850")
	s.want("customer", *o.Customer.Email+" "+o.Customer.LastName, "ada@example.com Lovelace")
	s.want("item", fmt.Sprint(o.Items[0].Quantity, " ", o.Items[0].SKU, " ", *o.Items[0].VariantID == mug.ID), "2 MUG true")

	// The stock was right already, whatever was sold...
	onHand, committed := level(t, s.ctx, mug.ID)
	s.want("stock", fmt.Sprint(onHand, committed), "10 0")

	must(t, model.Update(s.ctx, &o, db.Values{"note": "Called about it"}))
	original := s.shopify.orders[0]
	original["updatedAt"], original["displayFulfillmentStatus"] = "2026-12-22T12:05:00Z", "FULFILLED"
	original["displayFinancialStatus"], original["totalRefundedSet"] = "PARTIALLY_REFUNDED", price("10.00")
	original["email"], original["note"] = nil, "Changed"
	s.shopify.orders = []obj{s.shopify.orders[1], original}
	s.run()
	s.ordersWork()

	orders = s.orders()
	s.want("orders", len(orders), 2)
	s.want("number", orders[0].Number, o.Number)
	s.want("statuses", orders[0].PaymentStatus+" "+orders[0].FulfillmentStatus, "partially_refunded fulfilled")
	s.want("refunded", orders[0].RefundedTotal, int64(1000))
	s.want("status", orders[0].Status, models.OrderCompleted)
	s.want("the same line", fmt.Sprint(orders[0].Items[0].ID, len(orders[0].Items)), fmt.Sprint(o.Items[0].ID, 1))
	s.want("what staff wrote", orders[0].Note, "Called about it")
	s.want("email", orders[0].Email, "ada@example.com")

	onHand, _ = level(t, s.ctx, mug.ID)
	s.want("stock", onHand, int64(10))
	mails.AssertNothingSent()
}

func TestSyncCopiesSalesFromLightspeed(t *testing.T) {
	s := newSync(t)
	s.lightspeed.add("Mug", "MUG", "12.00", 5)

	line := obj{
		"itemID": "1", "unitQuantity": "1", "unitPrice": "12", "calcLineDiscount": "2", "calcTransactionDiscount": "0", "calcTax1": "0.6", "calcTax2": "0",
		"Item": obj{"itemID": "1", "description": "Mug", "customSku": "MUG"},
	}
	sale := obj{
		"saleID": "31", "ticketNumber": "220000000031", "timeStamp": "2026-12-20T15:00:00+00:00", "completeTime": "2026-12-20T14:59:00+00:00",
		"completed": "true", "voided": "false", "shopID": "1", "calcDiscount": "2", "calcTax1": "0.6", "calcTax2": "0", "calcTotal": "10.6",
		"SaleLines": obj{"SaleLine": line},
		"Customer":  obj{"firstName": "Ada", "lastName": "Lovelace", "Contact": obj{"Emails": obj{"ContactEmail": obj{"address": "ada@example.com"}}, "Phones": ""}},
	}
	returned := obj{
		"saleID": "32", "ticketNumber": "220000000032", "timeStamp": "2026-12-21T15:00:00+00:00", "completed": "true", "voided": "false", "shopID": "1",
		"calcDiscount": "-2", "calcTax1": "-0.6", "calcTax2": "0", "calcTotal": "-10.6",
		"SaleLines": obj{"SaleLine": []obj{{"itemID": "1", "unitQuantity": "-1", "unitPrice": "12", "calcLineDiscount": "-2", "Item": obj{"description": "Mug"}}}},
	}
	noEmail := obj{
		"saleID": "33", "ticketNumber": "220000000033", "timeStamp": "2026-12-21T16:00:00+00:00", "completed": "true", "voided": "false", "shopID": "1", "calcTotal": "5",
		"Customer": obj{"firstName": "Grace", "lastName": "Hopper", "Contact": obj{"Emails": "", "Phones": obj{"ContactPhone": obj{"number": "(260) 555-0123"}}}},
	}
	s.lightspeed.sales = []obj{sale, returned, noEmail}
	s.connect("lightspeed")
	s.run()
	s.ordersWork()

	orders := s.orders()
	s.want("orders", len(orders), 3)
	s.want("a customer without an email", orders[2].Customer.LastName+" "+orders[2].Customer.Phone, "Hopper (260) 555-0123")
	s.want("where it came from", orders[0].Origin+" "+orders[0].ExternalNumber+", "+orders[0].OriginPlace, "Lightspeed R-Series #220000000031, Main Street")
	s.want("statuses", orders[0].PaymentStatus+" "+orders[0].FulfillmentStatus, "paid fulfilled")
	s.want("amounts", fmt.Sprint(orders[0].Subtotal, orders[0].Total, orders[0].Items[0].Total), "1200 1060 1000")
	s.want("customer", orders[0].Email, "ada@example.com")
	s.want("a return", fmt.Sprint(orders[1].Total, orders[1].Items[0].Quantity, orders[1].Items[0].Price), "-1060 1 -1200")

	sale["voided"], sale["timeStamp"] = "true", "2026-12-22T12:01:00+00:00"
	s.lightspeed.sales = []obj{returned, noEmail, sale}
	s.run()
	s.ordersWork()
	s.want("orders", len(s.orders()), 3)
	s.want("a voided sale", s.orders()[0].Status, "canceled")
}

func TestSyncCopiesOrdersFromWooCommerce(t *testing.T) {
	s := newSync(t)
	mug := s.woo.add("Mug", "MUG", "12.00", 5)
	order := func(id int, status, changed string) obj {
		return obj{
			"id": id, "number": strconv.Itoa(id), "status": status, "currency": "USD", "date_created_gmt": "2026-12-20T10:00:00", "date_modified_gmt": changed,
			"date_paid_gmt": "2026-12-20T10:01:00", "discount_total": "0.00", "shipping_total": "5.00", "total_tax": "1.00", "total": "33.00",
			"billing":    obj{"first_name": "Ada", "last_name": "Lovelace", "email": "ada@example.com", "address_1": "1 Main St", "city": "Detroit"},
			"line_items": []obj{{"name": "Mug &amp; saucer", "product_id": mug["id"], "variation_id": 0, "quantity": 2, "sku": "MUG", "subtotal": "24.00", "total": "24.00", "total_tax": "1.00"}},
			"fee_lines":  []obj{{"name": "Gift wrap", "total": "3.00", "total_tax": "0.00"}},
		}
	}

	failed := order(9, "failed", "2026-12-20T11:00:00")
	failed["date_paid_gmt"] = nil
	paid := order(10, "processing", "2026-12-20T12:00:00")
	s.woo.orders = []obj{failed, paid, order(11, "checkout-draft", "2026-12-20T13:00:00")}
	s.connect("woocommerce")
	s.run()
	s.ordersWork()

	orders := s.orders()
	s.want("orders", len(orders), 1)
	s.want("where it came from", orders[0].Origin+" "+orders[0].ExternalNumber, "WooCommerce #10")
	s.want("the address in WooCommerce", orders[0].ExternalURL, "https://woo.example.com/wp-admin/post.php?action=edit&post=10")
	s.want("statuses", orders[0].PaymentStatus+" "+orders[0].FulfillmentStatus, "paid unfulfilled")
	s.want("subtotal", orders[0].Subtotal, int64(2700))
	s.want("items", orders[0].Items[0].Title+", "+orders[0].Items[1].Title, "Mug & saucer, Gift wrap")

	paid["status"], paid["date_modified_gmt"] = "refunded", "2026-12-22T12:01:00"
	s.woo.orders = []obj{failed, paid}
	s.run()
	s.ordersWork()
	s.want("statuses", s.orders()[0].PaymentStatus, "refunded")
}

func TestSyncKeepsStockGoingWhenOrdersCannotBeRead(t *testing.T) {
	s := newSync(t)
	v := s.shopify.add("Mug", "MUG", "12.00", 10).variants[0]
	s.shopify.order("#1001", "2026-12-22T11:00:00Z", "28.50", v)
	s.shopify.before = func(query string) httpclienttest.Answer {
		if !strings.Contains(query, "orders(first") {
			return nil
		}

		return httpclienttest.JSON(obj{"data": obj{"orders": nil}, "errors": []obj{{"message": "Access denied for orders field.", "extensions": obj{"code": "ACCESS_DENIED"}}}})
	}
	shopify := s.connect("shopify")
	s.run()
	s.healthy()

	if got := s.reload(shopify).OrdersError; !strings.Contains(got, "read_orders") {
		t.Errorf("the reason is %q", got)
	}

	products, err := model.Query[models.SyncProduct]().Count(s.ctx)
	must(t, err)
	s.want("products", products, 1)

	s.shopify.before = nil
	s.run()
	s.ordersWork()
	s.want("orders", len(s.orders()), 1)
}

func TestSyncCopiesALongHistoryInParts(t *testing.T) {
	s := newSync(t)
	v := s.shopify.add("Mug", "MUG", "12.00", 10).variants[0]
	for i := range 4 {
		s.shopify.order("#"+strconv.Itoa(1001+i), fmt.Sprintf("2025-01-0%dT10:00:00Z", i+1), "28.50", v)
	}

	// Every page takes twenty seconds...
	s.shopify.before = func(query string) httpclienttest.Answer {
		if strings.Contains(query, "orders(first") {
			s.client.Travel(20 * time.Second)
		}

		return nil
	}

	shopify := s.connect("shopify")
	must(t, s.client.Tick("sync-1"))
	s.want("orders after one job", len(s.orders()), 2)
	s.want("more to copy", s.reload(shopify).OrdersBehind, true)

	for range 3 {
		must(t, s.client.Tick("sync-1"))
	}
	s.ordersWork()
	s.want("orders", len(s.orders()), 4)
}

func TestSyncTakesOverImportedOrders(t *testing.T) {
	s := newSync(t)
	v := s.shopify.add("Mug", "MUG", "12.00", 10).variants[0]
	s.shopify.order("#1001", "2026-12-20T11:00:00Z", "28.50", v)

	imported := models.Order{
		Number: "1001", Token: "token", Source: models.SourceImport, ExternalID: new("#1001"), Currency: "USD",
		Status: models.OrderOpen, PaymentStatus: models.PaymentPaid, FulfillmentStatus: models.Unfulfilled, PlacedAt: time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC),
	}
	must(t, model.Create(s.ctx, &imported))
	s.connect("shopify")
	s.run()
	s.ordersWork()

	orders := s.orders()
	s.want("orders", len(orders), 1)
	s.want("the order", fmt.Sprint(orders[0].ID == imported.ID, " ", orders[0].Number, " ", orders[0].Origin, " ", orders[0].Total), "true 1001 Shopify 2850")
}

func TestSyncedOrdersAreSentWhereTheyWereMade(t *testing.T) {
	s := newSync(t)
	v := s.shopify.add("Mug", "MUG", "12.00", 10).variants[0]
	s.shopify.order("#1001", "2026-12-20T11:00:00Z", "28.50", v)
	shopify := s.connect("shopify")
	s.run()

	owner := signIn(s.client, models.RoleOwner)
	path := "/admin/orders/" + strconv.FormatInt(s.orders()[0].ID, 10)
	owner.Get(path).AssertInertia("Admin/Orders/Show").AssertProp("order.origin", "Shopify").AssertProp("order.external_number", "#1001")
	owner.PostJSON(path+"/fulfillments", obj{}).AssertInvalid("order")
	owner.Get("/admin/orders?search=%231001").AssertProp("orders.data.0.origin", "Shopify")

	// A new name shows up everywhere, and orders outlive the connection...
	_, err := syncing.Configure(s.ctx, s.reload(shopify), "Web shop", nil)
	must(t, err)
	must(t, syncing.Remove(s.ctx, s.reload(shopify)))
	s.want("where it came from", s.orders()[0].Origin, "Web shop")

	again := s.connect("shopify")
	owner.PutJSON(syncPath(again)+"/switches", obj{"orders": false}).AssertOK()
	s.shopify.order("#1002", "2026-12-22T12:00:00Z", "28.50", v)
	s.run()
	s.want("orders", len(s.orders()), 1)

	owner.PutJSON(syncPath(again)+"/switches", obj{"orders": true}).AssertOK()
	s.run()
	s.ordersWork()
	s.want("orders", len(s.orders()), 2)
}

func TestSyncMakesSlateTheCenter(t *testing.T) {
	s := newSync(t)
	for i := range 30 {
		s.shopify.add("Mug", "MUG-"+strconv.Itoa(i), "12.00", 4)
	}
	owner := signIn(s.client, models.RoleOwner)
	owner.PostJSON("/admin/sync/connections", obj{"connector": "shopify", "settings": obj{"shop": "my-shop.myshopify.com", "client_id": "id", "client_secret": "secret"}})
	for range 5 {
		s.run()
	}
	s.ordersWork()

	mug := slateVariant(t, s.ctx, "MUG-7")
	onHand, _ := level(t, s.ctx, mug.ID)
	s.want("price and stock in Slate", fmt.Sprint(mug.Price, " ", onHand, " ", mug.Product.Status), "1200 4 active")

	products, err := model.Query[models.Product]().Count(s.ctx)
	must(t, err)
	s.want("products in Slate", products, 30)

	locations, err := model.Query[models.Location]().OrderBy("id").Pluck[string](s.ctx, "name")
	must(t, err)
	s.want("locations in Slate", strings.Join(locations, ", "), "Main Street, Depot")

	// What Slate says goes, once it may change Shopify...
	must(t, model.Update(s.ctx, &mug, db.Values{"price": 1500}))
	must(t, model.Update(s.ctx, mug.Product, db.Values{"updated_at": time.Now().AddDate(1, 0, 0)}))
	s.client.Travel(7 * time.Hour)
	s.run()
	s.want("price in Shopify", s.shopify.sku("MUG-7").price, "12.00")

	shopify, err := model.Query[models.SyncConnection]().WhereEq("connector", "shopify").First(s.ctx)
	must(t, err)
	s.start(shopify)
	s.run()
	s.want("price in Shopify", s.shopify.sku("MUG-7").price, "15.00")

	// The rules are only set for the first one...
	owner.PostJSON("/admin/sync/connections", obj{"connector": "woocommerce", "settings": obj{"site": "https://woo.example.com", "key": "ck", "secret": "cs"}})
	connections, err := model.Query[models.SyncConnection]().Count(s.ctx)
	must(t, err)
	s.want("connections", connections, 3)
}

func TestSyncAddsNoLocationsToAStockedStore(t *testing.T) {
	s := newSync(t)
	s.shopify.add("Mug", "MUG", "12.00", 4)
	owner := signIn(s.client, models.RoleOwner)
	mug := sell(t, s.ctx, "Mug", 1200, 9)

	before, err := model.Query[models.Location]().Count(s.ctx)
	must(t, err)

	owner.PostJSON("/admin/sync/connections", obj{"connector": "shopify", "settings": obj{"shop": "my-shop.myshopify.com", "client_id": "id", "client_secret": "secret"}})
	for range 5 {
		s.run()
	}

	after, err := model.Query[models.Location]().Count(s.ctx)
	must(t, err)
	s.want("locations in Slate", after, before)

	onHand, _ := level(t, s.ctx, mug.ID)
	s.want("stock in Slate", onHand, int64(9))
}
