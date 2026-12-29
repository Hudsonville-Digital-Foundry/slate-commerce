package feature_test

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/alerts"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const rolesPath = "/admin/staff/roles"

func newRole(t testing.TB, client *laraveltest.Client, name string, permissions ...access.Permission) models.Role {
	t.Helper()
	role := models.Role{Name: name, Permissions: db.NewJSON(access.Grant(permissions...).IDs())}
	must(t, model.Create(client.Context(), &role))

	return role
}

// signInAllowed signs in someone with a role of their own that has only some
// permissions, and what those need.
func signInAllowed(t testing.TB, client *laraveltest.Client, permissions ...access.Permission) *laraveltest.Client {
	t.Helper()
	role := newRole(t, client, "Role "+text(int64(len(permissions)))+" "+strings.Join(access.Grant(permissions...).IDs(), " "), permissions...)
	user := client.Create(factories.User, func(u *models.User) { u.Role, u.RoleID = models.RoleFulfillment, &role.ID })

	return client.ActingAs(&user)
}

// openToAll are the pages that everyone who is signed in has.
var openToAll = []string{
	"GET /admin", "GET /admin/whats-new", "GET /admin/practice", "GET /admin/practice/{page...}", "PUT /admin/tour", "GET /admin/account", "PUT /admin/account/alerts", "PUT /admin/account/password", "POST /admin/logout",
	"POST /admin/account/second-step/setup", "DELETE /admin/account/second-step/setup", "PUT /admin/account/second-step", "DELETE /admin/account/second-step", "GET /admin/second-step", "POST /admin/account/backup-codes",
	"GET /admin/forgot-password", "POST /admin/forgot-password", "GET /admin/choose-password/{token}", "POST /admin/choose-password/{token}",
	"GET /admin/login", "POST /admin/login", "GET /admin/login/code", "POST /admin/login/code", "POST /admin/login/texts",
	"GET /admin/app.webmanifest", "GET /admin/worker.js",
	"GET /admin/first-account/{token}", "POST /admin/first-account/{token}",
}

func TestEveryAdminPageTakesAPermission(t *testing.T) {
	client := tests.New(t)
	_, err := db.Exec(client.Context(), `insert into module_installs (module, enabled, settings, created_at, updated_at)
		select id, true, '', now(), now() from unnest(array['trade_ins', 'consignment', 'repairs', 'rewards', 'bambuddy', 'printago', 'events', 'singles', 'subscriptions', 'wholesale']) id`)
	must(t, err)

	var routes []struct {
		Methods []string
		URI     string
	}
	must(t, json.Unmarshal([]byte(client.Command("route:list --json").AssertSuccessful().Stdout), &routes))

	nobody := signInAllowed(t, client).WithoutRedirects()
	parameter := regexp.MustCompile(`\{\w+\}`)
	checked := 0

	for _, route := range routes {
		method := route.Methods[0]
		if !strings.HasPrefix(route.URI, "/admin") || slices.Contains(openToAll, method+" "+route.URI) {
			continue
		}

		path := parameter.ReplaceAllString(route.URI, "1")
		response := map[string]func() int{
			"GET":    func() int { return nobody.Get(path).Status },
			"POST":   func() int { return nobody.PostJSON(path, obj{}).Status },
			"PUT":    func() int { return nobody.PutJSON(path, obj{}).Status },
			"DELETE": func() int { return nobody.DeleteJSON(path, obj{}).Status },
		}[method]
		if status := response(); status != 403 {
			t.Errorf("%s %s answers %d to someone who may do nothing", method, route.URI, status)
		}
		checked++
	}

	if checked < 300 {
		t.Fatalf("checked only %d pages", checked)
	}
}

func TestBuiltInRolesKeepTheirAccess(t *testing.T) {
	owner, manager, fulfillment := access.BuiltIn(models.RoleOwner), access.BuiltIn(models.RoleManager), access.BuiltIn(models.RoleFulfillment)

	for info := range access.All() {
		if !owner.Can(info.ID) {
			t.Errorf("owners can't %s", info.ID)
		}
		for _, role := range []*access.Access{manager, fulfillment} {
			if role.Can(info.ID) && !role.Can(info.Needs...) {
				t.Errorf("a built-in role has %s without what it needs", info.ID)
			}
		}
	}

	if !owner.Covers(manager) || !manager.Covers(fulfillment) || manager.Covers(owner) || fulfillment.Covers(manager) {
		t.Error("the built-in roles don't build on each other")
	}
	if manager.CanAny(access.ManageStaff, access.ManageModules, access.ManageAPI, access.SetUpSync, access.PublishSite, access.ManageStores, access.ManageSystem) {
		t.Error("managers can take over the store")
	}
	if fulfillment.CanAny(access.RefundOrders, access.ViewCosts, access.ViewCustomers, access.EditProducts) {
		t.Error("fulfillment staff can do what managers do")
	}
	if access.BuiltIn("unknown").CanAny(access.ViewOrders, access.ViewSales) || access.From(t.Context()).Can(access.ViewOrders) {
		t.Error("nobody can see orders")
	}
}

