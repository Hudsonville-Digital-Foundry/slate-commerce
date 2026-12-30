package feature_test

import (
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/assistants"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/secondstep"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// assistant talks to the store the way that an AI assistant's app does.
type assistant struct {
	t      testing.TB
	client *laraveltest.Client
}

// at is the address that assistants connect to in tests.
func at(client *laraveltest.Client) string {
	return client.Get("/.well-known/oauth-protected-resource/mcp").AssertOK().JSON[obj]()["resource"].(string)
}

func connect(t testing.TB, client *laraveltest.Client, user models.User, canChange bool) assistant {
	t.Helper()
	token, err := assistants.Personal(client.Context(), user.ID, "Claude", at(client), canChange)
	must(t, err)

	return assistant{t, client.NewBrowser().WithToken(token)}
}

func staff(client *laraveltest.Client, role string) models.User {
	return client.Create(factories.User, func(u *models.User) { u.Role = role })
}

func (a assistant) ask(method string, params obj) obj {
	a.t.Helper()
	response := a.client.PostJSON("/mcp", obj{"jsonrpc": "2.0", "id": 7, "method": method, "params": params}).AssertOK()

	var answer obj
	must(a.t, json.Unmarshal([]byte(response.Body), &answer))
	if answer["id"] != float64(7) || answer["jsonrpc"] != "2.0" {
		a.t.Fatalf("the answer isn't to this question: %s", response.Body)
	}

	return answer
}

// try calls a tool, and returns what it said and whether that went well.
func (a assistant) try(tool string, arguments obj) (string, bool) {
	a.t.Helper()
	result, ok := a.ask("tools/call", obj{"name": tool, "arguments": arguments})["result"].(obj)
	if !ok {
		a.t.Fatalf("%s has no result", tool)
	}

	return result["content"].([]any)[0].(obj)["text"].(string), result["isError"] == false
}

func (a assistant) do(tool string, arguments obj) obj {
	a.t.Helper()
	said, ok := a.try(tool, arguments)
	if !ok {
		a.t.Fatalf("%s: %s", tool, said)
	}

	var answer obj
	must(a.t, json.Unmarshal([]byte(said), &answer))

	return answer
}

func (a assistant) refuses(tool string, arguments obj, why string) {
	a.t.Helper()
	if said, ok := a.try(tool, arguments); ok || !strings.Contains(said, why) {
		a.t.Fatalf("%s should say %q, and says %s", tool, why, said)
	}
}

func (a assistant) tools() []string {
	a.t.Helper()
	names := []string{}
	for _, tool := range a.ask("tools/list", nil)["result"].(obj)["tools"].([]any) {
		names = append(names, tool.(obj)["name"].(string))
	}

	return names
}

func TestAssistantsLookThingsUp(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	variant := sell(t, ctx, "Blue mug", 1800, 4)
	claude := connect(t, client, staff(client, models.RoleOwner), true)

	found := claude.do("products_list", obj{"search": "mug"})["products"].(obj)["data"].([]any)
	if len(found) != 1 || found[0].(obj)["title"] != "Blue mug" {
		t.Fatalf("found %v", found)
	}

	product := claude.do("products_get", obj{"product_id": variant.ProductID})["product"].(obj)
	if product["variants"].([]any)[0].(obj)["price"] != float64(1800) {
		t.Fatalf("the product is %v", product)
	}

	claude.refuses("products_get", obj{"product_id": 9999}, "nothing with this ID")
	claude.refuses("products_get", obj{}, "product_id is missing")
	claude.refuses("products_list", obj{"query": "mug"}, "It takes page, search, status, store_id")
}

func TestAssistantsChangeOnlyWhatTheySay(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	claude := connect(t, client, staff(client, models.RoleOwner), true)

	made := claude.do("products_create", obj{
		"title": "Dice", "tags": []string{"games"}, "options": []string{"Color"},
		"variants": []obj{{"option_values": []string{"Red"}, "price": 500, "sku": "RED"}, {"option_values": []string{"Blue"}, "price": 600, "sku": "BLUE"}},
	})
	id := int64(made["id"].(float64))

	product := client.Find[models.Product](id)
	must(t, model.Load(ctx, &product, "variants"))
	if product.Status != models.ProductDraft || !product.Variants[0].TrackInventory || !product.Variants[1].Taxable {
		t.Fatalf("a new product is %+v", product)
	}

	claude.do("products_update", obj{"product_id": id, "title": "Dice set", "variants": []obj{
		{"id": product.Variants[0].ID, "price": 550}, {"id": product.Variants[1].ID},
	}})

	changed := client.Find[models.Product](id)
	must(t, model.Load(ctx, &changed, "variants"))
	if changed.Title != "Dice set" || len(changed.Tags.V) != 1 || len(changed.Variants) != 2 {
		t.Fatalf("the product is %+v", changed)
	}
	if red, blue := changed.Variants[0], changed.Variants[1]; red.Price != 550 || red.SKU != "RED" || blue.Price != 600 || blue.SKU != "BLUE" {
		t.Fatalf("the variants are %+v", changed.Variants)
	}

	// What the admin says about a mistake reaches the assistant...
	claude.refuses("products_update", obj{"product_id": id, "title": ""}, "title: ")
	claude.refuses("products_create", obj{"title": "Cup", "variants": []obj{{"sku": "CUP"}}}, "variants[].price is missing")

	// A stock count needs all it takes, because nothing says what it was.
	claude.refuses("inventory_set", obj{"variant_id": product.Variants[0].ID, "location_id": mainLocation(t, ctx)}, "Send on_hand too")
	claude.do("inventory_set", obj{"variant_id": product.Variants[0].ID, "location_id": mainLocation(t, ctx), "on_hand": 12})
	if onHand, _ := level(t, ctx, product.Variants[0].ID); onHand != 12 {
		t.Fatalf("there are %d on the shelf", onHand)
	}
}

func TestAssistantsNeverGetFurtherThanTheirPerson(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	variant := sell(t, ctx, "Blue mug", 1800, 4)

	role := newRole(t, client, "Stock room", access.ViewProducts, access.ConnectAssistants)
	user := client.Create(factories.User, func(u *models.User) { u.Role, u.RoleID = models.RoleFulfillment, &role.ID })
	claude := connect(t, client, user, true)

	tools := claude.tools()
	if !slices.Contains(tools, "products_list") || slices.Contains(tools, "products_update") || slices.Contains(tools, "orders_list") {
		t.Fatalf("the tools are %v", tools)
	}
	claude.refuses("products_delete", obj{"product_id": variant.ProductID}, "role doesn't allow this")

	// Someone's access counts from one request to the next.
	must(t, model.Update(ctx, &user, db.Values{"role": models.RoleManager, "role_id": nil}))
	claude.client.PostJSON("/mcp", obj{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}).AssertUnauthorized()
	must(t, model.Update(ctx, &user, db.Values{"role": models.RoleOwner}))
	if tools := claude.tools(); !slices.Contains(tools, "products_update") {
		t.Fatalf("an owner's tools are %v", tools)
	}

	must(t, model.Delete(ctx, &user))
	claude.client.PostJSON("/mcp", obj{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}).AssertUnauthorized()
}

func TestAConnectionCanOnlyLookThingsUp(t *testing.T) {
	client := tests.New(t)
	variant := sell(t, client.Context(), "Blue mug", 1800, 4)
	claude := connect(t, client, staff(client, models.RoleOwner), false)

	tools := claude.tools()
	if !slices.Contains(tools, "products_list") || !slices.Contains(tools, "orders_quote") || slices.Contains(tools, "products_update") {
		t.Fatalf("the tools are %v", tools)
	}

	claude.refuses("products_delete", obj{"product_id": variant.ProductID}, "only looks things up")
	if client.Find[models.Product](variant.ProductID).DeletedAt != nil {
		t.Fatal("the product is gone")
	}
}

func TestAssistantsOnlyHaveToolsForModulesThatAreOn(t *testing.T) {
	client := tests.New(t)
	claude := connect(t, client, staff(client, models.RoleOwner), true)

	if slices.Contains(claude.tools(), "repairs_list") {
		t.Fatal("repairs are off")
	}
	claude.refuses("repairs_list", obj{}, "")

	claude.do("modules_update", obj{"module": "repairs", "enabled": true})
	if !slices.Contains(claude.tools(), "repairs_list") {
		t.Fatal("repairs are on")
	}
	claude.do("repairs_list", obj{})

	claude.refuses("modules_update", obj{"module": "stripe", "values": obj{"secret_key": "sk_live_1"}}, "nobody should put it in a conversation")
}

func TestAssistantsNeedTheSecondStepToo(t *testing.T) {
	client := tests.New(t)
	claude := connect(t, client, staff(client, models.RoleOwner), true)
	must(t, secondstep.Require(client.Context(), true))

	claude.refuses("products_list", obj{}, "Set up your second step first.")
}

func TestAssistantsWorkOnOneOfSeveralStores(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	second := models.Store{Name: "Craft Sodas", URL: new("https://sodas.example")}
	must(t, model.Create(ctx, &second))
	claude := connect(t, client, staff(client, models.RoleOwner), true)

	discount := obj{"title": "Ten off", "codes": []string{"TEN"}, "kind": "percentage", "value": 1000, "store": second.ID}
	claude.do("discounts_create", discount)
	made, err := model.Query[models.Discount]().First(ctx)
	must(t, err)
	if made.StoreID != second.ID {
		t.Fatalf("the discount is in store %d", made.StoreID)
	}

	if found := claude.do("discounts_list", obj{"store": second.ID})["discounts"].(obj)["data"].([]any); len(found) != 1 {
		t.Fatalf("the second store has %v", found)
	}
	if found := claude.do("discounts_list", obj{})["discounts"].(obj)["data"].([]any); len(found) != 0 {
		t.Fatalf("the first store has %v", found)
	}

	// A change to a record takes what it leaves out from the same store.
	claude.do("discounts_update", obj{"discount_id": made.ID, "codes": []string{"TEN"}, "active": false, "store": second.ID})
	client.Refresh(&made)
	if made.Active || made.Value != 1000 {
		t.Fatalf("the discount is %+v", made)
	}

	limited := client.Create(factories.User, func(u *models.User) {
		u.Role = models.RoleManager
		u.StoreIDs = new(db.NewJSON([]int64{models.FirstStore}))
	})
	role := newRole(t, client, "Store manager", access.ManageDiscounts, access.ConnectAssistants)
	must(t, model.Update(ctx, &limited, db.Values{"role": models.RoleFulfillment, "role_id": role.ID}))
	theirs := connect(t, client, limited, true)
	theirs.refuses("discounts_list", obj{"store": second.ID}, "no store with this ID")
	theirs.refuses("discounts_delete", obj{"discount_id": made.ID, "store": second.ID}, "")
}

// Both generations of the protocol work, because apps move at their own pace.
func TestAssistantsSpeakTheProtocol(t *testing.T) {
	client := tests.New(t)
	claude := connect(t, client, staff(client, models.RoleOwner), true)

	hello := claude.ask("initialize", obj{"protocolVersion": "2025-06-18", "capabilities": obj{}, "clientInfo": obj{"name": "test"}})["result"].(obj)
	if hello["protocolVersion"] != "2025-06-18" || hello["capabilities"].(obj)["tools"] == nil {
		t.Fatalf("the greeting is %v", hello)
	}
	if other := claude.ask("initialize", obj{"protocolVersion": "1999-01-01"})["result"].(obj); other["protocolVersion"] != "2025-11-25" {
		t.Fatalf("an unknown version gets %v", other["protocolVersion"])
	}
	claude.ask("ping", nil)
	claude.client.PostJSON("/mcp", obj{"jsonrpc": "2.0", "method": "notifications/initialized"}).AssertStatus(202)
	claude.client.Get("/mcp").AssertStatus(405)
	claude.client.WithHeader("Origin", "http://evil.example").PostJSON("/mcp", obj{"jsonrpc": "2.0", "id": 1, "method": "ping"}).AssertForbidden()

	if code := claude.ask("tools/call", obj{"name": "nothing_here"})["error"].(obj)["code"]; code != float64(-32602) {
		t.Fatalf("an unknown tool gets %v", code)
	}

	now := func(version, method, name string, params obj) (int, obj) {
		body := obj{"_meta": obj{"io.modelcontextprotocol/protocolVersion": version, "io.modelcontextprotocol/clientCapabilities": obj{}}}
		maps.Copy(body, params)
		response := claude.client.WithHeader("MCP-Protocol-Version", version).WithHeader("Mcp-Method", method).WithHeader("Mcp-Name", name).
			PostJSON("/mcp", obj{"jsonrpc": "2.0", "id": "a", "method": method, "params": body})
		var answer obj
		must(t, json.Unmarshal([]byte(response.Body), &answer))

		return response.Status, answer
	}

	if status, answer := now("2026-07-28", "server/discover", "", nil); status != 200 || answer["result"].(obj)["resultType"] != "complete" || answer["result"].(obj)["ttlMs"] == nil {
		t.Fatalf("discovery answers %d %v", status, answer)
	}
	if status, answer := now("2026-07-28", "tools/call", "home_get", obj{"name": "home_get", "arguments": obj{}}); status != 200 || answer["result"].(obj)["isError"] != false {
		t.Fatalf("a call answers %d %v", status, answer)
	}
	if status, answer := now("2026-07-28", "tools/call", "products_list", obj{"name": "home_get"}); status != 400 || answer["error"].(obj)["code"] != float64(-32020) {
		t.Fatalf("a header that differs gets %d %v", status, answer)
	}
	if status, answer := now("2030-01-01", "tools/list", "", nil); status != 400 || answer["error"].(obj)["data"].(obj)["requested"] != "2030-01-01" {
		t.Fatalf("a later version gets %d %v", status, answer)
	}
	if status, _ := now("2026-07-28", "sampling/none", "", nil); status != 404 {
		t.Fatalf("an unknown method gets %d", status)
	}

	prompt := claude.ask("prompts/get", obj{"name": "improve_product", "arguments": obj{"product": "Blue mug"}})["result"].(obj)
	if text := prompt["messages"].([]any)[0].(obj)["content"].(obj)["text"].(string); !strings.Contains(text, `"Blue mug"`) {
		t.Fatalf("the prompt says %s", text)
	}
}

func TestAppsSignInToTheStore(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	here := at(client)
	root := strings.TrimSuffix(here, "/mcp")
	app := client.NewBrowser()

	refused := app.PostJSON("/mcp", obj{"jsonrpc": "2.0", "id": 1, "method": "ping"}).AssertUnauthorized()
	if header := refused.Header.Get("WWW-Authenticate"); !strings.Contains(header, `resource_metadata="`+root+`/.well-known/oauth-protected-resource/mcp"`) {
		t.Fatalf("the header is %s", header)
	}
	app.Get("/.well-known/oauth-authorization-server").AssertOK().AssertJSONPath("issuer", root).AssertJSONPath("authorization_endpoint", root+"/admin/assistants/authorize")

	app.PostJSON("/mcp/register", obj{"client_name": "Bad", "redirect_uris": []string{"http://evil.example/back"}}).AssertStatus(400)
	id := app.PostJSON("/mcp/register", obj{"client_name": "Claude", "redirect_uris": []string{"https://claude.ai/api/mcp/auth_callback", "http://localhost/callback"}}).
		AssertStatus(201).JSON[obj]()["client_id"].(string)

	verifier := strings.Repeat("v", 50)
	back := "https://claude.ai/api/mcp/auth_callback"
	ask := func(changes obj) obj {
		asked := obj{
			"response_type": "code", "client_id": id, "redirect_uri": back, "state": "s1", "resource": here,
			"code_challenge": assistants.Challenge(verifier), "code_challenge_method": "S256", "scope": "read write",
		}
		maps.Copy(asked, changes)

		return asked
	}
	query := func(asked obj) string {
		values := url.Values{}
		for name, value := range asked {
			values.Set(name, value.(string))
		}

		return "/admin/assistants/authorize?" + values.Encode()
	}

	client.NewBrowser().WithoutRedirects().Get(query(ask(nil))).AssertRedirectContains("/admin/login")
	user := staff(client, models.RoleOwner)
	owner := client.NewBrowser().ActingAs(&user).WithoutRedirects()
	owner.Get(query(ask(nil))).AssertInertia("ConnectAssistant").AssertProp("app", "Claude").AssertProp("host", "claude.ai").AssertProp("may_change", true)
	owner.Get(query(ask(obj{"redirect_uri": "http://localhost:51234/callback"}))).AssertProp("host", "").AssertProp("problem", "")
	// An app that isn't sure to be who it says never gets anyone back...
	for _, wrong := range []obj{{"redirect_uri": "https://evil.example/back"}, {"client_id": "app_unknown"}} {
		if problem := owner.Get(query(ask(wrong))).AssertOK().Prop[string]("problem"); problem == "" {
			t.Fatalf("%v was fine", wrong)
		}
	}
	client.NewBrowser().ActingAs(new(staff(client, models.RoleManager))).Get(query(ask(nil))).AssertForbidden()

	answer := func(asked obj) url.Values {
		t.Helper()
		response := owner.WithHeader("X-Inertia", "true").PostJSON("/admin/assistants/authorize", asked).AssertStatus(409)
		to, err := url.Parse(response.Header.Get("X-Inertia-Location"))
		must(t, err)
		if to.Host != "claude.ai" || to.Query().Get("iss") != root || to.Query().Get("state") != "s1" {
			t.Fatalf("the app gets %s", to)
		}

		return to.Query()
	}
	if got := answer(ask(obj{"allow": false})); got.Get("error") != "access_denied" {
		t.Fatalf("the app gets %v", got)
	}
	if got := answer(ask(obj{"allow": true, "resource": "https://elsewhere.example/mcp"})); got.Get("error") != "invalid_target" {
		t.Fatalf("the app gets %v", got)
	}

	trade := func(form url.Values) (int, obj) {
		response := app.Post("/mcp/token", form)
		var got obj
		must(t, json.Unmarshal([]byte(response.Body), &got))

		return response.Status, got
	}
	form := func(code string, changes url.Values) url.Values {
		values := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {id}, "redirect_uri": {back}, "code_verifier": {verifier}, "resource": {here}}
		maps.Copy(values, changes)

		return values
	}

	// A code that someone else tries is spent.
	code := answer(ask(obj{"allow": true, "can_change": true})).Get("code")
	for _, attempt := range []url.Values{{"code_verifier": {"guess"}}, nil} {
		if status, got := trade(form(code, attempt)); status != 400 || got["error"] != "invalid_grant" {
			t.Fatalf("the code gave %d %v", status, got)
		}
	}

	code = answer(ask(obj{"allow": true, "can_change": true})).Get("code")
	status, grant := trade(form(code, nil))
	if status != 200 || grant["scope"] != "read write" || grant["token_type"] != "Bearer" {
		t.Fatalf("the code gave %d %v", status, grant)
	}
	claude := assistant{t, client.NewBrowser().WithToken(grant["access_token"].(string))}
	claude.do("home_get", obj{})

	// An app that only asked to look can't change things, whatever the form says.
	code = answer(ask(obj{"allow": true, "can_change": true, "scope": "read"})).Get("code")
	if _, got := trade(form(code, nil)); got["scope"] != "read" {
		t.Fatalf("the app got %v", got)
	}

	client.Travel(2 * time.Hour)
	claude.client.PostJSON("/mcp", obj{"jsonrpc": "2.0", "id": 1, "method": "ping"}).AssertUnauthorized()

	refresh := func(token any) (int, obj) {
		return trade(url.Values{"grant_type": {"refresh_token"}, "client_id": {id}, "refresh_token": {token.(string)}})
	}
	status, fresh := refresh(grant["refresh_token"])
	if status != 200 || fresh["refresh_token"] == grant["refresh_token"] {
		t.Fatalf("refreshing gave %d %v", status, fresh)
	}
	assistant{t, client.NewBrowser().WithToken(fresh["access_token"].(string))}.do("home_get", obj{})

	// When an old refresh token comes back, someone else has it, so the connection ends.
	client.Travel(10 * time.Minute)
	if status, got := refresh(grant["refresh_token"]); status != 400 || got["error"] != "invalid_grant" {
		t.Fatalf("the old token gave %d %v", status, got)
	}
	if status, _ := refresh(fresh["refresh_token"]); status != 400 {
		t.Fatalf("the connection goes on with %d", status)
	}

	left, err := assistants.Active(ctx, user.ID)
	must(t, err)
	if len(left) != 1 {
		t.Fatalf("there are %d connections", len(left))
	}
}

