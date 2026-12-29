package feature_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/apikeys"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
	"github.com/hudsonville-digital-foundry/slate-commerce/webhooks"
)

func withKey(t testing.TB, client *laraveltest.Client, scopes ...string) *laraveltest.Client {
	t.Helper()
	secret, err := apikeys.Create(client.Context(), "Test", scopes)
	must(t, err)

	return client.WithToken(secret)
}

func TestTheStorefrontAPIOnlyShowsActiveProducts(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sell(t, ctx, "Shirt", 1000, 3)
	sell(t, ctx, "Sold out", 200, 0)
	_, err := catalog.Save(ctx, catalog.Product{Title: "Secret", Status: models.ProductDraft, Variants: []catalog.Variant{{Price: 1}}})
	must(t, err)

	client.GetJSON("/api/storefront/products?sort=price").AssertOK().
		AssertJSONPath("meta.total", 2).AssertJSONPath("data.0.handle", "sold-out").AssertJSONPath("data.0.available", false).
		AssertJSONPath("data.1.available", true).AssertJSONPath("data.1.price_min", 1000)
	client.GetJSON("/api/storefront/products/secret").AssertNotFound()
	client.GetJSON("/api/storefront/products?per_page=1000").AssertJSONPath("meta.per_page", 24)
	client.WithHeader("Origin", "https://shop.example").GetJSON("/api/storefront/store").AssertJSONPath("currency", "USD").AssertHeader("Access-Control-Allow-Origin", "*")
}

func TestAPIKeysOnlyDoWhatTheirScopesAllow(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	shirt := sell(t, ctx, "Shirt", 1000, 3)

	client.GetJSON("/api/admin/products").AssertUnauthorized()
	client.WithToken("slate_nonsense").GetJSON("/api/admin/products").AssertUnauthorized()

	reader := withKey(t, client, apikeys.ReadProducts)
	reader.GetJSON("/api/admin/products?sku=shirt").AssertOK().AssertJSONPath("meta.total", 1)
	reader.PostJSON("/api/admin/products", productForm()).AssertForbidden()
	reader.GetJSON("/api/admin/orders").AssertForbidden()

	writer := withKey(t, client, apikeys.WriteProducts, apikeys.WriteInventory)
	writer.PostJSON("/api/admin/products", productForm()).AssertCreated().
		AssertJSONPath("handle", "linen-shirt").AssertJSONPath("media.0.url", "http://localhost:8000/storage/a.jpg")
	writer.PostJSON("/api/admin/products", obj{"title": ""}).AssertInvalid("title")

	// The same key changes stock once...
	adjustment := obj{"key": "a", "variant_id": shirt.ID, "location_id": mainLocation(t, ctx), "delta": -2}
	writer.PostJSON("/api/admin/inventory/adjustments", adjustment).AssertNoContent()
	writer.PostJSON("/api/admin/inventory/adjustments", adjustment).AssertNoContent()
	if onHand, _ := level(t, ctx, shirt.ID); onHand != 1 {
		t.Fatalf("%d on hand", onHand)
	}
}

func TestOrdersAreFulfilledThroughTheAPI(t *testing.T) {
	client := tests.New(t)
	order, _ := paidOrder(t, client, 5, 3)
	warehouse := withKey(t, client, apikeys.ReadOrders, apikeys.WriteOrders)
	path := "/api/admin/orders/" + strconv.FormatInt(order.ID, 10)

	warehouse.PostJSON(path+"/fulfillments", obj{"tracking_number": "1Z", "quantities": obj{strconv.FormatInt(order.Items[0].ID, 10): 2}}).AssertCreated()
	warehouse.GetJSON(path).AssertJSONPath("fulfillment_status", "partial").AssertJSONPath("items.0.fulfilled_quantity", 2)
	warehouse.GetJSON("/api/admin/orders?fulfillment_status=partial").AssertJSONPath("meta.total", 1)
}

func TestWebhooksAreSignedAndRetried(t *testing.T) {
	client := tests.New(t).Freeze()
	ctx := client.Context()
	secret := webhooks.NewSecret()
	must(t, model.Create(ctx, &models.WebhookEndpoint{
		URL: "https://hooks.example.com/slate", Secret: crypt.NewEncrypted(secret), Topics: db.NewJSON([]string{"product.created"}), Active: true,
	}))
	receiver := httpclienttest.New(client).Respond("hooks.example.com/*", httpclienttest.NewSequence(
		httpclienttest.Status(500), httpclienttest.Status(204)))

	sell(t, ctx, "Shirt", 1000, 1)
	deliverEvents(t, client)
	deliverEvents(t, client)
	receiver.AssertSentCount(1)
	signIn(client, models.RoleOwner).Get("/admin/integrations").AssertSee("status 500")

	client.Travel(time.Minute)
	deliverEvents(t, client)
	receiver.AssertSentCount(2)

	first, second := receiver.Sent()[0], receiver.Sent()[1]
	if first.Header.Get("webhook-id") != second.Header.Get("webhook-id") {
		t.Fatal("a repeated event got another ID")
	}

	signature, err := webhooks.Sign(secret, second.Header.Get("webhook-id"), second.Header.Get("webhook-timestamp"), second.Body)
	must(t, err)
	if second.Header.Get("webhook-signature") != signature {
		t.Fatal("the signature is wrong")
	}

	var event obj
	must(t, json.Unmarshal(second.Body, &event))
	if event["topic"] != "product.created" {
		t.Fatalf("sent %v", event)
	}
}