func TestAnOwnerMakesARoleAndHandsItOut(t *testing.T) {
	client := tests.New(t)
	owner := signIn(client, models.RoleOwner).WithoutRedirects()

	owner.PostJSON(rolesPath, obj{"name": "Bookkeeper", "permissions": []string{}}).AssertInvalid("permissions")
	owner.PostJSON(rolesPath, obj{"name": "manager", "permissions": []string{"orders.view"}}).AssertInvalid("name")
	owner.PostJSON(rolesPath, obj{"name": "Bookkeeper", "permissions": []string{"orders.refund", "customers.view", "made.up"}}).AssertRedirect(rolesPath)
	owner.PostJSON(rolesPath, obj{"name": "Bookkeeper", "permissions": []string{"orders.view"}}).AssertInvalid("name")

	role, err := model.Query[models.Role]().First(client.Context())
	must(t, err)
	if want := []string{"orders.view", "orders.refund", "customers.view"}; !slices.Equal(role.Permissions.V, want) {
		t.Fatalf("the role has %v, want %v", role.Permissions.V, want)
	}

	form := obj{"name": "Robin", "email": "robin@example.com", "role": text(role.ID), "password": strongPassword}
	owner.PostJSON("/admin/staff", obj{"name": "Robin", "email": "robin@example.com", "role": "999", "password": strongPassword}).AssertInvalid("role")
	owner.PostJSON("/admin/staff", form).AssertFound()

	// Earlier versions of Slate only know the built-in roles...
	robin := staffByEmail(t, client, "robin@example.com")
	if robin.Role != models.RoleFulfillment || robin.RoleID == nil {
		t.Fatalf("Robin is %s with role %v", robin.Role, robin.RoleID)
	}

	owner.Get("/admin/staff").AssertProp("users.1.has", text(role.ID))
	owner.Get(rolesPath).AssertProp("roles.3.people.0", "Robin")

	asRobin := client.NewBrowser().ActingAs(&robin).WithoutRedirects()
	asRobin.Get("/admin/orders").AssertOK().AssertProp("auth.can", []any{"orders.view", "orders.refund", "customers.view"})
	asRobin.Get("/admin/customers").AssertOK()
	asRobin.Get("/admin/inventory").AssertForbidden()
	asRobin.Get("/admin/staff").AssertForbidden()

	// A change counts from their next click...
	owner.PutJSON(rolesPath+"/"+text(role.ID), obj{"name": "Bookkeeper", "permissions": []string{"inventory.view"}}).AssertRedirect(rolesPath)
	asRobin.Get("/admin/orders").AssertForbidden()
	asRobin.Get("/admin/inventory").AssertOK()

	owner.DeleteJSON(rolesPath+"/"+text(role.ID), obj{}).AssertInvalid("role")
	form["role"] = models.RoleManager
	owner.PutJSON("/admin/staff/"+text(robin.ID), form).AssertFound()
	owner.DeleteJSON(rolesPath+"/"+text(role.ID), obj{}).AssertRedirect(rolesPath)
	asManager := staffByEmail(t, client, "robin@example.com")
	client.NewBrowser().ActingAs(&asManager).Get("/admin/products").AssertOK()
}

