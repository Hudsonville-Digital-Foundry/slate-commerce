package feature_test

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

var adminPages = map[string]string{
	"/admin":                         models.RoleFulfillment,
	"/admin/orders":                  models.RoleFulfillment,
	"/admin/inventory":               models.RoleFulfillment,
	"/admin/products":                models.RoleManager,
	"/admin/products/create":         models.RoleManager,
	"/admin/collections":             models.RoleManager,
	"/admin/collections/create":      models.RoleManager,
	"/admin/customers":               models.RoleManager,
	"/admin/discounts":               models.RoleManager,
	"/admin/import":                  models.RoleManager,
	"/admin/redirects":               models.RoleManager,
	"/admin/settings":                models.RoleManager,
	"/admin/settings/taxes":          models.RoleManager,
	"/admin/settings/locations":      models.RoleManager,
	"/admin/marketing/settings":      models.RoleManager,
	"/admin/website/settings":        models.RoleManager,
	"/admin/email":                   models.RoleOwner,
	"/admin/sync":                    models.RoleManager,
	"/admin/sync/products":           models.RoleManager,
	"/admin/sync/jobs":               models.RoleManager,
	"/admin/sync/rules":              models.RoleOwner,
	"/admin/modules":                 models.RoleOwner,
	"/admin/staff":                   models.RoleOwner,
	"/admin/sync/connections/create": models.RoleOwner,
	"/admin/integrations":            models.RoleOwner,
	"/admin/site":                    models.RoleOwner,
}

func TestStaffOnlySeeWhatTheirRoleAllows(t *testing.T) {
	client := tests.New(t)
	rank := map[string]int{models.RoleFulfillment: 0, models.RoleManager: 1, models.RoleOwner: 2}

	for path := range adminPages {
		client.NewBrowser().WithoutRedirects().Get(path).AssertRedirect("/admin/login")
	}

	for role := range rank {
		staff := signIn(client.NewBrowser(), role)

		for path, needed := range adminPages {
			if res := staff.Get(path); rank[role] >= rank[needed] {
				res.AssertOK()
			} else {
				res.AssertForbidden()
			}
		}
	}
}

func TestStaffSignIn(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User, func(u *models.User) { u.Email = "owner@example.com" })

	client.Post("/login", url.Values{"email": {"owner@example.com"}, "password": {"wrong"}}).AssertInvalid("email")
	client.Post("/login", url.Values{"email": {"Owner@example.com"}, "password": {"password"}}).
		AssertInertia("Admin/Dashboard").AssertProp("auth.id", user.ID)
	client.Post("/admin/logout", nil)
	client.WithoutRedirects().Get("/admin").AssertRedirect("/admin/login")
}

func TestSignInAttemptsAreCountedByNetwork(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.User, func(u *models.User) { u.Email = "owner@example.com" })

	try := func(ip, email, password string) *webtest.Response {
		return client.NewBrowser().WithIP(ip).PostJSON("/login", obj{"email": email, "password": password})
	}

	// Every one of these addresses can belong to the same person...
	for i := range 5 {
		try(fmt.Sprintf("2001:db8:1:2::%d", i+1), "owner@example.com", "wrong").AssertInvalid("email")
	}
	try("2001:db8:1:2::99", "owner@example.com", "password").AssertInvalid("email").AssertSee("Too many")
	try("2001:db8:1:3::1", "owner@example.com", "password").AssertInertia("Admin/Dashboard")

	// ...and so can one address that tries many accounts.
	for i := range 20 {
		try("203.0.113.9", fmt.Sprintf("person%d@example.com", i), "wrong").AssertInvalid("email")
	}
	try("203.0.113.9", "someone@example.com", "wrong").AssertInvalid("email").AssertSee("Too many")
	try("203.0.113.10", "someone@example.com", "wrong").AssertInvalid("email")
}

func productForm() obj {
	return obj{
		"title": "Linen Shirt", "status": "active", "options": []string{"Size"}, "tags": []string{"linen"},
		"media": []obj{{"url": "/storage/a.jpg", "alt": "A shirt"}},
		"variants": []obj{
			{"option_values": []string{"S"}, "price": 2900, "sku": "S", "track_inventory": true, "requires_shipping": true, "taxable": true},
			{"option_values": []string{"L"}, "price": 3100, "sku": "L", "track_inventory": true, "requires_shipping": true, "taxable": true},
		},
	}
}

