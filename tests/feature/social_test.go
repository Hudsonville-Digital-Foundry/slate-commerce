package feature_test

import (
	"bytes"
	"image/jpeg"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const socialPath = "/admin/marketing/social"

func goSocial(t testing.TB, client *laraveltest.Client, after time.Duration) {
	t.Helper()
	client.Travel(after)
	must(t, client.Tick("social"))
}

func onlyAccount(t testing.TB, client *laraveltest.Client, name string) models.SocialAccount {
	t.Helper()

	account, err := model.Query[models.SocialAccount]().WhereEq("name", name).First(client.Context())
	must(t, err)

	return account
}

func lastPost(t testing.TB, client *laraveltest.Client) models.SocialPost {
	t.Helper()

	post, err := model.Query[models.SocialPost]().With("deliveries").OrderByDesc("id").First(client.Context())
	must(t, err)

	return post
}

// connectBluesky answers like Bluesky does. Writing a post gets the given
// answers, one after another.
func connectBluesky(t testing.TB, client *laraveltest.Client, writes ...httpclienttest.Answer) (*httpclienttest.Fake, models.SocialAccount) {
	t.Helper()

	fake := httpclienttest.New(client).PreventStrayRequests().
		Respond("bsky.social/xrpc/com.atproto.server.createSession", httpclienttest.JSON(obj{"did": "did:plc:1", "handle": "shop.bsky.social", "accessJwt": "jwt"})).
		Respond("bsky.social/xrpc/com.atproto.repo.uploadBlob", httpclienttest.JSON(obj{"blob": obj{"$type": "blob", "size": 3}}))
	if len(writes) > 0 {
		fake.Respond("bsky.social/xrpc/com.atproto.repo.putRecord", httpclienttest.NewSequence(writes...))
	}

	signIn(client, models.RoleOwner).PostJSON(socialPath+"/accounts", obj{
		"network": "bluesky", "settings": obj{"handle": "@shop.bsky.social", "password": "app-password"},
	}).AssertRedirectContains(socialPath)

	return fake, onlyAccount(t, client, "@shop.bsky.social")
}

func sentTo(fake *httpclienttest.Fake, part string) []*httpclienttest.Request {
	found := []*httpclienttest.Request{}
	for _, request := range fake.Sent() {
		if strings.Contains(request.URL, part) {
			found = append(found, request)
		}
	}

	return found
}

func TestAPostGoesOutAtItsTimeAndOnlyOnce(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public")).Freeze().WithoutRedirects()
	picture := sellWithImage(t, client, photo(t, 3000, 1500, 0))
	fake, account := connectBluesky(t, client, httpclienttest.Status(503), httpclienttest.JSON(obj{"uri": "at://1", "cid": "1"}))
	manager := signIn(client, models.RoleManager)
	at := date.Now(client.Context()).Add(48 * time.Hour)

	manager.PostJSON(socialPath+"/posts", obj{
		"text": "New mugs, see https://corner.shop. #Mugs", "link": "http://localhost:8000/products/mug", "link_title": "Mug",
		"images": []obj{{"url": picture, "alt": "A mug"}}, "accounts": []obj{{"id": account.ID}}, "scheduled_at": at, "action": "schedule",
	}).AssertRedirectContains(socialPath + "/posts/")

	post := lastPost(t, client)
	manager.Get(socialPath+"?month="+at.UTC().Format("2006-01")).AssertOK().AssertProp("posts.0.status", "scheduled").AssertProp("networks.bluesky", "Bluesky")

	goSocial(t, client, 47*time.Hour)
	if len(sentTo(fake, "putRecord")) != 0 {
		t.Fatal("the post went out too early")
	}

	goSocial(t, client, time.Hour)
	client.AssertDatabaseHas("social_posts", db.Values{"id": post.ID, "status": "scheduled"})
	goSocial(t, client, time.Minute)
	goSocial(t, client, time.Hour)
	client.AssertDatabaseHas("social_posts", db.Values{"id": post.ID, "status": "posted"})

	writes := sentTo(fake, "putRecord")
	if len(writes) != 2 {
		t.Fatalf("%d writes", len(writes))
	}

	type write struct {
		Key    string `json:"rkey"`
		Record struct {
			Text      string `json:"text"`
			CreatedAt string `json:"createdAt"`
			Facets    []struct {
				Index struct {
					Start int `json:"byteStart"`
					End   int `json:"byteEnd"`
				} `json:"index"`
				Features []map[string]string `json:"features"`
			} `json:"facets"`
			Embed struct {
				Images []struct {
					Alt         string         `json:"alt"`
					AspectRatio map[string]int `json:"aspectRatio"`
				} `json:"images"`
			} `json:"embed"`
		} `json:"record"`
	}
	first, err := writes[0].JSON[write]()
	must(t, err)
	second, err := writes[1].JSON[write]()
	must(t, err)

	if len(first.Key) != 13 || first.Key != second.Key || first.Record.CreatedAt != second.Record.CreatedAt {
		t.Fatalf("a second try could have made a second post: %+v %+v", first, second)
	}

	marked := map[string]string{}
	for _, facet := range second.Record.Facets {
		marked[second.Record.Text[facet.Index.Start:facet.Index.End]] = facet.Features[0]["uri"] + facet.Features[0]["tag"]
	}
	if marked["https://corner.shop"] != "https://corner.shop" || marked["#Mugs"] != "Mugs" ||
		marked["localhost:8000/products/mug"] != "http://localhost:8000/products/mug?utm_medium=social&utm_source=bluesky" {
		t.Fatalf("links: %v", marked)
	}

	if images := second.Record.Embed.Images; len(images) != 1 || images[0].Alt != "A mug" || images[0].AspectRatio["width"] != 1440 || images[0].AspectRatio["height"] != 720 {
		t.Fatalf("images: %+v", images)
	}
	if _, err := jpeg.Decode(bytes.NewReader(sentTo(fake, "uploadBlob")[0].Body)); err != nil {
		t.Fatal(err)
	}

	manager.Get(page(post)).AssertOK().AssertProp("post.deliveries.0.url", "https://bsky.app/profile/did:plc:1/post/"+first.Key)
}

func page(post models.SocialPost) string { return socialPath + "/posts/" + text(post.ID) }

func TestAPostHasToFitItsNetworks(t *testing.T) {
	client := tests.New(t).Freeze().WithoutRedirects()
	_, account := connectBluesky(t, client)
	manager := signIn(client, models.RoleManager)
	write := func(changes obj) obj {
		form := obj{"text": strings.Repeat("a", 301), "accounts": []obj{{"id": account.ID}}}
		for key, value := range changes {
			form[key] = value
		}

		return form
	}

	manager.PostJSON(socialPath+"/posts", write(obj{"action": "now"})).AssertInvalid("accounts")
	client.AssertDatabaseCount("social_posts", 0)
	manager.PostJSON(socialPath+"/posts", write(obj{"action": "schedule", "text": "Hi", "scheduled_at": date.Now(client.Context())})).AssertInvalid("scheduled_at")
	manager.PostJSON(socialPath+"/posts", write(obj{"action": "now", "text": "Hi", "accounts": []obj{}})).AssertInvalid("accounts")
	manager.PostJSON(socialPath+"/posts", write(obj{"link": "javascript:alert(1)"})).AssertInvalid("link")
	manager.PostJSON(socialPath+"/posts", write(obj{"images": []obj{{"url": "https://elsewhere.example/a.jpg"}}})).AssertInvalid("images")

	manager.PostJSON(socialPath+"/posts", write(nil)).AssertRedirectContains(socialPath + "/posts/")
	post := lastPost(t, client)
	manager.Get(page(post)).AssertOK().AssertProp("problems.0", "@shop.bsky.social: The text is too long for Bluesky. It has 301 of 300 characters.")

	// Another text for one account can make it fit...
	at := date.Now(client.Context()).Add(time.Hour)
	manager.PutJSON(page(post), write(obj{"accounts": []obj{{"id": account.ID, "text": "Short"}}, "action": "schedule", "scheduled_at": at})).AssertRedirectContains("")
	manager.PutJSON(page(post), write(nil)).AssertInvalid("text")
	manager.DeleteJSON(page(post)).AssertInvalid("post")
	signIn(client, models.RoleOwner).DeleteJSON(socialPath + "/accounts/" + text(account.ID)).AssertInvalid("account")

	manager.DeleteJSON(page(post) + "/schedule").AssertRedirectContains("")
	client.AssertDatabaseHas("social_posts", db.Values{"id": post.ID, "status": "draft"})
	client.AssertDatabaseHas("social_deliveries", db.Values{"social_post_id": post.ID, "status": "draft", "text": "Short"})
	manager.PostJSON(page(post)+"/copies", obj{}).AssertRedirectContains("")
	client.AssertDatabaseCount("social_posts", 2)

	manager.Get(socialPath + "/accounts/create").AssertForbidden()
	manager.PostJSON(socialPath+"/accounts", obj{"network": "bluesky"}).AssertForbidden()
}

func TestAPostThatIsLateStaysBehind(t *testing.T) {
	client := tests.New(t).Freeze().WithoutRedirects()
	fake, account := connectBluesky(t, client, httpclienttest.JSON(obj{"uri": "at://1"}))
	manager := signIn(client, models.RoleManager)
	at := date.Now(client.Context()).Add(time.Hour)
	manager.PostJSON(socialPath+"/posts", obj{"text": "Today only", "accounts": []obj{{"id": account.ID}}, "scheduled_at": at, "action": "schedule"}).AssertRedirectContains("")

	goSocial(t, client, 26*time.Hour)
	post := lastPost(t, client)
	if post.Status != models.PostFailed || len(sentTo(fake, "putRecord")) != 0 {
		t.Fatalf("post: %+v", post)
	}

	manager.PostJSON(page(post)+"/retries", obj{}).AssertRedirectContains("")
	goSocial(t, client, 0)
	client.AssertDatabaseHas("social_posts", db.Values{"id": post.ID, "status": "posted"})
	manager.PostJSON(page(post)+"/retries", obj{}).AssertInvalid("post")
}

// signInAt walks an owner through a network's sign-in.
func signInAt(t testing.TB, client *laraveltest.Client, network, host string) {
	t.Helper()

	owner := signIn(client, models.RoleOwner)
	owner.PostJSON(socialPath+"/accounts", obj{"network": network, "settings": obj{"app_id": "app", "app_secret": "secret"}}).
		AssertRedirectContains(socialPath + "/accounts/")

	account, err := model.Query[models.SocialAccount]().WhereEq("account", "").First(client.Context())
	must(t, err)

	address, err := url.Parse(owner.Get(socialPath + "/accounts/" + text(account.ID) + "/sign-in").AssertRedirectContains("").Header.Get("Location"))
	must(t, err)

	query := address.Query()
	if address.Host != host || query.Get("client_id") != "app" || query.Get("redirect_uri") != "http://localhost:8000"+socialPath+"/authorized" {
		t.Fatalf("sign in at %s", address)
	}

	back := socialPath + "/authorized?code=code&state="
	owner.Get(back + text(account.ID) + ".wrong").AssertRedirectContains("/accounts/" + text(account.ID))
	client.AssertDatabaseHas("social_accounts", db.Values{"id": account.ID, "account": ""})
	owner.Get(back + url.QueryEscape(query.Get("state"))).AssertRedirectContains(socialPath)
}

func TestInstagramGetsAPreparedPost(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public")).Freeze().WithoutRedirects()
	picture := sellWithImage(t, client, photo(t, 400, 1000, 0))
	state := "IN_PROGRESS"
	fake := httpclienttest.New(client).PreventStrayRequests().
		Respond("api.instagram.com/oauth/access_token", httpclienttest.JSON(obj{"data": []obj{{"access_token": "short"}}})).
		Respond("graph.instagram.com/access_token*", httpclienttest.JSON(obj{"access_token": "long", "expires_in": 5184000})).
		Respond("graph.instagram.com/v26.0/me*", httpclienttest.JSON(obj{"user_id": "17", "username": "shop"})).
		Respond("graph.instagram.com/v26.0/17/media", httpclienttest.JSON(obj{"id": "c1"})).
		Respond("graph.instagram.com/v26.0/c1*", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			return httpclienttest.JSON(obj{"status_code": state, "status": "Working on it"})
		})).
		Respond("graph.instagram.com/v26.0/17/media_publish", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			state = "PUBLISHED"

			return httpclienttest.FailedConnection()
		}))
	signInAt(t, client, "instagram", "www.instagram.com")
	account := onlyAccount(t, client, "@shop")
	manager := signIn(client, models.RoleManager)
	form := obj{"text": "Mug", "link": "https://corner.shop", "accounts": []obj{{"id": account.ID}}, "action": "now"}

	manager.PostJSON(socialPath+"/posts", form).AssertInvalid("accounts")
	form["images"] = []obj{{"url": picture, "alt": "A mug"}, {"url": picture}}
	manager.PostJSON(socialPath+"/posts", form).AssertRedirectContains("")

	goSocial(t, client, 0)
	goSocial(t, client, time.Minute)
	client.AssertDatabaseHas("social_posts", db.Values{"id": lastPost(t, client).ID, "status": "scheduled"})
	if made := sentTo(fake, "/17/media"); len(made) != 2 || made[0].Data()["alt_text"] != "A mug" || made[0].Data()["is_carousel_item"] != "true" {
		t.Fatalf("%d containers", len(made))
	}

	// The answer about publishing gets lost, so Slate has to find out by itself
	// that the post is there...
	state = "FINISHED"
	goSocial(t, client, time.Minute)
	goSocial(t, client, time.Minute)
	goSocial(t, client, time.Hour)
	client.AssertDatabaseHas("social_posts", db.Values{"id": lastPost(t, client).ID, "status": "posted"})

	made := sentTo(fake, "/17/media")
	if len(made) != 4 || made[2].Data()["children"] != "c1,c1" || made[2].Data()["caption"] != "Mug" || made[3].Data()["creation_id"] != "c1" {
		t.Fatalf("%d requests", len(made))
	}

	// Instagram takes nothing narrower than 4:5...
	shown, err := url.Parse(made[0].Data()["image_url"].(string))
	must(t, err)
	size, err := jpeg.DecodeConfig(strings.NewReader(client.Get(shown.Path).AssertOK().Body))
	must(t, err)
	if size.Width != 800 || size.Height != 1000 {
		t.Fatalf("size: %dx%d", size.Width, size.Height)
	}
}