func TestAppsIntroduceThemselvesWithAPage(t *testing.T) {
	client := tests.New(t)
	id := "https://93.184.216.34/app.json"
	httpclienttest.New(client).Respond("93.184.216.34/app.json", httpclienttest.JSON(obj{"client_id": id, "client_name": "Claude Code", "redirect_uris": []string{"http://localhost/callback"}}))

	found, err := assistants.FindClient(client.Context(), id)
	must(t, err)
	if found.Name != "Claude Code" || !found.Accepts("http://localhost:3118/callback") || found.Accepts("http://localhost:3118/other") {
		t.Fatalf("the app is %+v", found)
	}

	for _, wrong := range []string{"https://93.184.216.34", "https://127.0.0.1/app.json", "http://93.184.216.34/app.json"} {
		if _, err := assistants.FindClient(client.Context(), wrong); err == nil {
			t.Errorf("%s is an app", wrong)
		}
	}
}

func TestStaffManageTheirAssistants(t *testing.T) {
	client := tests.New(t)
	user, other := staff(client, models.RoleOwner), staff(client, models.RoleOwner)
	owner := client.NewBrowser().ActingAs(&user).WithoutRedirects()

	owner.PostJSON("/admin/assistants", obj{"name": ""}).AssertInvalid("name")
	owner.PostJSON("/admin/assistants", obj{"name": "My laptop", "can_change": true})
	connect(t, client, other, false)

	owner.Get("/admin/assistants").AssertInertia("Admin/Assistants").AssertPropCount("connections", 2).AssertProp("address", at(client))

	mine, err := assistants.Active(client.Context(), user.ID)
	must(t, err)
	if len(mine) != 1 || !mine[0].CanChange || mine[0].Name != "My laptop" {
		t.Fatalf("the connections are %+v", mine)
	}

	helper := signInAllowed(t, client.NewBrowser(), access.ConnectAssistants).WithoutRedirects()
	helper.Get("/admin/assistants").AssertPropCount("connections", 0)
	helper.DeleteJSON("/admin/assistants/"+text(mine[0].ID), obj{}).AssertNotFound()

	owner.DeleteJSON("/admin/assistants/"+text(mine[0].ID), obj{})
	client.AssertDatabaseMissing("assistant_connections", map[string]any{"id": mine[0].ID})
}
