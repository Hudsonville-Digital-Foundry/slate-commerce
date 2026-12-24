package feature_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

type list = []any

// oldShop answers like a small WooCommerce store. Tests change what it has.
type oldShop struct {
	currency   string
	categories list
	products   list
	variations list
	customers  list
	orders     list
	coupons    list
	reviews    list
}

func newOldShop(client *laraveltest.Client) *oldShop {
	shop := &oldShop{
		currency: "USD",
		categories: list{
			obj{"id": 1, "slug": "uncategorized", "name": "Uncategorized"},
			obj{"id": 2, "slug": "home", "name": "Home &amp; garden", "parent": 0, "description": "<p>For the house</p>"},
			obj{"id": 3, "slug": "kitchen", "name": "Kitchen", "parent": 2},
		},
		products: list{
			obj{
				"id": 10, "name": "Mug &amp; saucer", "slug": "mug", "type": "simple", "status": "publish", "short_description": "<p>Short</p>",
				"description": "<p>Long</p>", "sku": "MUG", "global_unique_id": "012345678905", "regular_price": "20.00", "sale_price": "15.5", "on_sale": true,
				"date_on_sale_to_gmt": nil, "manage_stock": true, "stock_quantity": 7, "backorders": "no", "tax_status": "taxable", "tax_class": "",
				"images":     list{obj{"id": 1, "src": "https://woo.example.com/mug.jpg", "alt": "A mug"}},
				"categories": list{obj{"id": 3, "name": "Kitchen"}}, "tags": list{obj{"id": 1, "name": "gift"}}, "brands": list{obj{"id": 1, "name": "Acme"}},
				"attributes": list{obj{"id": 0, "name": "Material", "options": list{"Clay", "Glaze"}, "variation": false}},
				"meta_data":  list{obj{"key": "_yoast_wpseo_title", "value": "Best mug"}, obj{"key": "_yoast_wpseo_metadesc", "value": "%%excerpt%%"}, obj{"key": "x", "value": obj{"a": 1}}},
			},
			obj{
				"id": 11, "name": "Shirt", "slug": "big_shirt", "permalink": "https://woo.example.com/product/big_shirt/", "type": "variable", "status": "publish", "sku": "SHIRT", "manage_stock": false, "tax_status": "taxable",
				"weight": "0.5", "images": list{obj{"id": 2, "src": "https://woo.example.com/shirt.jpg"}},
				"attributes": list{
					obj{"id": 1, "name": "Size", "options": list{"S", "L"}, "variation": true},
					obj{"id": 2, "name": "Color", "options": list{"Red", "Blue"}, "variation": true},
				},
			},
			obj{"id": 12, "name": "Tickets", "slug": "tickets", "type": "grouped", "status": "publish"},
			obj{"id": 13, "name": "Idea", "slug": "", "type": "simple", "status": "draft", "regular_price": "", "manage_stock": false, "stock_status": "instock"},
			obj{
				"id": 14, "name": "Pattern", "slug": "pattern", "type": "simple", "status": "publish", "regular_price": "5", "virtual": true, "downloadable": true, "download_limit": 3,
				"downloads": list{
					obj{"id": "a", "name": "Pattern", "file": "https://woo.example.com/files/pattern.pdf"},
					obj{"id": "b", "name": "Extra", "file": "https://woo.example.com/files/protected.pdf"},
					obj{"id": "c", "name": "Video", "file": "[s3 file=video.mp4]"},
				},
			},
		},
		variations: list{
			obj{
				"id": 20, "status": "publish", "sku": "SHIRT-S-RED", "regular_price": "30", "manage_stock": true, "stock_quantity": 2, "backorders": "no",
				"attributes": list{obj{"name": "Size", "option": "s"}, obj{"name": "Color", "option": "Red"}}, "tax_status": "taxable",
				"weight": "0.75", "image": obj{"id": 3, "src": "https://woo.example.com/red.jpg", "alt": "In red"},
			},
			// Any size in blue...
			obj{
				"id": 21, "status": "publish", "sku": "SHIRT", "regular_price": "32", "manage_stock": false, "stock_status": "outofstock",
				"attributes": list{obj{"name": "Color", "option": "Blue"}}, "tax_status": "none",
			},
			obj{"id": 22, "status": "private", "sku": "OLD", "regular_price": "1", "attributes": list{obj{"name": "Size", "option": "L"}, obj{"name": "Color", "option": "Red"}}},
		},
		customers: list{
			obj{
				"id": 5, "email": "Ada@Example.com", "first_name": "Ada", "last_name": "Lovelace",
				"billing":  obj{"phone": "555", "address_1": "1 Bill St", "city": "Holland", "state": "MI", "postcode": "49423", "country": "US"},
				"shipping": obj{"first_name": "", "address_1": "", "city": ""},
			},
		},
		orders: list{
			obj{
				"id": 100, "number": "1100", "status": "processing", "currency": "USD", "date_created_gmt": "2026-10-01T12:00:00", "date_paid_gmt": "2026-10-01T12:01:00",
				"discount_total": "2.00", "shipping_total": "5.00", "total_tax": "1.20", "total": "27.20",
				"billing":    obj{"email": "guest@example.com", "first_name": "Gus", "address_1": "2 Guest St", "city": "Zeeland", "country": "US"},
				"shipping":   obj{"address_1": ""},
				"line_items": list{obj{"name": "Mug &amp; saucer", "product_id": 10, "quantity": 2, "sku": "MUG", "subtotal": "20.00", "total": "18.00", "total_tax": "1.20"}},
				"fee_lines":  list{obj{"name": "Gift wrap", "total": "5.00", "total_tax": "0.00"}}, "coupon_lines": list{obj{"code": "tenoff", "discount": "1.50"}, obj{"code": "extra", "discount": "0.50"}},
				"shipping_lines": list{obj{"method_title": "Flat rate"}}, "refunds": list{obj{"id": 1, "total": "-3.00"}}, "date_modified_gmt": "2026-10-02T12:00:00",
			},
			obj{"id": 101, "number": "1101", "status": "failed", "currency": "USD", "total": "5.00", "billing": obj{"email": "x@example.com"}},
		},
		coupons: list{
			obj{"id": 1, "code": "tenoff", "amount": "10.00", "discount_type": "percent", "status": "publish", "usage_count": 3, "minimum_amount": "25.00", "date_expires_gmt": "2099-01-01T00:00:00"},
			obj{"id": 2, "code": "mugs", "amount": "5.00", "discount_type": "fixed_cart", "status": "publish", "product_ids": list{10}},
		},
		reviews: list{
			obj{
				"id": 7, "date_created_gmt": "2026-05-01T12:00:00", "product_id": 10, "product_name": "Mug &amp; saucer", "status": "approved", "reviewer": "Ada L",
				"reviewer_email": "ada@example.com", "review": "<p>Sturdy &amp; warm.<br />Love it.</p>\n", "rating": 5, "verified": true,
			},
			obj{"id": 8, "product_id": 10, "product_name": "Mug &amp; saucer", "reviewer": "Ada L", "reviewer_email": "ada@example.com", "review": "Again", "rating": 4},
			obj{"id": 9, "product_id": 10, "product_name": "Mug &amp; saucer", "reviewer": "Al", "reviewer_email": "al@example.com", "review": "How big is it?", "rating": 0},
		},
	}

	httpclienttest.New(client).PreventStrayRequests().
		Respond("woo.example.com/*", httpclienttest.AnswerFunc(shop.answer))

	return shop
}

