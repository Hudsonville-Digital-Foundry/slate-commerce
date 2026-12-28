package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// previewed opens a product from the admin, and returns the address in the shop
// that this leads to and the token in it.
func previewed(t testing.TB, staff *laraveltest.Client, productID int64) (address, token string) {
	t.Helper()
	to := staff.WithoutRedirects().Get("/admin/products/" + text(productID) + "/preview").AssertFound().Header.Get("Location")
	parsed, err := url.Parse(to)
	must(t, err)
	address, _, _ = strings.Cut(to, "?")

	return address, parsed.Query().Get("slate_preview")
}

func withStatus(t testing.TB, client *laraveltest.Client, productID int64, status string) {
	t.Helper()
	_, err := db.Exec(client.Context(), "update products set status = ? where id = ?", status, productID)
	must(t, err)
}

func TestStaffPreviewADraft(t *testing.T) {
	client := tests.New(t).FreezeSecond()
	mug := sell(t, client.Context(), "Mug", 1200, 3)
	withStatus(t, client, mug.ProductID, models.ProductDraft)
	path := "/api/storefront/products/mug"

	address, token := previewed(t, signIn(client, models.RoleManager), mug.ProductID)
	if address != "http://localhost:8000/products/mug" || token == "" {
		t.Fatalf("Preview leads to %s with the token %q", address, token)
	}

	client.GetJSON(path).AssertNotFound()
	client.GetJSON(path + "?preview=nonsense").AssertNotFound()
	client.GetJSON(path+"?preview="+url.QueryEscape(token)).AssertOK().AssertHeader("Cache-Control", "private, no-store").
		AssertJSONPath("title", "Mug").AssertJSONPath("price_min", 1200.0).AssertJSONPath("preview", true)

	// Seeing it isn't buying it, and it is in no list...
	client.GetJSON("/api/storefront/products?preview="+url.QueryEscape(token)).AssertJSONPath("meta.total", 0.0)
	cart := client.PostJSON("/api/storefront/carts", obj{}).AssertCreated().JSON[obj]()["token"].(string)
	client.PostJSON("/api/storefront/carts/"+cart+"/items", obj{"variant_id": mug.ID, "quantity": 1}).AssertUnprocessable()

	withStatus(t, client, mug.ProductID, models.ProductActive)
	client.GetJSON(path + "?preview=" + url.QueryEscape(token)).AssertOK().AssertJSONMissingPath("preview")

	client.GetJSON("/api/storefront/products/preview?preview="+url.QueryEscape(token)).AssertJSONPath("title", "Mug").AssertJSONMissingPath("preview")

	withStatus(t, client, mug.ProductID, models.ProductArchived)
	client.Travel(catalog.PreviewsFor - time.Minute)
	client.GetJSON(path + "?preview=" + url.QueryEscape(token)).AssertOK()
	client.Travel(time.Minute)
	client.GetJSON(path + "?preview=" + url.QueryEscape(token)).AssertNotFound()
}

func TestAPreviewIsForOneProduct(t *testing.T) {
	client := tests.New(t)
	mug := sell(t, client.Context(), "Mug", 1200, 3)
	sell(t, client.Context(), "Hat", 900, 3)
	withStatus(t, client, mug.ProductID, models.ProductDraft)
	_, token := previewed(t, signIn(client, models.RoleManager), mug.ProductID)

	// The link decides, also when its handle is another product's by now...
	client.GetJSON("/api/storefront/products/hat?preview="+url.QueryEscape(token)).AssertJSONPath("title", "Mug")

	_, err := model.Query[models.Product]().WhereEq("id", mug.ProductID).Update(client.Context(), db.Values{"deleted_at": date.Now(client.Context())})
	must(t, err)
	client.GetJSON("/api/storefront/products/mug?preview=" + url.QueryEscape(token)).AssertNotFound()
}

func TestAProductOnSaleOpensAsShoppersSeeIt(t *testing.T) {
	client := tests.New(t)
	mug := sell(t, client.Context(), "Mug", 1200, 3)

	if address, token := previewed(t, signIn(client, models.RoleManager), mug.ProductID); address != "http://localhost:8000/products/mug" || token != "" {
		t.Errorf("A product on sale opens %s with the token %q", address, token)
	}
}

func TestAPreviewOpensAStoreThatSellsTheProduct(t *testing.T) {
	client := tests.New(t)
	row, ctx := secondStore(t, client)
	cola := sell(t, client.Context(), "Cola", 300, 3)
	offerIn(t, ctx, cola, row.ID)
	withStatus(t, client, cola.ProductID, models.ProductDraft)

	address, token := previewed(t, signIn(client, models.RoleOwner), cola.ProductID)
	if address != sodas+"/products/cola" {
		t.Errorf("Preview leads to %s", address)
	}

	client.GetJSON(sodas + "/api/storefront/products/cola?preview=" + url.QueryEscape(token)).AssertOK()
	client.GetJSON("/api/storefront/products/cola?preview=" + url.QueryEscape(token)).AssertNotFound()
}

func TestAPreviewKeepsToTheShopsOwnAddresses(t *testing.T) {
	client := tests.New(t)
	manager := signIn(client, models.RoleManager)
	mug := sell(t, client.Context(), "Mug", 1200, 3)
	withStatus(t, client, mug.ProductID, models.ProductDraft)
	_, err := db.Exec(client.Context(), "update marketing_settings set product_path = '/shop?item={handle}' where store_id = 1")
	must(t, err)

	to := manager.WithoutRedirects().Get("/admin/products/" + text(mug.ProductID) + "/preview").AssertFound().Header.Get("Location")
	if !strings.HasPrefix(to, "http://localhost:8000/shop?item=mug&slate_preview=") {
		t.Errorf("Preview leads to %s", to)
	}
}