func TestNobodyHandsOutMoreThanTheyHave(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	big := newRole(t, client, "Big", access.ManageStaff, access.ViewOrders, access.RefundOrders)
	small := newRole(t, client, "Small", access.ViewOrders)
	lead := newRole(t, client, "Lead", access.ManageStaff, access.ViewOrders)

	person := func(role models.Role) models.User {
		return client.Create(factories.User, func(u *models.User) { u.Role, u.RoleID = models.RoleFulfillment, &role.ID })
	}
	boss, helper, me := person(big), person(small), person(lead)
	asLead := client.NewBrowser().ActingAs(&me).WithoutRedirects()

	form := func(user models.User, role string) obj {
		return obj{"name": user.Name, "email": user.Email, "role": role, "password": strongPassword}
	}
	for _, other := range []models.User{owner, boss} {
		path := "/admin/staff/" + text(other.ID)
		asLead.PutJSON(path, form(other, text(small.ID))).AssertInvalid("user")
		asLead.DeleteJSON(path, obj{}).AssertInvalid("user")
		asLead.PostJSON(path+"/invitations", obj{}).AssertInvalid("user")
	}

	for _, role := range []string{models.RoleOwner, models.RoleManager, models.RoleFulfillment, text(big.ID)} {
		asLead.PutJSON("/admin/staff/"+text(helper.ID), form(helper, role)).AssertInvalid("role")
	}
	asLead.PutJSON("/admin/staff/"+text(helper.ID), form(helper, text(lead.ID))).AssertFound()
	asLead.PutJSON("/admin/staff/"+text(me.ID), form(me, text(small.ID))).AssertInvalid("role")

	asLead.PostJSON(rolesPath, obj{"name": "Mine", "permissions": []string{"orders.refund"}}).AssertInvalid("permissions")
	asLead.PostJSON(rolesPath, obj{"name": "Mine", "permissions": []string{"orders.view"}}).AssertRedirect(rolesPath)
	for _, role := range []models.Role{big, lead} {
		asLead.PutJSON(rolesPath+"/"+text(role.ID), obj{"name": "Mine too", "permissions": []string{"orders.view"}}).AssertInvalid("role")
		asLead.DeleteJSON(rolesPath+"/"+text(role.ID), obj{}).AssertInvalid("role")
	}
	asLead.Get(rolesPath+"/create?from=owner").AssertOK().AssertProp("permissions", []any{"orders.view", "staff.manage"})
}

func TestPagesLeaveOutWhatSomeoneMayNotSee(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	customer := models.Customer{FirstName: "Sam"}
	must(t, model.Create(ctx, &customer))
	path := "/admin/customers/" + text(customer.ID)

	signInAllowed(t, client, access.ViewCustomers).Get(path).AssertOK().AssertProp("orders", nil)
	signInAllowed(t, client, access.ViewCustomers, access.ViewOrders).Get(path).AssertOK().AssertProp("orders.total", 0)

	order, _ := paidOrder(t, client, 5, 1)
	signInAllowed(t, client, access.ViewReviews).Get("/admin").AssertOK().AssertProp("recent", []any{}).AssertProp("summary.sales", 0)
	signInAllowed(t, client, access.ViewSales).Get("/admin").AssertOK().AssertProp("recent", []any{}).AssertProp("summary.sales", order.Total)

	// Lots say what the store paid...
	lot := models.Lot{StoreID: models.FirstStore, Name: "Box", Status: models.LotOpen, Cost: 5000}
	must(t, model.Create(ctx, &lot))
	enable(t, ctx, "singles", nil)
	signInAllowed(t, client, access.ManageSingles).Get("/admin/singles/create?lot=" + text(lot.ID)).AssertForbidden()
	signInAllowed(t, client, access.CreateOrders).Get("/admin/orders/create?lot=" + text(lot.ID)).AssertForbidden()
}

func TestAlertsFollowPermissions(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	role := newRole(t, client, "Counter", access.ViewInventory)
	user := client.Create(factories.User, func(u *models.User) {
		u.Role, u.RoleID, u.Alerts = models.RoleFulfillment, &role.ID, new(db.NewJSON([]string{alerts.Orders, alerts.LowStock}))
	})

	for topic, want := range map[string]bool{outbox.StockLow: true, outbox.OrderPaid: false} {
		if got, err := alerts.Wants(ctx, user, topic); err != nil || got != want {
			t.Errorf("wants %s: %v, %v", topic, got, err)
		}
	}
}

func TestTheAdminKnowsEveryPermission(t *testing.T) {
	text, err := os.ReadFile("../../resources/js/lib/access.ts")
	must(t, err)

	union, _, _ := strings.Cut(string(text), ";\n\nexport type Can")
	var known []string
	for _, match := range regexp.MustCompile(`\| '([a-z.]+)'`).FindAllStringSubmatch(union, -1) {
		known = append(known, match[1])
	}

	if want := access.BuiltIn(models.RoleOwner).IDs(); !slices.Equal(slices.Sorted(slices.Values(known)), slices.Sorted(slices.Values(want))) {
		t.Fatalf("access.ts has %v, want %v", known, want)
	}
}