func TestOneFacebookSignInConnectsEveryPage(t *testing.T) {
	client := tests.New(t).Freeze().WithoutRedirects()
	pages := []obj{{"id": "1", "name": "Corner Shop", "access_token": "one"}, {"id": "2", "name": "Outlet", "access_token": "two"}}
	fake := httpclienttest.New(client).PreventStrayRequests().
		Respond("graph.facebook.com/v26.0/oauth/access_token", httpclienttest.JSON(obj{"access_token": "person"})).
		Respond("graph.facebook.com/v26.0/me/accounts*", httpclienttest.JSON(obj{"data": pages})).
		Respond("graph.facebook.com/v26.0/1/feed", httpclienttest.FailedConnection()).
		Respond("graph.facebook.com/v26.0/1/published_posts*", httpclienttest.JSON(obj{"data": []obj{{"id": "1_9", "message": "Hello  there", "permalink_url": "https://facebook.com/1/posts/9"}}})).
		Respond("graph.facebook.com/v26.0/2/feed", httpclienttest.JSON(obj{"error": obj{"code": 190, "message": "Session expired"}}).WithStatus(400))
	signInAt(t, client, "facebook", "www.facebook.com")
	shop, outlet := onlyAccount(t, client, "Corner Shop"), onlyAccount(t, client, "Outlet")

	signIn(client, models.RoleManager).PostJSON(socialPath+"/posts", obj{
		"text": "Hello there", "link": "https://corner.shop", "accounts": []obj{{"id": shop.ID}, {"id": outlet.ID}}, "action": "now",
	}).AssertRedirectContains("")
	goSocial(t, client, 0)
	goSocial(t, client, time.Minute)

	if sent := sentTo(fake, "/1/feed"); len(sent) != 1 || sent[0].Data()["link"] != "https://corner.shop" || sent[0].Data()["access_token"] != "one" {
		t.Fatalf("%d posts", len(sent))
	}
	client.AssertDatabaseHas("social_deliveries", db.Values{"social_account_id": shop.ID, "status": "posted", "url": "https://facebook.com/1/posts/9"})
	client.AssertDatabaseHas("social_deliveries", db.Values{"social_account_id": outlet.ID, "status": "failed"})
	client.AssertDatabaseHas("social_posts", db.Values{"status": "failed"})
	if onlyAccount(t, client, "Outlet").Problem == "" {
		t.Fatal("nobody hears that the sign-in expired")
	}

	// Connecting again finds the same pages...
	signInAt(t, client, "facebook", "www.facebook.com")
	client.AssertDatabaseCount("social_accounts", 2)
	if onlyAccount(t, client, "Outlet").Problem != "" {
		t.Fatal("the new sign-in didn't help")
	}
}

