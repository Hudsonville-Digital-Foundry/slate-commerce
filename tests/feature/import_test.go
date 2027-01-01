package feature_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const newProducts = `Title,URL handle,Description,Vendor,Type,Tags,Published on online store,Status,SKU,Barcode,Option1 name,Option1 value,Price,Compare-at price,Charge tax,Inventory tracker,Inventory quantity,Continue selling when out of stock,Requires shipping,Product image URL,Image position,Collection,Weight value (grams),Variant image URL
Linen shirt,linen-shirt,<p>Soft</p>,Acme,Shirts,"summer, linen",TRUE,Active,LS-S,012345678905,Size,Small,29.00,35.00,TRUE,shopify,4,DENY,TRUE,https://cdn.example.com/2.jpg,2,Summer,250,https://cdn.example.com/2.jpg
,linen-shirt,,,,,,,LS-L,,,Large,31.00,,TRUE,shopify,6,DENY,TRUE,https://cdn.example.com/1.jpg,1,,300,https://cdn.example.com/large.jpg
Gift card,gift-card,,,,,FALSE,,GC,,Title,Default Title,10.00,,FALSE,,,DENY,FALSE,,,
Broken,broken,,,,,TRUE,Active,B,,Title,Default Title,ten,,TRUE,,,DENY,TRUE,,,
`

const oldProducts = `Handle,Title,Body (HTML),Vendor,Published,Option1 Name,Option1 Value,Variant SKU,Variant Inventory Tracker,Variant Inventory Qty,Variant Inventory Policy,Variant Price,Variant Requires Shipping,Variant Taxable,Image Src,Status,Google Shopping / Condition
mug,Mug,<p>Holds tea</p>,Acme,true,Title,Default Title,'MUG,shopify,9,continue,12.50,true,true,,active,Used
`

func importCSV(t testing.TB, ctx context.Context, kind, csv string) models.Import {
	t.Helper()
	result, err := importer.Run(ctx, kind, kind+".csv", strings.NewReader(csv))
	must(t, err)

	return result
}

func productByHandle(t testing.TB, ctx context.Context, handle string) models.Product {
	t.Helper()
	product, err := model.Query[models.Product]().WhereEq("handle", handle).With("variants", "media", "collections").First(ctx)
	must(t, err)
	slices.SortFunc(product.Variants, func(a, b models.Variant) int { return a.Position - b.Position })

	return product
}

func TestProductsAreImportedFromShopify(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	result := importCSV(t, ctx, importer.Products, newProducts)
	if result.Created != 2 || result.Skipped != 1 || !strings.HasPrefix(result.Problems.V[0], "Row 5: price") {
		t.Fatalf("result: %+v", result)
	}

	shirt := productByHandle(t, ctx, "linen-shirt")
	if shirt.Status != models.ProductActive || len(shirt.Variants) != 2 || shirt.Media[0].URL != "https://cdn.example.com/1.jpg" || shirt.Collections[0].Handle != "summer" {
		t.Fatalf("shirt: %+v", shirt)
	}
	client.AssertDatabaseHas("variants", db.Values{"sku": "LS-S", "price": 2900, "compare_at_price": 3500, "barcode": "012345678905", "title": "Small"})
	if own := shirt.ImageOf(shirt.Variants[1]); shirt.Variants[0].WeightGrams != 250 || own == nil || own.URL != "https://cdn.example.com/large.jpg" || len(shirt.Media) != 3 {
		t.Fatalf("weights or images: %+v", shirt)
	}
	client.AssertDatabaseHas("inventory_levels", db.Values{"on_hand": 6})
	if card := productByHandle(t, ctx, "gift-card"); card.Status != models.ProductDraft || card.Variants[0].RequiresShipping || card.Variants[0].TrackInventory {
		t.Fatalf("card: %+v", card)
	}

	// Importing again updates the same variants, so links to them keep working...
	again := importCSV(t, ctx, importer.Products, strings.Replace(newProducts, "29.00", "27.00", 1))
	if again.Created != 0 || again.Updated != 2 {
		t.Fatalf("again: %+v", again)
	}
	client.AssertDatabaseHas("variants", db.Values{"id": shirt.Variants[0].ID, "sku": "LS-S", "price": 2700})
}

