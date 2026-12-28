package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/redirects"
	"github.com/hudsonville-digital-foundry/slate-commerce/apikeys"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func redirect(t testing.TB, client *laraveltest.Client, from, to string) {
	t.Helper()
	_, err := redirects.Put(client.Context(), redirects.Rule{From: from, To: to})
	must(t, err)
}

func TestOldAddressesLeadToTheNewOnes(t *testing.T) {
	client := tests.New(t)

	for from, to := range map[string]string{
		"/product/old-mug":              "/products/mug",
		"https://old.example.com/Über/": "/about us?from=old#top",
		"/product/*":                    "/products/*",
		"/product/*/reviews":            "/reviews/*",
		"/product-category/*":           "/collections/*",
		"/product-category/*/*":         "/collections/*",
		"/blog/*":                       "https://blog.example.com/*",
		"/sale/*":                       "/sale/over",
		"/go/*":                         "/*",
	} {
		redirect(t, client, from, to)
	}

	for asked, want := range map[string]string{
		"/product/old-mug":               "/products/mug",
		"/Product/OLD-mug/?ref=mail&a=1": "/products/mug?ref=mail&a=1",
		"/product/tee":                   "/products/tee",
		"/product/tee/reviews":           "/reviews/tee",
		"/%C3%BCber?x=1":                 "/about%20us?from=old&x=1#top",
		"/product-category/kitchen/":     "/collections/kitchen",
		"/product-category/home/kitchen": "/collections/kitchen",
		"/blog/2024/05/hello":            "https://blog.example.com/2024/05/hello",
		"/blog/a%20b%3Fc":                "https://blog.example.com/a%20b%3Fc",
		"/sale/summer":                   "/sale/over",
		"/sale/over":                     "",
		"/products/mug":                  "",
		"/product":                       "",
		"/":                              "",
		// Nobody can make the shop lead to a site of their own...
		"/go//evil.example":      "/evil.example",
		"/go/%2F%2Fevil.example": "/evil.example",
		"/go/%5Cevil.example":    "/%5Cevil.example",
		// What scanners try isn't an error...
		"/%00": "",
		"/%ff": "",
		"/%zz": "",
	} {
		to, found, err := redirects.Find(client.Context(), asked)
		must(t, err)
		if to != want || found != (want != "") {
			t.Errorf("%s leads to %q instead of %q", asked, to, want)
		}
	}
}

func TestASiteOnSlateRedirectsOnlyMissingPages(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": t.TempDir()}))
	redirect(t, client, "/about", "/elsewhere")
	redirect(t, client, "/product/*", "/products/*")
	visitor := client.NewBrowser().WithoutRedirects()

	visitor.Get("/product/mug").AssertStatus(301).AssertRedirect("/products/mug")

	withKey(t, client, apikeys.WriteSite).Upload("/api/admin/site/releases", nil, webtest.File{
		Field: "site", Name: "site.zip", Content: zipOf(t, map[string]string{"index.html": "Home", "about/index.html": "About us", "404.html": "Lost"}),
	}).AssertCreated()

	visitor.Get("/").AssertOK().AssertSee("Home")
	visitor.Get("/about").AssertOK().AssertSee("About us")
	visitor.Get("/product/mug?ref=mail").AssertStatus(301).AssertRedirect("/products/mug?ref=mail").AssertHeaderContains("Cache-Control", "max-age=3600")
	visitor.Get("/nothing").AssertNotFound().AssertSee("Lost")
}

func TestStorefrontsAskForRedirects(t *testing.T) {
	client := tests.New(t)
	redirect(t, client, "/product/*", "/products/*")
	ask := func(path string) *webtest.Response {
		return client.GetJSON("/api/storefront/redirects?path=" + url.QueryEscape(path))
	}

	found := ask("/product/mug/?a=1&b=2").AssertOK().JSON[any]()
	readSpec(t, "storefront").check(t, "Redirect", found)
	if to := found.(obj)["to"]; to != "/products/mug?a=1&b=2" {
		t.Errorf("leads to %v", to)
	}

	ask("/nothing").AssertNotFound()
	client.GetJSON("/api/storefront/redirects").AssertNotFound()
}

