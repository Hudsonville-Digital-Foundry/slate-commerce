package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

func syncPath(c models.SyncConnection) string {
	return "/admin/sync/connections/" + strconv.FormatInt(c.ID, 10)
}

func TestSyncIsSetUpInTheAdmin(t *testing.T) {
	s := newSync(t)
	s.shopify.add("Mug", "MUG", "10.00", 5)
	s.woo.add("Mug", "MUG", "12.00", 3)
	owner := signIn(s.client, models.RoleOwner)

	form := obj{"connector": "shopify", "name": "", "settings": obj{"shop": "my-shop.myshopify.com", "client_id": "id", "client_secret": "top-secret"}}
	page := owner.PostJSON("/admin/sync/connections", form)
	page.AssertInertia("Admin/Sync/Connection").AssertProp("connection.name", "Shopify").AssertProp("connection.sends", false).
		AssertProp("stored", []string{"client_secret"})
	if strings.Contains(page.Body, "top-secret") {
		t.Error("the page contains a secret")
	}
	woo := s.connect("woocommerce")

	shopify, err := model.Query[models.SyncConnection]().WhereEq("connector", "shopify").First(s.ctx)
	must(t, err)

	// Nobody can allow what they haven't been able to look at...
	owner.PutJSON(syncPath(woo)+"/switches", obj{"sends": true}).AssertInvalid("sends")
	s.run()

	owner.PutJSON("/admin/sync/rules", obj{"rules": []obj{{"field": "price", "mode": "one_way", "connection_id": nil}}}).AssertInvalid("rules.0")
	owner.PutJSON("/admin/sync/rules", obj{"rules": []obj{{"field": "price", "mode": "one_way", "connection_id": shopify.ID}}}).AssertOK()
	owner.PutJSON(syncPath(woo)+"/switches", obj{"sends": true}).AssertInvalid("sends")
	s.run()

	owner.Get("/admin/sync").AssertInertia("Admin/Sync/Index").AssertProp("connections.2.waiting.products", 1)

	owner.PutJSON(syncPath(woo)+"/switches", obj{"sends": true}).AssertOK()
	s.run()
	s.healthy()
	s.want("price", s.woo.sku("MUG")["regular_price"], "10.00")

	record, err := model.Query[models.SyncRecord]().First(s.ctx)
	must(t, err)
	owner.Get("/admin/sync/products?search=mug").AssertInertia("Admin/Sync/Products")
	owner.Get("/admin/sync/products/" + strconv.FormatInt(record.SyncProductID, 10)).AssertInertia("Admin/Sync/Product")

	job, err := model.Query[models.SyncJob]().OrderByDesc("id").First(s.ctx)
	must(t, err)
	owner.Get("/admin/sync/jobs/" + strconv.FormatInt(job.ID, 10)).AssertInertia("Admin/Sync/Job")

	owner.Delete(syncPath(woo)).AssertInertia("Admin/Sync/Index")
}

func TestSyncConnectionsAreForOwners(t *testing.T) {
	s := newSync(t)
	woo := s.connect("woocommerce")
	manager := signIn(s.client, models.RoleManager)

	manager.Get(syncPath(woo)).AssertForbidden()
	manager.PutJSON(syncPath(woo)+"/switches", obj{"sends": true}).AssertForbidden()
	manager.PutJSON("/admin/sync/rules", obj{"rules": []obj{}}).AssertForbidden()
	manager.Get("/admin/sync")
	manager.PostJSON(syncPath(woo)+"/reads", obj{}).AssertOK()
}

func TestSyncRefusesAccountsThatDoNotFit(t *testing.T) {
	s := newSync(t)
	owner := signIn(s.client, models.RoleOwner)
	s.connect("woocommerce")

	form := obj{"connector": "woocommerce", "settings": obj{"site": "https://woo.example.com", "key": "ck", "secret": "cs"}}
	owner.PostJSON("/admin/sync/connections", form).AssertInvalid("settings")
	owner.PostJSON("/admin/sync/connections", obj{"connector": "lightspeed", "settings": obj{}}).AssertInvalid("settings.client_id")
	owner.PostJSON("/admin/sync/connections", obj{"connector": "nothing"}).AssertInvalid("connector")

	count, err := model.Query[models.SyncConnection]().Count(s.ctx)
	must(t, err)
	s.want("connections", count, 1)
}

