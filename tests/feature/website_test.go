package feature_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/redirects"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func newest(t testing.TB, client *laraveltest.Client) models.Article {
	t.Helper()
	article, err := model.Query[models.Article]().OrderByDesc("id").First(client.Context())
	must(t, err)

	return article
}

// listen adds a webhook, and returns what tells which events it would get.
func listen(t testing.TB, client *laraveltest.Client) func() string {
	t.Helper()
	must(t, model.Create(client.Context(), &models.WebhookEndpoint{
		URL: "https://build.example.com", Secret: crypt.NewEncrypted("x"), Topics: db.NewJSON([]string{"article.published", "article.unpublished"}), Active: true,
	}))

	return func() string {
		t.Helper()
		events, err := model.Query[models.OutboxEvent]().OrderBy("id").Get(client.Context())
		must(t, err)

		topics := make([]string, len(events))
		for i, event := range events {
			topics[i] = strings.TrimPrefix(event.Topic, "article.")
		}

		return strings.Join(topics, " ")
	}
}

func post(title, body string, publish bool) obj {
	return obj{"kind": "post", "title": title, "body": body, "tags": []string{"News"}, "author": "Ada", "publish": publish}
}

func TestThePublicSeesOnlyWhatIsPublished(t *testing.T) {
	client := tests.New(t)
	events := listen(t, client)
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	manager.PostJSON("/admin/website/articles", post("Hello world", "<p>First</p><script>alert(1)</script>", false)).AssertFound()
	path := "/admin/website/articles/" + text(newest(t, client).ID)
	manager.Get(path).AssertProp("article.status", "draft").AssertProp("article.handle", "hello-world").AssertProp("article.body", "<p>First</p>")
	client.Get("/api/storefront/posts/hello-world").AssertNotFound()
	client.Get("/api/storefront/posts").AssertJSONPath("meta.total", 0)

	manager.PutJSON(path, post("Hello world", "<p>First</p>", true)).AssertFound()
	client.Get("/api/storefront/posts/hello-world").AssertOK().AssertJSONPath("body_html", "<p>First</p>").AssertJSONPath("author", "Ada")
	client.Get("/api/storefront/pages/hello-world").AssertNotFound()

	// What is saved after that waits until it is published too...
	manager.PutJSON(path, post("Secret plans", "<p>Second</p>", false)).AssertFound()
	manager.Get(path).AssertProp("article.changed", true).AssertProp("article.status", "published").AssertProp("article.title", "Secret plans")
	if seen := client.Get("/api/storefront/posts").Body; strings.Contains(seen, "Secret") || strings.Contains(seen, "Second") {
		t.Errorf("the public sees a draft: %s", seen)
	}

	manager.DeleteJSON(path+"/publication", nil).AssertFound()
	client.Get("/api/storefront/posts").AssertJSONPath("meta.total", 0)
	manager.Get("/admin/website?search=secret").AssertPropCount("articles.data", 1).AssertProp("articles.data.0.status", "draft")
	manager.DeleteJSON(path, nil).AssertFound()
	client.AssertDatabaseCount("articles", 0)

	if got := events(); got != "published unpublished" {
		t.Errorf("webhooks got %q", got)
	}

	signIn(client, models.RoleFulfillment).Get("/admin/website").AssertForbidden()
}

func TestAPostWaitsForItsTime(t *testing.T) {
	client := tests.New(t)
	events := listen(t, client)
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	later := post("Big sale", "<p>Come by</p>", true)
	later["published_at"] = date.Now(client.Context()).Add(time.Hour)
	manager.PostJSON("/admin/website/articles", later).AssertFound()
	manager.Get("/admin/website").AssertProp("articles.data.0.status", "scheduled")
	must(t, articles.Work(client.Context()))
	client.Get("/api/storefront/posts/big-sale").AssertNotFound()
	if got := events(); got != "" {
		t.Errorf("webhooks got %q too early", got)
	}

	client.Travel(2 * time.Hour)
	client.Get("/api/storefront/posts/big-sale").AssertOK()
	must(t, articles.Work(client.Context()))
	must(t, articles.Work(client.Context()))
	if got := events(); got != "published" {
		t.Errorf("webhooks got %q", got)
	}

	// It can't be hidden by a date in the future without anyone noticing...
	later["published_at"] = date.Now(client.Context()).Add(time.Hour)
	manager.PutJSON("/admin/website/articles/"+text(newest(t, client).ID), later).AssertInvalid("published_at")
	client.Get("/api/storefront/posts/big-sale").AssertOK()
}

