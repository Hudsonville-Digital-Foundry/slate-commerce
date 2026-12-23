package feature_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/apikeys"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// digitalShop is a store that sells one e-book and keeps its files in base.
func digitalShop(t *testing.T) (client *laraveltest.Client, base string, book models.Product) {
	t.Helper()

	base = t.TempDir()
	client = tests.New(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": base}))
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)

	uploaded := uploadBook(client, t, "First edition")
	book, err := catalog.Save(ctx, catalog.Product{
		Title: "Book", Status: models.ProductActive,
		Variants: []catalog.Variant{{Price: 900, TrackInventory: false, Downloads: []catalog.Download{{Name: "Lake guide", File: uploaded}}}},
	})
	must(t, err)

	return client, base, bookNow(t, ctx, book.ID)
}

func uploadBook(client *laraveltest.Client, t testing.TB, content string) string {
	return withKey(t, client, apikeys.WriteProducts).Upload("/api/admin/downloads", nil, webtest.File{Field: "file", Name: "guide.pdf", Content: []byte(content)}).
		AssertCreated().JSON[catalog.Download]().File
}

func bookNow(t testing.TB, ctx context.Context, id int64) models.Product {
	t.Helper()
	book, err := model.Query[models.Product]().With("images", "variants.downloads", "collections").Find(ctx, id)
	must(t, err)

	return book
}

func buyBook(t *testing.T, client *laraveltest.Client, book models.Product) (page, file string) {
	t.Helper()
	ctx := client.Context()

	payment := place(t, client, newCart(t, client, book.Variants[0].ID, 1), 900)
	page = "/checkout/orders/" + onlyOrder(t, ctx).Token
	file = page + "/downloads/" + text(book.Variants[0].Downloads[0].ID)
	client.Get(file).AssertNotFound()
	pay(client, payment, "yes")
	client.Get(page).AssertOK().AssertProp("order.payment_status", "paid")

	return page, file
}

func TestShoppersDownloadWhatTheyPaidFor(t *testing.T) {
	client, _, book := digitalShop(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	page, file := buyBook(t, client, book)

	client.Get(page).AssertOK().AssertProp("downloads.0.name", "Lake guide.pdf").AssertProp("downloads.0.url", "http://localhost:8000"+file)
	client.Get(file).AssertOK().AssertSee("First edition").
		AssertHeaderContains("Content-Disposition", "attachment").AssertHeaderContains("Cache-Control", "no-store")
	client.Get(page + "/downloads/999999").AssertNotFound()

	// Nobody has to send anything...
	order := onlyOrder(t, ctx)
	if order.FulfillmentStatus != models.Fulfilled || order.Items[0].FulfilledQuantity != 1 {
		t.Fatalf("order: %+v", order)
	}

	must(t, client.Tick("deliver-events"))
	sent.AssertSentTimes[mails.Order](1)

	_, err := orders.Refund(ctx, order.ID, orders.RefundRequest{Amount: order.Total})
	must(t, err)
	client.Get(file).AssertNotFound()
	client.Get(page).AssertOK().AssertPropCount("downloads", 0)
}

func TestBuyersKeepAFileThatIsRemovedAndGetNewOnes(t *testing.T) {
	client, base, book := digitalShop(t)
	ctx := client.Context()
	page, file := buyBook(t, client, book)

	input := catalog.Describe(book)
	input.Variants[0].Downloads = []catalog.Download{{Name: "Second.pdf", File: uploadBook(client, t, "Second edition")}}
	_, err := catalog.Save(ctx, input)
	must(t, err)

	client.Get(file).AssertOK().AssertSee("First edition")
	client.Get(page).AssertPropCount("downloads", 2)

	// Whoever leaves the files out of a request doesn't lose them...
	input = catalog.Describe(bookNow(t, ctx, book.ID))
	input.Variants[0].Downloads = nil
	_, err = catalog.Save(ctx, input)
	must(t, err)
	client.Get(page).AssertPropCount("downloads", 2)

	// Replacing the file of a download gives it to earlier buyers too...
	input = catalog.Describe(bookNow(t, ctx, book.ID))
	input.Variants[0].Downloads[0].File = uploadBook(client, t, "Corrected edition")
	_, err = catalog.Save(ctx, input)
	must(t, err)
	client.Get(page + "/downloads/" + text(input.Variants[0].Downloads[0].ID)).AssertSee("Corrected edition")

	// Only files that nobody can reach anymore are cleaned up.
	files := func() int {
		found, err := filepath.Glob(filepath.Join(base, "storage/app/private/downloads/*.pdf"))
		must(t, err)

		return len(found)
	}
	must(t, catalog.PruneDownloads(ctx))
	if files() != 3 {
		t.Fatalf("%d files after pruning new ones", files())
	}

	old := time.Now().Add(-48 * time.Hour)
	found, err := filepath.Glob(filepath.Join(base, "storage/app/private/downloads/*"))
	must(t, err)
	for _, name := range found {
		must(t, os.Chtimes(name, old, old))
	}
	must(t, catalog.PruneDownloads(ctx))
	if files() != 2 {
		t.Fatalf("%d files are left", files())
	}
	client.Get(file).AssertOK()
}

func TestOnlyUploadedFilesCanBeSold(t *testing.T) {
	client, base, book := digitalShop(t)
	must(t, os.WriteFile(filepath.Join(base, "storage/app/private/secret.txt"), []byte("secret"), 0o600))
	manager := signIn(client, models.RoleManager)
	path := "/admin/products/" + text(book.ID)
	save := func(download obj) *webtest.Response {
		return manager.WithoutRedirects().PutJSON(path, obj{"title": "Book", "variants": list{obj{"id": book.Variants[0].ID, "price": 900, "downloads": list{download}}}})
	}

	for _, file := range []string{"secret.txt", "downloads/../secret.txt", "/etc/passwd", "downloads/missing.pdf", "downloads/", ""} {
		save(obj{"name": "Mine", "file": file}).AssertInvalid("variants.0.downloads")
	}
	save(obj{"id": 999999, "name": "Mine"}).AssertInvalid("variants.0.downloads")
	save(obj{"id": book.Variants[0].Downloads[0].ID, "name": "Renamed"}).AssertFound()
	client.AssertDatabaseHas("downloads", db.Values{"name": "Renamed", "variant_id": book.Variants[0].ID, "path": book.Variants[0].Downloads[0].Path})

	signIn(client, models.RoleFulfillment).Upload("/admin/products/downloads", nil, webtest.File{Field: "file", Name: "a.pdf", Content: []byte("a")}).AssertForbidden()
}