func TestManagersEditProducts(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	manager := signIn(client, models.RoleManager)

	manager.PostJSON("/admin/products", productForm()).AssertInertia("Admin/Products/Edit").AssertProp("product.handle", "linen-shirt")
	shirt := productByHandle(t, ctx, "linen-shirt")
	path := "/admin/products/" + strconv.FormatInt(shirt.ID, 10)

	form := productForm()
	form["variants"].([]obj)[1]["option_values"] = []string{"S"}
	manager.PutJSON(path, form).AssertInvalid("variants.1.option_values")

	// Keeping one variant and dropping the other...
	form = productForm()
	variants := form["variants"].([]obj)
	variants[0]["id"], variants[0]["price"] = shirt.Variants[0].ID, 2700
	form["variants"] = variants[:1]
	manager.WithoutRedirects().PutJSON(path, form).AssertFound()
	if kept, err := models.Kept[models.Variant]().Count(ctx); err != nil || kept != 1 {
		t.Fatalf("%d variants, %v", kept, err)
	}
	client.AssertDatabaseHas("variants", db.Values{"id": shirt.Variants[0].ID, "price": 2700})

	// A variant of another product can't be taken over...
	other := sell(t, ctx, "Hat", 100, 1)
	variants[0]["id"] = other.ID
	manager.PutJSON(path, form).AssertClientError()
	client.AssertDatabaseHas("variants", db.Values{"id": other.ID, "product_id": other.ProductID})

	manager.Upload("/admin/products/images", nil, webtest.FakeImage("image", "a.png", 10, 10)).AssertCreated()
	manager.Upload("/admin/products/images", nil, webtest.FakeFile("image", "a.svg", 1)).AssertInvalid("image")

	manager.WithoutRedirects().Delete(path).AssertFound()
	if kept, err := models.Kept[models.Product]().Count(ctx); err != nil || kept != 1 {
		t.Fatalf("%d products, %v", kept, err)
	}
}

func TestImagesOutliveTheAddressOfTheStore(t *testing.T) {
	client := tests.New(t)
	manager := signIn(client, models.RoleManager)

	stored := manager.Upload("/admin/products/images", nil, webtest.FakeImage("image", "a.png", 10, 10)).AssertCreated().
		JSON[catalog.Medium]()

	form := productForm()
	form["media"] = []obj{{"url": stored.URL, "alt": ""}, {"url": "https://cdn.example.com/b.png", "alt": ""}}
	manager.PostJSON("/admin/products", form).AssertInertia("Admin/Products/Edit")

	images := productByHandle(t, client.Context(), "linen-shirt").Media
	if !strings.HasPrefix(images[0].URL, "/storage/products/") || images[1].URL != "https://cdn.example.com/b.png" {
		t.Fatalf("images: %+v", images)
	}
	client.GetJSON("/api/storefront/products/linen-shirt").AssertJSONPath("images.0.url", "http://localhost:8000"+images[0].URL)
}