func (s *oldShop) answer(req *httpclienttest.Request) httpclienttest.Answer {
	path, _ := query(req)
	if req.Method != http.MethodGet {
		panic("the import changed the old store: " + req.Method + " " + path)
	}

	answers := map[string]any{
		"/settings/general/woocommerce_currency":       obj{"value": s.currency},
		"/settings/tax/woocommerce_prices_include_tax": obj{"value": "yes"},
		"/settings/products/woocommerce_weight_unit":   obj{"value": "lbs"},
		"/products/categories":                         s.categories,
		"/products":                                    s.products,
		"/products/11/variations":                      s.variations,
		"/customers":                                   s.customers,
		"/orders":                                      s.orders,
		"/coupons":                                     s.coupons,
		"/products/reviews":                            s.reviews,
	}

	switch {
	case strings.HasSuffix(path, ".jpg"):
		return httpclienttest.Text("a picture of "+path).WithHeader("Content-Type", "image/jpeg")
	case path == "/files/pattern.pdf":
		return httpclienttest.Text("a pattern").WithHeader("Content-Type", "application/pdf")
	case path == "/files/protected.pdf":
		return httpclienttest.Status(http.StatusForbidden)
	}

	answer, ok := answers[strings.TrimPrefix(path, "/wp-json/wc/v3")]
	if !ok {
		panic("the old store doesn't know " + path)
	}

	return httpclienttest.JSON(answer)
}

