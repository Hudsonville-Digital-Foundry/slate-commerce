package feature_test

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.yaml.in/yaml/v3"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/apikeys"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

type spec struct {
	Paths      map[string]obj
	Components struct{ Schemas map[string]obj }
}

func readSpec(t testing.TB, name string) spec {
	t.Helper()
	text, err := os.ReadFile("../../openapi/" + name + ".yaml")
	must(t, err)

	var s spec
	must(t, yaml.Unmarshal(text, &s))

	return s
}

func TestEveryAPIRouteIsDescribed(t *testing.T) {
	client := tests.New(t)
	parameter := regexp.MustCompile(`\{\w+\}`)

	var routes []struct {
		Methods []string
		URI     string
	}
	must(t, json.Unmarshal([]byte(client.Command("route:list --json").AssertSuccessful().Stdout), &routes))

	for _, name := range []string{"storefront", "admin"} {
		var served, described []string

		for _, route := range routes {
			if path, ok := strings.CutPrefix(route.URI, "/api/"+name+"/"); ok {
				served = append(served, route.Methods[0]+" /"+parameter.ReplaceAllString(path, "{}"))
			}
		}

		for path, operations := range readSpec(t, name).Paths {
			for method := range operations {
				if method != "parameters" {
					described = append(described, strings.ToUpper(method)+" "+parameter.ReplaceAllString(path, "{}"))
				}
			}
		}

		slices.Sort(served)
		slices.Sort(described)
		if len(served) == 0 || !slices.Equal(served, described) {
			t.Errorf("%s serves\n%s\nand describes\n%s", name, strings.Join(served, "\n"), strings.Join(described, "\n"))
		}
	}
}

func TestAPIAnswersMatchTheirDescriptions(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public"))
	order, shirt := paidOrder(t, client, 5, 2)
	reader := withKey(t, client, apikeys.ReadProducts, apikeys.ReadInventory, apikeys.ReadOrders, apikeys.WriteOrders)
	path := "/api/admin/orders/" + strconv.FormatInt(order.ID, 10)
	reader.PostJSON(path+"/fulfillments", obj{}).AssertCreated()
	cart := "/api/storefront/carts/" + newCart(t, client, shirt.ID, 1)
	quote := obj{"address": obj{"country": "US"}}

	storefront, admin := readSpec(t, "storefront"), readSpec(t, "admin")
	storefront.check(t, "Store", client.GetJSON("/api/storefront/store").JSON[any]())
	storefront.check(t, "Product", client.GetJSON("/api/storefront/products/shirt").JSON[any]())
	storefront.check(t, "Cart", client.GetJSON(cart).JSON[any]())
	storefront.check(t, "Quote", client.PostJSON(cart+"/quote", quote).JSON[any]())
	robin := customer(t, client, order.Email)
	storefront.check(t, "Account", robin.PostJSON("/api/storefront/account/addresses", checkoutForm(0)["address"]).JSON[any]())
	company(t, client.Context(), models.Company{Name: "Corner Shop"}, "shop@example.com")
	shop := customer(t, client, "shop@example.com")
	storefront.check(t, "Account", shop.GetJSON("/api/storefront/account").JSON[any]())
	storefront.check(t, "OwnPrice", shop.GetJSON("/api/storefront/account/prices?products=" + text(shirt.ProductID)).JSON[obj]()["data"].([]any)[0])
	storefront.check(t, "Order", robin.GetJSON("/api/storefront/account/orders").JSON[obj]()["data"].([]any)[0])
	storefront.check(t, "OwnReview", robin.PostJSON("/api/storefront/products/shirt/reviews", obj{"rating": 5}).JSON[any]())
	startRewards(t, client.Context(), 1)
	offer(t, client.Context(), "5 dollars off", 100, 500)
	points(t, client, *order.CustomerID)
	must(t, rewards.Adjust(client.Context(), *order.CustomerID, 100, "Hello", "openapi", nil))
	free := gives(t, client, obj{"name": "Free shirt", "points": 1, "kind": "free_item", "applies_to": []obj{{"kind": "product", "id": shirt.ProductID}}})
	robin.PostJSON("/api/storefront/account/redemptions", obj{"reward_id": free.ID, "key": "free"}).AssertJSONCount("coupons", 1)
	storefront.check(t, "Rewards", robin.GetJSON("/api/storefront/account/rewards").JSON[any]())
	changeProgram(t, client.Context(), db.Values{"birthday_points": 5, "referrer_points": 5})
	must(t, model.Create(client.Context(), &models.RewardLevel{Name: "Silver", Spend: 1, MultiplierMilli: 1500}))
	must(t, model.Create(client.Context(), &models.RewardLevel{Name: "Gold", Spend: 1_000_000, MultiplierMilli: 2000}))
	storefront.check(t, "Rewards", robin.GetJSON("/api/storefront/account/rewards").JSON[any]())
	_, err := model.Query[models.Review]().Update(client.Context(), db.Values{"status": models.ReviewPublished})
	must(t, err)
	storefront.check(t, "ReviewPage", client.GetJSON("/api/storefront/products/shirt/reviews").JSON[any]())
	storefront.check(t, "PageMeta", client.GetJSON("/api/storefront/products").JSON[obj]()["meta"])
	manager := signIn(client, models.RoleManager)
	manager.PostJSON("/admin/website/articles", obj{"kind": "post", "title": "News", "publish": true, "image_url": "https://elsewhere.example/a.png"})
	storefront.check(t, "Article", client.GetJSON("/api/storefront/posts/news").JSON[any]())
	admin.check(t, "Order", reader.GetJSON(path).JSON[any]())
	admin.check(t, "Product", reader.GetJSON("/api/admin/products?sku=shirt").JSON[obj]()["data"].([]any)[0])
	picture, err := images.Keep(client.Context(), photo(t, 30, 30, 0), "jpg")
	must(t, err)
	tour := models.Video{
		Path: "products/tour.mp4", Disk: "public", PosterID: &picture.ID, Sizes: db.NewJSON([]models.VideoSize{{Width: 640, Height: 360}}),
	}
	must(t, model.Create(client.Context(), &tour))
	mug := showMug(t, client.Context(), catalog.Medium{URL: images.URL(picture)}, catalog.Medium{URL: "/storage/products/tour.mp4"}, catalog.Medium{URL: "https://vimeo.com/1"})
	storefront.check(t, "Product", client.GetJSON("/api/storefront/products/mug").JSON[any]())
	admin.check(t, "Product", reader.GetJSON("/api/admin/products/" + text(mug.ID)).JSON[any]())
	admin.check(t, "Video", reader.GetJSON("/api/admin/videos/" + text(tour.ID)).JSON[any]())
	admin.check(t, "InventoryLevel", reader.GetJSON("/api/admin/inventory").JSON[obj]()["data"].([]any)[0])
}