func TestWebhooksCannotReachThePrivateNetwork(t *testing.T) {
	client := tests.New(t)
	owner := signIn(client, models.RoleOwner)

	for _, address := range []string{"http://example.com", "https://localhost/", "https://127.0.0.1/", "https://10.0.0.1/", "https://169.254.169.254/", "https://[::1]/", "https://[::ffff:10.0.0.1]/", "https://user:pass@example.com"} {
		owner.PostJSON("/admin/integrations/endpoints", obj{"url": address, "topics": []string{"order.paid"}}).AssertInvalid("url")
	}
	owner.WithoutRedirects().PostJSON("/admin/integrations/endpoints", obj{"url": "https://example.com/", "topics": []string{"order.paid"}}).AssertFound()
}

func TestTheGoogleFeedHoldsStockBack(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	_, err := catalog.Save(ctx, catalog.Product{
		Title: "Cup & saucer", Status: models.ProductActive, Media: []catalog.Medium{{URL: "/storage/cup.jpg"}},
		Variants: []catalog.Variant{{Price: 1250, SKU: "CUP", Barcode: "012345678905", TrackInventory: true}},
	})
	must(t, err)
	client.Get("/feeds/google.xml").AssertNotFound()

	enable(t, ctx, "google_feed", nil)
	client.Get("/feeds/google.xml").AssertOK().AssertHeaderContains("Content-Type", "application/xml").
		AssertSee("<g:price>12.50 USD</g:price>").AssertSee("<g:availability>out_of_stock</g:availability>").
		AssertSee("<g:image_link>http://localhost:8000/storage/cup.jpg</g:image_link>").AssertSee("Cup &amp; saucer")
}

func zipOf(t testing.TB, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, name := range names {
		file, err := archive.Create(name)
		must(t, err)
		_, err = file.Write([]byte(files[name]))
		must(t, err)
	}
	must(t, archive.Close())

	return buffer.Bytes()
}

func TestAStaticSiteIsDeployedAndRolledBack(t *testing.T) {
	base := t.TempDir()
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": base}))
	ctx := client.Context()
	client.Get("/").AssertOK().AssertSee("is running on Slate")

	deployer := withKey(t, client, apikeys.WriteSite)
	deploy := func(files map[string]string) *webtest.Response {
		return deployer.WithHeader("Accept", "application/json").
			Upload("/api/admin/site/releases", nil, webtest.File{Field: "site", Name: "site.zip", Content: zipOf(t, files)})
	}

	deploy(map[string]string{"dist/index.html": "First", "dist/about/index.html": "About us", "dist/_astro/a.js": "js", "dist/.env": "SECRET", "dist/404.html": "Lost"}).AssertCreated()
	client.Get("/").AssertSee("First")
	client.Get("/about").AssertOK().AssertSee("About us")
	client.Get("/_astro/a.js").AssertHeaderContains("Cache-Control", "immutable")
	client.Get("/.env").AssertNotFound().AssertSee("Lost")
	client.Get("/login").AssertInertia("Login")

	deploy(map[string]string{"index.html": "Second"}).AssertCreated()
	client.Get("/").AssertSee("Second")
	deploy(map[string]string{"readme.txt": "x"}).AssertInvalid("site")

	deployer.Upload("/api/admin/site/releases", url.Values{"note": {strings.Repeat("é", 300) + "\n\nMore"}}, webtest.File{
		Field: "site", Name: "site.zip", Content: zipOf(t, map[string]string{"index.html": "Third"}),
	}).AssertCreated().AssertJSONPath("source", "Test").AssertJSONPath("note", strings.Repeat("é", 199)+"…")

	// A file can't climb out of its release...
	deploy(map[string]string{"index.html": "x", "../../evil.txt": "x"})
	must(t, filepath.WalkDir(base, func(path string, _ os.DirEntry, err error) error {
		if filepath.Base(path) == "evil.txt" && !strings.HasPrefix(path, filepath.Join(base, "storage", "app", "sites")+"/") {
			t.Errorf("%s was written", path)
		}

		return err
	}))

	releases, err := model.Query[models.SiteRelease]().OrderBy("id").Get(ctx)
	must(t, err)
	signIn(client, models.RoleOwner).WithoutRedirects().
		PostJSON("/admin/site/releases/"+strconv.FormatInt(releases[0].ID, 10)+"/activate", nil).AssertFound()
	client.Get("/").AssertSee("First")
}

func TestASiteIsDeployedFromAFolder(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": t.TempDir()}))
	folder := t.TempDir()
	must(t, os.WriteFile(filepath.Join(folder, "index.html"), []byte("Hello"), 0o600))
	client.CommandArgs([]string{"site:deploy", folder}).AssertSuccessful()
	client.Get("/").AssertSee("Hello")

	must(t, os.Symlink("/etc/passwd", filepath.Join(folder, "passwd")))
	client.CommandArgs([]string{"site:deploy", folder}).AssertFailed()
	client.Get("/").AssertSee("Hello")
}