var everything = importer.Source{Site: "https://woo.example.com", Key: "ck_1", Secret: "cs_1", Parts: importer.WooCommerceParts}

func importShop(t testing.TB, ctx context.Context) models.Import {
	t.Helper()
	result, err := importer.RunWooCommerce(ctx, everything)
	must(t, err)

	return result
}

func TestAStoreIsImportedFromWooCommerce(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": t.TempDir()}))
	ctx := client.Context()
	newOldShop(client)

	result := importShop(t, ctx)
	if result.Status != models.ImportFinished || result.Skipped != 3 || result.Credentials != nil {
		t.Fatalf("result: %+v", result)
	}
	for _, part := range []string{"Prices in WooCommerce include tax", "Tickets was skipped", "Coupon mugs was skipped"} {
		if !slices.ContainsFunc(result.Problems.V, func(p string) bool { return strings.HasPrefix(p, part) }) {
			t.Fatalf("no %q in %q", part, result.Problems.V)
		}
	}

	mug := productByHandle(t, ctx, "mug")
	if mug.Title != "Mug & saucer" || mug.Description != "<p>Short</p>\n<p>Long</p>" || mug.Vendor != "Acme" || mug.SEOTitle != "Best mug" || mug.SEODescription != "" || mug.Metafields.V["attributes.material"] != "Clay, Glaze" {
		t.Fatalf("mug: %+v", mug)
	}
	if !strings.HasPrefix(mug.Media[0].URL, "/storage/products/") || mug.Media[0].Alt != "A mug" {
		t.Fatalf("image: %+v", mug.Media)
	}
	// It is also in the category above its own, as in WooCommerce...
	if len(mug.Collections) != 2 {
		t.Fatalf("collections: %+v", mug.Collections)
	}
	client.AssertDatabaseHas("collections", db.Values{"handle": "home", "title": "Home & garden"})
	client.AssertDatabaseMissing("collections", db.Values{"handle": "uncategorized"})
	client.AssertDatabaseHas("variants", db.Values{"sku": "MUG", "barcode": "012345678905", "price": 1550, "compare_at_price": 2000})
	client.AssertDatabaseHas("inventory_levels", db.Values{"variant_id": mug.Variants[0].ID, "on_hand": 7})

	shirt := productByHandle(t, ctx, "big-shirt")
	titles := map[string]models.Variant{}
	for _, v := range shirt.Variants {
		titles[v.Title] = v
	}
	if len(titles) != 3 || titles["S / Red"].SKU != "SHIRT-S-RED" || titles["S / Blue"].SKU != "" || titles["L / Blue"].Price != 3200 || titles["L / Blue"].Taxable || !titles["L / Blue"].TrackInventory {
		t.Fatalf("shirt: %+v", shirt.Variants)
	}
	if titles["S / Red"].WeightGrams != 340 || titles["S / Blue"].WeightGrams != 227 || len(shirt.Media) != 2 {
		t.Fatalf("weights or images: %+v", shirt)
	}
	// The image stays the variant's own after it is copied...
	if own := shirt.ImageOf(titles["S / Red"]); own == nil || own.Alt != "In red" || strings.Contains(own.URL, "woo.example.com") {
		t.Fatalf("image: %+v", own)
	}
	client.AssertDatabaseHas("redirects", db.Values{"path": "/product/big_shirt", "target": "/product/big-shirt"})
	if idea := productByHandle(t, ctx, "idea-13"); idea.Status != models.ProductDraft {
		t.Fatalf("idea: %+v", idea)
	}

	ada, err := model.Query[models.Customer]().With("addresses").WhereEq("email", "ada@example.com").First(ctx)
	must(t, err)
	if ada.FirstName != "Ada" || len(ada.Addresses) != 1 || !ada.Addresses[0].IsDefault || ada.Addresses[0].Address1 != "1 Bill St" || ada.Addresses[0].Region != "MI" {
		t.Fatalf("ada: %+v", ada)
	}

	client.AssertDatabaseHas("discount_codes", db.Values{"code": "TENOFF", "used_count": 3})
	client.AssertDatabaseHas("discounts", db.Values{"title": "TENOFF", "kind": "percentage", "value": 1000, "minimum_subtotal": 2500, "used_count": 3})
	client.AssertDatabaseMissing("discount_codes", db.Values{"code": "MUGS"})
}

