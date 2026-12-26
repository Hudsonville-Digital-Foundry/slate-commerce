package feature_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/redirects"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func TestAStorefrontWithItsOwnServer(t *testing.T) {
	var asked *http.Request
	storefront := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r
		if r.URL.Path == "/product/mug" {
			w.Header().Set("Cache-Control", "public, max-age=60")
			io.WriteString(w, "A mug")

			return
		}
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, "No loot here")
	}))
	defer storefront.Close()

	client := tests.New(t, laraveltest.Env(map[string]string{"STOREFRONT_SERVER": storefront.URL, "TRUSTED_PROXIES": "*"}))
	_, err := redirects.Put(client.Context(), redirects.Rule{From: "/old-mug", To: "/product/mug"})
	must(t, err)

	visitor := client.WithoutRedirects().WithHeader("X-Forwarded-For", "203.0.113.9").WithHeader("X-Forwarded-Proto", "https")
	page := visitor.Get("/product/mug?color=blue").AssertOK().AssertSee("A mug").AssertHeader("Cache-Control", "public, max-age=60")
	if cookies := page.Header.Values("Set-Cookie"); len(cookies) > 0 {
		t.Errorf("the shop's pages set cookies, so no CDN would keep them: %v", cookies)
	}
	for header, want := range map[string]string{"X-Forwarded-For": "203.0.113.9", "X-Forwarded-Host": "example.com", "X-Forwarded-Proto": "https"} {
		if got := asked.Header.Get(header); got != want {
			t.Errorf("%s: got %q, want %q", header, got, want)
		}
	}
	if asked.URL.RawQuery != "color=blue" {
		t.Errorf("query: %q", asked.URL.RawQuery)
	}

	visitor.Get("/favicon.ico").AssertNotFound().AssertSee("No loot here")
	visitor.Get("/nothing").AssertNotFound().AssertSee("No loot here")
	visitor.Get("/old-mug").AssertStatus(http.StatusMovedPermanently).AssertHeader("Location", "/product/mug").AssertDontSee("No loot here")

	// Slate's own addresses stay Slate's...
	visitor.GetJSON("/api/storefront/store").AssertOK()
	asked = nil
	signIn(client, models.RoleOwner).Get("/admin/site").AssertOK().AssertProp("has_server", true)
	if asked != nil {
		t.Errorf("the storefront was asked for %s", asked.URL)
	}

	storefront.Close()
	visitor.Get("/product/mug").AssertStatus(http.StatusServiceUnavailable).AssertSee("Back in a moment")
}

func TestAStorefrontDoesNotGetTheCookiesOfStaff(t *testing.T) {
	var got string
	storefront := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Cookie")
	}))
	defer storefront.Close()

	client := tests.New(t, laraveltest.Env(map[string]string{"STOREFRONT_SERVER": storefront.URL, "SESSION_COOKIE": "slate_session"}))
	client.WithHeader("Cookie", "slate_session=a; theme=dark; remember_web=b; XSRF-TOKEN=c").Get("/").AssertOK()

	if strings.TrimSpace(got) != "theme=dark" {
		t.Errorf("the storefront got %q", got)
	}
}

func TestTheFrontPageSendsShoppersToAShopHostedElsewhere(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"STOREFRONT_URL": "https://shop.example.net/"})).WithoutRedirects()

	client.Get("/").AssertStatus(http.StatusFound).AssertHeader("Location", "https://shop.example.net")
	client.Get("/nothing").AssertNotFound()
	client.GetJSON("/api/storefront/store").AssertOK()
}

func TestTheFrontPageNeverRedirectsToItself(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"STOREFRONT_URL": "https://example.com"})).WithoutRedirects()

	client.Get("/").AssertOK().AssertSee("is running on Slate")
}