func TestAnAddressThatChangesLeadsToTheNewOne(t *testing.T) {
	client := tests.New(t)
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	manager.PostJSON("/admin/website/articles", obj{"kind": "page", "title": "Shipping", "publish": true}).AssertFound()
	path := "/admin/website/articles/" + text(newest(t, client).ID)
	rename := func(handle string) {
		t.Helper()
		manager.PutJSON(path, obj{"kind": "page", "title": "Shipping", "handle": handle}).AssertFound()
	}
	leads := func(from, want string) {
		t.Helper()
		to, _, err := redirects.Find(client.Context(), from)
		must(t, err)
		if to != want {
			t.Errorf("%s leads to %q, not %q", from, to, want)
		}
	}

	rename("delivery")
	client.Get("/api/storefront/pages/delivery").AssertOK()
	leads("/pages/shipping", "/pages/delivery")

	rename("shipping")
	leads("/pages/delivery", "/pages/shipping")
	leads("/pages/shipping", "")

	manager.PostJSON("/admin/website/articles", obj{"kind": "page", "title": "Shipping"}).AssertInvalid("handle")
	manager.PostJSON("/admin/website/articles", obj{"kind": "post", "title": "Shipping"}).AssertFound()
}

func TestEachStoreHasItsOwnPages(t *testing.T) {
	client := tests.New(t)
	second, _ := secondStore(t, client)
	manager := signIn(client, models.RoleManager).WithoutRedirects()
	about := obj{"kind": "page", "title": "About us", "publish": true}

	manager.PostJSON("/admin/website/articles", about).AssertFound()
	first := newest(t, client)
	client.Get(sodas + "/api/storefront/pages/about-us").AssertNotFound()

	manager.WithHeader("X-Store", text(second.ID)).PostJSON("/admin/website/articles", about).AssertFound()
	client.Get(sodas+"/api/storefront/pages/about-us").AssertOK().AssertJSONPath("id", newest(t, client).ID)
	manager.WithHeader("X-Store", text(second.ID)).DeleteJSON("/admin/website/articles/"+text(first.ID), nil).AssertNotFound()
}

func TestGuidesForStaffStayOffTheWebsite(t *testing.T) {
	client := tests.New(t)
	guide := models.Article{Kind: models.ArticleGuide}
	must(t, articles.Write(client.Context(), &guide, "joy-con", articles.Text{Title: "Joy-Con"}))
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	client.Get("/api/storefront/posts/joy-con").AssertNotFound()
	client.Get("/api/storefront/pages/joy-con").AssertNotFound()
	manager.Get("/admin/website/articles/" + text(guide.ID)).AssertNotFound()
	manager.Get("/admin/website").AssertPropCount("articles.data", 0)
	manager.PostJSON("/admin/website/articles", obj{"kind": "guide", "title": "Joy-Con"}).AssertInvalid("kind")
	manager.PostJSON("/admin/website/articles", obj{"kind": "post"}).AssertInvalid("title")
}

func TestPicturesInAPostComeInSeveralSizes(t *testing.T) {
	client := tests.New(t)
	manager := signIn(client, models.RoleManager).WithoutRedirects()
	address := upload(manager, photo(t, 1200, 600, 0)).AssertCreated().JSON[obj]()["url"].(string)

	written := post("Pictures", `<p>Look</p><img src="`+address+`" alt="Two colors"><img src="https://elsewhere.example/a.png" alt="">`, true)
	written["image_url"], written["image_alt"] = address, "Two colors"
	manager.PostJSON("/admin/website/articles", written).AssertFound()

	current, err := articles.Current(client.Context(), newest(t, client))
	must(t, err)
	if !strings.HasPrefix(current.ImageURL, "/storage/") || !strings.Contains(current.Body, `src="/storage/`) {
		t.Errorf("it keeps where the image is today: %s, %s", current.ImageURL, current.Body)
	}

	shown := client.Get("/api/storefront/posts/pictures").AssertOK().JSON[obj]()
	body := shown["body_html"].(string)
	for _, part := range []string{`srcset="`, `width="1200"`, `height="600"`, `alt="Two colors"`, `src="https://elsewhere.example/a.png"`} {
		if !strings.Contains(body, part) {
			t.Errorf("%s isn't in %s", part, body)
		}
	}
	if picture := shown["image"].(obj); picture["alt"] != "Two colors" || picture["url"] == "" {
		t.Errorf("the picture is %v", picture)
	}
}

func TestPostsArePickedByTag(t *testing.T) {
	client := tests.New(t)
	for title, tags := range map[string][]string{"One": {"News", "Board games"}, "Two": {"News"}, "Three": nil} {
		article := models.Article{StoreID: models.FirstStore, Kind: models.ArticlePost}
		must(t, articles.Write(client.Context(), &article, "", articles.Text{Title: title, Tags: tags}))
		must(t, articles.Publish(client.Context(), &article, nil))
	}

	client.Get("/api/storefront/posts?tag=News").AssertJSONPath("meta.total", 2)
	client.Get("/api/storefront/posts?tag=Board+games").AssertJSONPath("meta.total", 1).AssertJSONPath("data.0.title", "One")
	client.Get("/api/storefront/posts?per_page=1").AssertJSONPath("meta.total", 3).AssertJSONPath("meta.last_page", 3)
}