func TestReviewsAreImportedFromWooCommerce(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": t.TempDir()}))
	ctx := client.Context()
	newOldShop(client)
	importShop(t, ctx)

	client.AssertDatabaseCount("reviews", 2)
	first, err := model.Query[models.Review]().With("customer").WhereEq("external_id", "woocommerce:7").First(ctx)
	must(t, err)
	if first.Body != "Sturdy & warm.\nLove it." || first.Rating != 5 || !first.Verified || first.Status != models.ReviewPublished ||
		first.ReviewedAt.Month() != time.May || first.Customer == nil || *first.Customer.Email != "ada@example.com" {
		t.Fatalf("review: %+v", first)
	}

	client.GetJSON("/api/storefront/products/mug").AssertJSONPath("rating.average", 4.5).AssertJSONPath("rating.count", 2)

	// Staff hid it, and importing again doesn't bring it back...
	must(t, model.Update(ctx, &first, db.Values{"status": models.ReviewRejected}))
	importShop(t, ctx)
	client.AssertDatabaseCount("reviews", 2)
	client.AssertDatabaseHas("reviews", db.Values{"id": first.ID, "status": models.ReviewRejected})
}

func TestDownloadsAreImportedFromWooCommerce(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": t.TempDir()}))
	ctx := client.Context()
	newOldShop(client)

	result := importShop(t, ctx)
	for _, part := range []string{"These limit how often", "Some files that customers download aren't at", "Some files that customers download couldn't be copied"} {
		if !slices.ContainsFunc(result.Problems.V, func(p string) bool { return strings.HasPrefix(p, part) }) {
			t.Fatalf("no %q in %q", part, result.Problems.V)
		}
	}

	variant := productByHandle(t, ctx, "pattern").Variants[0]
	files := func() []models.Download {
		found, err := model.Query[models.Download]().WhereEq("variant_id", variant.ID).OrderBy("position").Get(ctx)
		must(t, err)

		return found
	}

	first := files()
	if variant.RequiresShipping || len(first) != 2 || first[0].Size != 9 || !strings.HasSuffix(first[0].Path, ".pdf") || first[1].Path != "" {
		t.Fatalf("files: %+v", first)
	}

	// What staff did about it stays when they import again...
	contents := "downloads/by-hand.pdf"
	must(t, catalog.DownloadDisk().Put(ctx, contents, []byte("by hand")))
	must(t, model.Update(ctx, &first[1], db.Values{"path": contents, "size": 7}))
	must(t, model.Create(ctx, &models.Download{VariantID: &variant.ID, Name: "Video", Path: contents, Position: 2}))
	importShop(t, ctx)

	again := files()
	if len(again) != 3 || again[0].ID != first[0].ID || again[0].Path != first[0].Path || again[1].Path != contents || again[2].Name != "Video" {
		t.Fatalf("files: %+v", again)
	}
}

func TestWooCommerceOrdersFollowLaterChanges(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": t.TempDir()}))
	ctx := client.Context()
	shop := newOldShop(client)
	importShop(t, ctx)

	find := func() models.Order {
		order, err := model.Query[models.Order]().WhereEq("source", models.SourceImport).With("items", "customer", "discounts").First(ctx)
		must(t, err)

		return order
	}

	order := find()
	if order.Number != "1100" || order.Subtotal != 2500 || order.DiscountTotal != 200 || order.ShippingTotal != 500 || order.TaxTotal != 120 || order.RefundedTotal != 300 ||
		order.PaymentStatus != models.PaymentPartiallyRefunded || order.FulfillmentStatus != models.Unfulfilled || order.Status != models.OrderOpen || len(order.Discounts) != 2 || order.Discounts[0].Code != "TENOFF" || order.Discounts[0].Amount != 150 || order.ShippingMethod != "Flat rate" {
		t.Fatalf("order: %+v", order)
	}
	if len(order.Items) != 2 || order.Items[0].Price != 1000 || order.Items[0].Total != 1800 || order.Items[1].Title != "Gift wrap" {
		t.Fatalf("items: %+v", order.Items)
	}
	// Guests become customers, and payments that failed don't become orders...
	if order.Customer == nil || order.Customer.FirstName != "Gus" {
		t.Fatalf("customer: %+v", order.Customer)
	}
	client.AssertDatabaseCount("orders", 1)

	before := productByHandle(t, ctx, "big-shirt")
	shop.orders[0].(obj)["status"] = "completed"
	shop.products[0].(obj)["stock_quantity"] = 4
	shop.products[0].(obj)["on_sale"] = false

	if again := importShop(t, ctx); again.Created != 0 || again.Updated == 0 {
		t.Fatalf("again: %+v", again)
	}

	if order = find(); order.FulfillmentStatus != models.Fulfilled || order.Items[0].FulfilledQuantity != 2 {
		t.Fatalf("order: %+v", order)
	}
	client.AssertDatabaseCount("orders", 1)
	client.AssertDatabaseHas("variants", db.Values{"sku": "MUG", "price": 2000, "compare_at_price": nil})
	client.AssertDatabaseHas("inventory_levels", db.Values{"on_hand": 4})
	if after := productByHandle(t, ctx, "big-shirt"); !slices.Equal(variantIDs(after), variantIDs(before)) {
		t.Fatal("the variants were replaced, so carts and links to them break")
	}
}