func TestOlderProductFilesAreUnderstood(t *testing.T) {
	client := tests.New(t)
	result := importCSV(t, client.Context(), importer.Products, oldProducts)
	if result.Created != 1 || len(result.Problems.V) != 1 {
		t.Fatalf("result: %+v", result)
	}
	client.AssertDatabaseHas("variants", db.Values{"sku": "MUG", "price": 1250, "track_inventory": false})
	client.AssertDatabaseHas("products", db.Values{"handle": "mug", "condition": "used"})
}

func TestInventoryIsImportedPerLocation(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	importCSV(t, ctx, importer.Products, newProducts)

	result := importCSV(t, ctx, importer.Inventory, `Handle,Title,Option1 Name,Option1 Value,SKU,Location,On hand (current),On hand (new)
linen-shirt,Linen shirt,Size,Small,LS-S,Main location,4,11
linen-shirt,Linen shirt,Size,Small,LS-S,Warehouse,20,
linen-shirt,Linen shirt,Size,Large,LS-L,Warehouse,not stocked,
nothing,Nothing,Size,Large,NO,Warehouse,3,
`)
	if result.Updated != 2 || result.Skipped != 1 {
		t.Fatalf("result: %+v", result)
	}
	client.AssertDatabaseHas("locations", db.Values{"name": "Warehouse"})
	client.AssertDatabaseHas("inventory_levels", db.Values{"on_hand": 11})
	client.AssertDatabaseHas("inventory_levels", db.Values{"on_hand": 20})
}

func TestCustomersAndPastOrdersAreImported(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	// Sequences keep counting when a test is rolled back...
	_, err := db.Exec(ctx, "select setval('order_numbers', 1100)")
	must(t, err)

	importCSV(t, ctx, importer.Customers, `First Name,Last Name,Email,Accepts Email Marketing,Default Address City,Default Address Zip,Default Address Country Code,Phone,Tags
Ada,Lund,ADA@example.com,yes,Holland,'49423,US,'+15551234567,vip
No,Email,,no,,,,,
`)
	client.AssertDatabaseHas("customers", db.Values{"email": "ada@example.com", "accepts_marketing": true, "phone": "+15551234567"})

	orders := `Name,Email,Financial Status,Paid at,Fulfillment Status,Currency,Subtotal,Shipping,Taxes,Total,Discount Code,Discount Amount,Created at,Lineitem quantity,Lineitem name,Lineitem price,Lineitem sku,Phone,Phone
#1204,ada@example.com,paid,2026-03-01 10:00:00 -0500,fulfilled,USD,50.00,5.00,3.00,58.00,TEN,10.00,2026-03-01 09:59:00 -0500,2,Linen shirt - Small,29.00,LS-S,1,2
#1204,ada@example.com,,,,,,,,,,,,1,Sticker,2.00,ST,,
`
	if result := importCSV(t, ctx, importer.Orders, orders); result.Created != 1 {
		t.Fatalf("result: %+v", result)
	}
	order := onlyOrder(t, ctx)
	if order.Number != "1204" || order.Subtotal != 6000 || order.Total != 5800 || len(order.Items) != 2 || order.CustomerID == nil || order.PaymentStatus != models.PaymentPaid {
		t.Fatalf("order: %+v", order)
	}
	client.AssertDatabaseEmpty("inventory_movements")

	if again := importCSV(t, ctx, importer.Orders, orders); again.Created != 0 || again.Skipped != 1 {
		t.Fatalf("again: %+v", again)
	}

	// New orders carry on after the imported ones...
	next, _ := paidOrder(t, client, 1, 1)
	if next.Number != "1205" {
		t.Fatalf("the next order is %s", next.Number)
	}
}

func TestStaffImportThroughTheAdmin(t *testing.T) {
	client := tests.New(t)
	manager := signIn(client, models.RoleManager)
	upload := func(kind, csv string) *webtest.Response {
		return manager.From("/admin/import").Upload("/admin/import", map[string][]string{"kind": {kind}},
			webtest.File{Field: "file", Name: "export.csv", Content: []byte(csv)})
	}

	upload(importer.Products, oldProducts).AssertOK().AssertInertia("Admin/Import").AssertProp("imports.0.created", 1)
	upload(importer.Customers, oldProducts).AssertInvalid("file")
}