func TestPostsAndPagesAreImported(t *testing.T) {
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(photo(t, 900, 300, 0))
	}))
	defer old.Close()

	client := tests.New(t)
	ctx := client.Context()
	csv := "Handle,Title,Author,Body HTML,Summary HTML,Tags,Published,Published At,Image Src,Image Alt Text,Blog: Handle,Metafield: title_tag\n" +
		`25-years,25 Years,Bo,"<h1>Thanks</h1><p>Hi <img src=""` + old.URL + `/a.jpg""></p>",<p>Fish &amp; chips</p>,"party, news",TRUE,2023-01-19 18:20:07 +0200,` + old.URL + `/a.jpg,Cake,news,We are 25` + "\n" +
		`draft-night,Draft night,Bo,<p>Soon</p>,,,FALSE,,,,events,` + "\n"

	result := importCSV(t, ctx, importer.Posts, csv)
	if result.Created != 2 || result.Skipped != 0 {
		t.Fatalf("the import is %+v", result)
	}
	if again := importCSV(t, ctx, importer.Posts, csv); again.Created != 0 || again.Updated != 2 {
		t.Errorf("importing again: %+v", again)
	}

	shown := client.Get("/api/storefront/posts/25-years").AssertOK().
		AssertJSONPath("title", "25 Years").AssertJSONPath("summary", "Fish & chips").AssertJSONPath("seo_title", "We are 25").
		JSON[obj]()
	if at, err := time.Parse(time.RFC3339, shown["published_at"].(string)); err != nil || !at.Equal(time.Date(2023, 1, 19, 16, 20, 7, 0, time.UTC)) {
		t.Errorf("published at %v", shown["published_at"])
	}
	if !strings.HasPrefix(shown["body_html"].(string), "<h2>Thanks</h2>") {
		t.Errorf("the body is %v", shown["body_html"])
	}
	client.Get("/api/storefront/posts?tag=news").AssertJSONPath("meta.total", 1)
	client.Get("/api/storefront/posts/draft-night").AssertNotFound()

	_, err := articles.CopyImages(ctx, func(_ int, _ string, failure error) error { return failure })
	must(t, err)
	if body := client.Get("/api/storefront/posts/25-years").Body; strings.Contains(body, old.URL) {
		t.Errorf("an image is still on the old website: %s", body)
	}

	importCSV(t, ctx, importer.Pages, "Handle,Title,Body HTML,Published\nreturns,Returns,<p>30 days</p>,TRUE\n")
	client.Get("/api/storefront/pages/returns").AssertOK().AssertJSONPath("body_html", "<p>30 days</p>")
}

func TestWebsiteSettingsLeaveTheRestAlone(t *testing.T) {
	client := tests.New(t)
	marketingSettings(t, client.Context(), db.Values{"postal_address": "1 Main St"})
	includeTax(t, client)
	second, _ := secondStore(t, client)
	manager := signIn(client.NewBrowser(), models.RoleManager)
	form := obj{"product_path": "/shop/{handle}", "stock_counts": "low", "low_stock": 3}

	manager.PutJSON("/admin/website/settings", form).AssertRedirectContains("")
	client.AssertDatabaseHas("marketing_settings", db.Values{"store_id": 1, "product_path": "/shop/{handle}", "postal_address": "1 Main St"})
	client.AssertDatabaseHas("storefront_settings", db.Values{"store_id": 1, "stock_counts": "low", "low_stock": 3, "prices_include_tax": true})

	manager.PutJSON("/admin/marketing/settings", obj{"postal_address": "2 Main St", "consent_text": "News", "signup_text": "News"}).AssertRedirectContains("")
	manager.Get("/admin/website/settings").AssertInertia("Admin/Website/Settings").AssertProp("settings.product_path", "/shop/{handle}").AssertProp("settings.low_stock", 3)

	// A store without settings starts with the usual ones...
	there := manager.WithHeader("X-Store", text(second.ID))
	there.PutJSON("/admin/website/settings", form).AssertRedirectContains("")
	client.AssertDatabaseHas("marketing_settings", db.Values{"store_id": second.ID, "product_path": "/shop/{handle}", "consent_text": "Email me with news and offers"})

	form["product_path"] = "/shop"
	manager.PutJSON("/admin/website/settings", form).AssertInvalid("product_path")
}