func variantIDs(product models.Product) []int64 {
	ids := make([]int64, len(product.Variants))
	for i, v := range product.Variants {
		ids[i] = v.ID
	}
	slices.Sort(ids)

	return ids
}

func TestWooCommerceOrdersThatSyncCopiedAreSkipped(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": t.TempDir()}))
	ctx := client.Context()
	newOldShop(client)
	importShop(t, ctx)

	// This is how sync takes over an order that was imported...
	order := onlyOrder(t, ctx)
	must(t, model.Update(ctx, &order, db.Values{"source": "woocommerce", "external_id": "https://woo.example.com:100", "external_number": "#1100"}))

	again := importShop(t, ctx)
	client.AssertDatabaseCount("orders", 1)
	if !slices.Contains(again.Problems.V, "Some orders were skipped, because sync already copies them.") {
		t.Fatalf("again: %+v", again)
	}

	// Another store's order can have the same number.
	must(t, model.Update(ctx, &order, db.Values{"external_id": "https://other.example.com:7100"}))
	importShop(t, ctx)
	client.AssertDatabaseCount("orders", 2)
}

func TestTheServerImportsWooCommerceInTheBackground(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": t.TempDir()}))
	ctx := client.Context()
	shop := newOldShop(client)
	staff := signIn(client, models.RoleManager)
	form := obj{"site": "https://woo.example.com", "key": "ck_1", "secret": "cs_1", "parts": list{"coupons"}}

	shop.currency = "EUR"
	staff.PostJSON("/admin/import/woocommerce", form).AssertInvalid("site")
	shop.currency = "USD"
	staff.PostJSON("/admin/import/woocommerce", obj{"site": "https://woo.example.com", "key": "k", "secret": "s", "parts": list{"themes"}}).AssertInvalid("parts.0")
	staff.PostJSON("/admin/import/woocommerce", form).AssertRedirect("/")
	// One at a time...
	staff.PostJSON("/admin/import/woocommerce", form).AssertInvalid("site")

	record, err := model.Query[models.Import]().First(ctx)
	must(t, err)
	if record.Status != models.ImportWaiting {
		t.Fatalf("record: %+v", record)
	}

	// As if a server stopped halfway a while ago...
	must(t, model.Update(ctx, &record, db.Values{"status": models.ImportRunning, "attempts": 1, "seen_at": date.Now(ctx).Add(-time.Hour)}))
	must(t, client.Tick("import"))

	client.AssertDatabaseHas("imports", db.Values{"status": models.ImportFinished, "created": 1, "credentials": nil, "attempts": 2})
	client.AssertDatabaseHas("discount_codes", db.Values{"code": "TENOFF"})
	client.AssertDatabaseCount("products", 0)

	must(t, client.Tick("import"))
	client.AssertDatabaseHas("imports", db.Values{"attempts": 2})
}

func TestAnImportThatFailsSaysWhy(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	httpclienttest.New(client).PreventStrayRequests().
		Respond("*/settings/general/woocommerce_currency", httpclienttest.JSON(obj{"value": "USD"})).
		Respond("*/coupons*", httpclienttest.JSON(obj{"message": "Not allowed"}).WithStatus(401))

	source := everything
	source.Parts = []string{importer.Coupons}
	_, err := importer.Queue(ctx, source)
	must(t, err)

	if err := client.Tick("import"); err == nil {
		t.Fatal("the failure wasn't reported")
	}

	record, err := model.Query[models.Import]().First(ctx)
	must(t, err)
	if record.Status != models.ImportFailed || !strings.Contains(record.Error, "refused access") || record.Credentials != nil {
		t.Fatalf("record: %+v", record)
	}
}