// check fails when an answer has fields that aren't described, or leaves out
// ones that are always there according to the description.
func (s spec) check(t *testing.T, name string, value any) {
	t.Helper()
	s.walk(t, name, s.Components.Schemas[name], value)
}

func (s spec) resolve(schema obj) obj {
	if ref, ok := schema["$ref"].(string); ok {
		return s.resolve(s.Components.Schemas[strings.TrimPrefix(ref, "#/components/schemas/")])
	}

	parts, ok := schema["allOf"].([]any)
	if !ok {
		return schema
	}

	merged, required := obj{}, []any{}
	for _, part := range parts {
		part := s.resolve(part.(obj))
		for key, property := range part["properties"].(obj) {
			merged[key] = property
		}
		required = append(required, part["required"].([]any)...)
	}

	return obj{"properties": merged, "required": required}
}

func (s spec) walk(t *testing.T, path string, schema obj, value any) {
	t.Helper()

	if choices, ok := schema["oneOf"].([]any); ok {
		if value == nil {
			return
		}
		schema = choices[0].(obj)
	}
	schema = s.resolve(schema)

	switch value := value.(type) {
	case []any:
		items, ok := schema["items"].(obj)
		if !ok {
			t.Errorf("%s is a list, which isn't described", path)

			return
		}
		for _, item := range value {
			s.walk(t, path+"[]", items, item)
		}
	case obj:
		properties, ok := schema["properties"].(obj)
		if !ok {
			return
		}
		for key, inner := range value {
			if property, ok := properties[key].(obj); ok {
				s.walk(t, path+"."+key, property, inner)
			} else {
				t.Errorf("%s.%s isn't described", path, key)
			}
		}
		required, _ := schema["required"].([]any)
		for _, key := range required {
			if _, ok := value[key.(string)]; !ok {
				t.Errorf("%s.%s is missing", path, key)
			}
		}
	}
}