func TestManagersEditRedirects(t *testing.T) {
	client := tests.New(t)
	manager := signIn(client, models.RoleManager)
	save := func(from, to string) *webtest.Response {
		return manager.PostJSON("/admin/redirects", obj{"from": from, "to": to})
	}

	save("https://www.example.com/Old/", "/new")
	client.AssertDatabaseHas("redirects", db.Values{"path": "/old", "target": "/new"})
	manager.Get("/admin/redirects?search=OLD").AssertProp("redirects.data.0.path", "/old")

	for _, bad := range []struct{ from, to, field string }{
		{"", "/new", "from"},
		{"old", "/new", "from"},
		{"/", "/new", "from"},
		{"/a?p=1", "/new", "from"},
		{"/a-*", "/new", "from"},
		{"/old", "/other", "from"},
		{"/a", "", "to"},
		{"/a", "new", "to"},
		{"/a", "//evil.example", "to"},
		{"/a", "javascript:alert(1)", "to"},
		{"/a/*", "https://*", "to"},
		{"/a", "/A", "to"},
		{"/a", "/*", "to"},
		{"/new", "/old", "to"},
		{"/new", "/Old/?x=1", "to"},
	} {
		save(bad.from, bad.to).AssertInvalid(bad.field)
	}

	save("/x/*", "/y/*")
	save("/y/*", "/x/*").AssertInvalid("to")
	client.AssertDatabaseCount("redirects", 2)

	old, err := model.Query[models.Redirect]().WhereEq("path", "/old").First(client.Context())
	must(t, err)
	address := "/admin/redirects/" + strconv.FormatInt(old.ID, 10)
	manager.PutJSON(address, obj{"from": "/old", "to": "/newer"})
	client.AssertDatabaseHas("redirects", db.Values{"id": old.ID, "target": "/newer"})
	manager.DeleteJSON(address, nil)
	client.AssertDatabaseCount("redirects", 1)
}

func TestUsualRedirectsAreAddedOnce(t *testing.T) {
	client := tests.New(t)
	manager := signIn(client, models.RoleManager)
	redirect(t, client, "/shop", "/collections/new")

	for range 2 {
		for platform := range redirects.Usual {
			manager.PostJSON("/admin/redirects/usual", obj{"platform": platform})
		}
	}
	manager.PostJSON("/admin/redirects/usual", obj{"platform": "other"}).AssertInvalid("platform")

	client.AssertDatabaseCount("redirects", 10)
	client.AssertDatabaseHas("redirects", db.Values{"path": "/shop", "target": "/collections/new"})

	for asked, want := range map[string]string{
		"/collections/summer/products/tee?variant=1": "/products/tee?variant=1",
		"/product-category/a/b/c/":                   "/collections/c",
		"/blogs/news":                                "/blog",
		"/blogs/news/25-years":                       "/blog/25-years",
		"/collections/summer":                        "",
	} {
		if to, _, err := redirects.Find(client.Context(), asked); err != nil || to != want {
			t.Errorf("%s leads to %q instead of %q (%v)", asked, to, want, err)
		}
	}
}

func TestRedirectsAreImportedFromShopify(t *testing.T) {
	client := tests.New(t)
	file := "Redirect from,Redirect to\n/pages/old,/pages/new\n/tee,https://shop.example.com/products/tee\n/bad,\n"

	result := importCSV(t, client.Context(), importer.Redirects, file)
	if result.Created != 2 || result.Skipped != 1 || result.Problems.V[0] != "Row 4: Enter the new address." {
		t.Fatalf("result: %+v", result)
	}
	if again := importCSV(t, client.Context(), importer.Redirects, file); again.Created != 0 || again.Updated != 2 {
		t.Fatalf("again: %+v", again)
	}
}