func TestManagersSetUpTheStore(t *testing.T) {
	client := tests.New(t)
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	manager.PostJSON("/admin/settings/shipping-rates", obj{"name": "Standard", "amount": 500, "countries": []string{"US"}, "active": true}).AssertFound()
	client.AssertDatabaseHas("shipping_rates", db.Values{"name": "Standard", "amount": 500})
	manager.PostJSON("/admin/settings/tax-rates", obj{"name": "Sales tax", "country": "US", "region": "MI", "rate_ppm": 60000}).AssertFound()
	client.AssertDatabaseHas("tax_rates", db.Values{"region": "MI", "rate_ppm": 60000})
	manager.PostJSON("/admin/settings/locations", obj{"name": "Warehouse", "sells_online": true, "position": 1}).AssertFound()
	client.AssertDatabaseHas("locations", db.Values{"name": "Warehouse"})
	manager.PostJSON("/admin/collections", obj{"title": "Summer"}).AssertFound()
	client.AssertDatabaseHas("collections", db.Values{"handle": "summer"})

	manager.PostJSON("/admin/discounts", obj{"title": "Ten percent", "codes": []string{"ten", "Ten ", "tien"}, "kind": "percentage", "value": 1000, "active": true}).AssertFound()
	client.AssertDatabaseHas("discounts", db.Values{"title": "Ten percent"})
	client.AssertDatabaseCount("discount_codes", 2)
	client.AssertDatabaseHas("discount_codes", db.Values{"code": "TEN"})
	manager.PostJSON("/admin/discounts", obj{"codes": []string{"NEW", "TEN"}, "kind": "percentage", "value": 1000, "active": true}).AssertInvalid("codes")
	manager.PostJSON("/admin/discounts", obj{"codes": []string{"BIG"}, "kind": "percentage", "value": 10001, "active": true}).AssertInvalid("value")

	shipping, err := model.Query[models.ShippingRate]().First(client.Context())
	must(t, err)
	manager.Delete("/admin/settings/shipping-rates/" + strconv.FormatInt(shipping.ID, 10)).AssertFound()
	client.AssertDatabaseCount("shipping_rates", 0)

	tax, err := model.Query[models.TaxRate]().First(client.Context())
	must(t, err)
	manager.Delete("/admin/settings/tax-rates/" + strconv.FormatInt(tax.ID, 10)).AssertFound()
	client.AssertDatabaseCount("tax_rates", 0)
}

func TestOwnersManageStaffButNotLockThemselvesOut(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	owner := client.ActingAs(&user)
	own := "/admin/staff/" + strconv.FormatInt(user.ID, 10)

	owner.PostJSON("/admin/staff", obj{"name": "Kit", "email": "kit@example.com", "role": "manager", "password": "short"}).AssertInvalid("password")
	owner.WithoutRedirects().PostJSON("/admin/staff", obj{"name": "Kit", "email": "Kit@example.com", "role": "manager", "password": "long enough now"}).AssertFound()
	client.AssertDatabaseHas("users", db.Values{"email": "kit@example.com", "role": "manager"})

	owner.PutJSON(own, obj{"name": "Me", "email": user.Email, "role": "manager"}).AssertInvalid("role")
	owner.Delete(own).AssertInvalid("user")
}

func TestModuleSecretsNeverReachTheBrowser(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("api.stripe.com/*", httpclienttest.JSON(obj{"data": []obj{}}))
	owner := signIn(client, models.RoleOwner)
	owner.WithoutRedirects().PutJSON("/admin/modules/stripe", obj{"enabled": true, "values": obj{"secret_key": "sk_test_hidden"}}).AssertFound()

	owner.Get("/admin/modules").AssertOK().AssertDontSee("sk_test_hidden")

	// An empty secret keeps the stored one...
	owner.WithoutRedirects().PutJSON("/admin/modules/stripe", obj{"enabled": true, "values": obj{"secret_key": ""}}).AssertFound()
}

func TestStaffAreCreatedFromTheCommandLine(t *testing.T) {
	client := tests.New(t)
	client.Command("staff:create --name=Kit --email=kit@example.com", laraveltest.Answer("Password (at least 12 characters)", "long enough now")).AssertSuccessful()
	client.Post("/login", url.Values{"email": {"kit@example.com"}, "password": {"long enough now"}}).AssertInertia("Admin/Dashboard")
}

func TestModuleSettingsCanBeChangedLater(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	httpclienttest.New(client).Respond("api.stripe.com/*", httpclienttest.JSON(obj{"data": []obj{}}))
	owner := signIn(client, models.RoleOwner).WithoutRedirects()

	owner.PutJSON("/admin/modules/stripe", obj{"enabled": true, "values": obj{"secret_key": "sk_test_old", "webhook_secret": "whsec_1"}}).AssertFound()
	owner.PutJSON("/admin/modules/stripe", obj{"enabled": false, "values": obj{"secret_key": "sk_test_new"}}).AssertFound()

	settings, err := module.Load(ctx, "stripe")
	must(t, err)
	enabled, err := module.Enabled(ctx, "stripe")
	must(t, err)

	if enabled || settings["secret_key"] != "sk_test_new" || settings["webhook_secret"] != "whsec_1" {
		t.Fatalf("enabled: %t, settings: %v", enabled, settings)
	}
}