func TestSignInsAreRenewedEveryWeek(t *testing.T) {
	client := tests.New(t).Freeze().WithoutRedirects()
	expired := httpclienttest.JSON(obj{"error": obj{"code": 190, "message": "Expired"}}).WithStatus(400)
	fake := httpclienttest.New(client).PreventStrayRequests().
		Respond("graph.threads.com/oauth/access_token", httpclienttest.JSON(obj{"access_token": "short", "user_id": 5})).
		Respond("graph.threads.com/access_token*", httpclienttest.JSON(obj{"access_token": "first"})).
		Respond("graph.threads.com/v1.0/me*", httpclienttest.JSON(obj{"id": "5", "username": "shop"})).
		Respond("graph.threads.com/refresh_access_token*", httpclienttest.NewSequence(httpclienttest.JSON(obj{"access_token": "second"}), expired))
	signInAt(t, client, "threads", "threads.com")

	goSocial(t, client, 6*day)
	if len(sentTo(fake, "refresh")) != 0 {
		t.Fatal("renewed too early")
	}
	goSocial(t, client, day)
	if token := onlyAccount(t, client, "@shop").Secrets.Value["token"]; token != "second" {
		t.Fatalf("token: %s", token)
	}
	goSocial(t, client, 7*day)
	if onlyAccount(t, client, "@shop").Problem == "" {
		t.Fatal("nobody hears that the sign-in expired")
	}
	signIn(client, models.RoleOwner).Get(socialPath + "/accounts/" + text(onlyAccount(t, client, "@shop").ID)).AssertOK().AssertPropMissing("values.app_secret")
}