func TestSyncSignInKeepsToOneAccount(t *testing.T) {
	s := newSync(t)
	s.lightspeed.add("Mug", "MUG", "12.00", 5)
	lightspeed := s.connect("lightspeed")
	owner := signIn(s.client, models.RoleOwner)
	id := strconv.FormatInt(lightspeed.ID, 10)

	secrets := lightspeed.Secrets.Value
	unchanged := func(when string) {
		t.Helper()
		s.want("token after "+when, s.reload(lightspeed).Secrets.Value["token"], secrets["token"])
	}

	owner.Get("/admin/sync/authorized?code=abc&state=" + id + ".").AssertInertia("Admin/Sync/Connection")
	unchanged("a sign-in that nobody started")

	address, err := syncing.StartSignIn(s.ctx, lightspeed)
	must(t, err)
	parsed, err := url.Parse(address)
	must(t, err)

	owner.Get("/admin/sync/authorized?code=abc&state=" + id + ".wrong")
	unchanged("a forged sign-in")

	s.lightspeed.account = "88"
	owner.Get("/admin/sync/authorized?code=abc&state=" + parsed.Query().Get("state"))
	unchanged("signing in to another account")
	s.want("account", s.reload(lightspeed).Account, "77")
}

func TestSyncSignsInToLightspeed(t *testing.T) {
	s := newSync(t)
	owner := signIn(s.client, models.RoleOwner)

	c, err := syncing.Connect(s.ctx, "lightspeed", "", map[string]string{"client_id": "id", "client_secret": "secret", "sku": "custom SKU"})
	must(t, err)

	state := func() string {
		t.Helper()

		address, err := syncing.StartSignIn(s.ctx, c)
		must(t, err)
		parsed, err := url.Parse(address)
		must(t, err)

		return parsed.Query().Get("state")
	}

	for code, message := range map[string]string{
		"invalid_client":  "Lightspeed didn't accept the client ID and secret. Enter them again",
		"invalid_grant":   "Lightspeed didn't accept the sign-in code, which only works once and for a minute. Sign in again",
		"invalid_request": "Lightspeed refused the sign-in: Something is missing. Check the hint",
	} {
		s.lightspeed.refusal = obj{"error": code, "error_description": "Something is missing.", "hint": "Check the hint"}

		_, err := syncing.FinishSignIn(s.ctx, url.Values{"code": {"abc"}, "state": {state()}})
		s.want("problem after "+code, fmt.Sprint(err), "The sign-in didn't work: "+message)
	}

	s.lightspeed.refusal = nil
	owner.Get("/admin/sync/authorized?code=abc&state=" + state())
	s.want("account", s.reload(c).Account, "77")
	s.want("sends", s.reload(c).Sends, false)
}

func TestSyncOnlyListensToGenuineNotifications(t *testing.T) {
	s := newSync(t)
	shopify := s.connect("shopify")
	s.run()

	body := `{"id":1}`
	mac := hmac.New(sha256.New, []byte("secret"))
	mac.Write([]byte(body))
	path := "/api/sync/" + strconv.FormatInt(shopify.ID, 10) + "/notifications"

	notify := func(signature string) int {
		return s.client.WithHeader("X-Shopify-Hmac-Sha256", signature).PostJSON(path, obj{"id": 1}).Status
	}

	before := s.reload(shopify).DueAt
	s.want("status of a forged notification", notify("forged"), http.StatusUnauthorized)
	s.want("next read", s.reload(shopify).DueAt.Equal(before), true)

	s.want("status of a genuine one", notify(base64.StdEncoding.EncodeToString(mac.Sum(nil))), http.StatusNoContent)
	s.want("next read is sooner", s.reload(shopify).DueAt.Before(before), true)
}

func TestSettingsShowTheAddressToGiveTheOtherSystem(t *testing.T) {
	s := newSync(t)
	owner := signIn(s.client, models.RoleOwner)

	connect, modules := owner.Get("/admin/sync/connections/create").Body, owner.Get("/admin/modules").Body

	for _, want := range []struct{ page, label, url string }{
		{connect, "Callback URL", "/admin/sync/authorized"},
		{connect, "Accepted URL", "/admin/sync/authorized"},
		{connect, "Redirect URI", "/admin/sync/authorized"},
		{connect, "Endpoint for account deletion notices", "/api/ebay/account-deletions/{client_id}"},
		{modules, "Endpoint URL", "/api/webhooks/payments/stripe"},
		{modules, "Webhook URL", "/api/webhooks/payments/paypal"},
		{modules, "Notification URL", "/api/webhooks/square"},
		{modules, "Webhook for incoming messages", "/api/webhooks/texts/twilio"},
	} {
		address := `"address":{"label":"` + want.label + `","url":"http://localhost:8000` + want.url + `"}`
		if !strings.Contains(html.UnescapeString(want.page), address) {
			t.Errorf("no page shows %s", address)
		}
	}
}

func TestModulesPageLeavesConnectionsToSync(t *testing.T) {
	s := newSync(t)
	owner := signIn(s.client, models.RoleOwner)

	if page := owner.Get("/admin/modules").AssertOK(); strings.Contains(page.Body, "Lightspeed") {
		t.Error("connectors are listed as modules")
	}
	owner.Get("/admin/sync/connections/create").AssertInertia("Admin/Sync/Create").AssertPropCount("systems", 6)
}
