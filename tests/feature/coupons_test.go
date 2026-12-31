package feature_test

import (
	"context"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func tagged(t testing.TB, ctx context.Context, variant models.Variant, tags ...string) {
	t.Helper()
	_, err := model.Query[models.Product]().WhereEq("id", variant.ProductID).Update(ctx, db.Values{"tags": db.NewJSON(tags)})
	must(t, err)
}

// gives adds a reward the way that managers do.
func gives(t testing.TB, client *laraveltest.Client, reward obj) models.Reward {
	t.Helper()
	reward["active"] = true
	signIn(client, models.RoleManager).WithoutRedirects().PostJSON("/admin/rewards", reward).AssertFound()

	made, err := model.Query[models.Reward]().OrderByDesc("id").First(client.Context())
	must(t, err)

	return made
}

// cartOf is a cart that belongs to a customer.
func cartOf(t testing.TB, client *laraveltest.Client, owner models.Customer, variants ...models.Variant) string {
	t.Helper()

	token := newCart(t, client, variants[0].ID, 1)
	for _, v := range variants[1:] {
		client.PostJSON(api+"/carts/"+token+"/items", obj{"variant_id": v.ID, "quantity": 1}).AssertOK()
	}

	cart, err := model.Query[models.Cart]().WhereEq("token", token).First(client.Context())
	must(t, err)
	must(t, checkout.SetCustomer(client.Context(), cart, &owner.ID))

	return token
}

func TestDiscountsForSomeOfTheProducts(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	pack, box, shirt := sell(t, ctx, "Pack", 500, 9), sell(t, ctx, "Box", 12000, 9), sell(t, ctx, "Shirt", 2000, 9)
	tagged(t, ctx, pack, "Trading Cards")
	tagged(t, ctx, box, "trading-cards")
	collection := models.Collection{StoreID: models.FirstStore, Title: "Boxes", Handle: "boxes", Rules: db.NewJSON([]models.CollectionRule{{Field: "title", Operator: "contains", Values: []string{"box"}}})}
	must(t, model.Create(ctx, &collection))

	cards, product, boxes := obj{"kind": "tag", "tag": "trading cards"}, obj{"kind": "product", "id": shirt.ProductID}, obj{"kind": "collection", "id": collection.ID}

	manager.PostJSON("/admin/discounts", obj{"codes": []string{"X"}, "kind": "percentage", "value": 1000, "applies_to": []obj{{"kind": "product", "id": 999999}}}).AssertInvalid("applies_to")

	token := newCart(t, client, pack.ID, 2)
	for _, v := range []models.Variant{box, shirt} {
		client.PostJSON(api+"/carts/"+token+"/items", obj{"variant_id": v.ID, "quantity": 1}).AssertOK()
	}

	for _, c := range []struct {
		code string
		with obj
		off  int64
	}{
		{"TAG", obj{"kind": "percentage", "value": 1000, "applies_to": []obj{cards}}, 1300},
		{"CHEAP", obj{"kind": "percentage", "value": 1000, "applies_to": []obj{cards}, "highest_price": 500}, 100},
		{"MOST", obj{"kind": "percentage", "value": 1000, "applies_to": []obj{cards}, "most_off": 250}, 250},
		{"PRODUCT", obj{"kind": "fixed_amount", "value": 500, "applies_to": []obj{product}}, 500},
		{"MORE", obj{"kind": "fixed_amount", "value": 5000, "applies_to": []obj{product}}, 2000},
		{"BOXES", obj{"kind": "percentage", "value": 5000, "applies_to": []obj{boxes}}, 6000},
		{"EITHER", obj{"kind": "percentage", "value": 1000, "applies_to": []obj{product, boxes}}, 1400},
		{"UNDER", obj{"kind": "percentage", "value": 1000, "highest_price": 2000}, 300},
	} {
		c.with["codes"], c.with["active"] = []string{c.code}, true
		manager.PostJSON("/admin/discounts", c.with).AssertFound()
		client.PutJSON(api+"/carts/"+token+"/discount", obj{"code": c.code}).AssertJSONCount("problems", 0).AssertJSONPath("discount_total", c.off)
	}

	client.PutJSON(api+"/carts/"+newCart(t, client, pack.ID, 1)+"/discount", obj{"code": "BOXES"}).
		AssertJSONPath("problems.0.message", "This code doesn't work for what's in your cart.").AssertJSONPath("discount_total", 0)
}

func TestPointsBuyAFreeItem(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 0)
	startRewards(t, ctx, 1)

	sleeve, pack, box := sell(t, ctx, "Sleeves", 300, 9), sell(t, ctx, "Pack", 500, 9), sell(t, ctx, "Box", 12000, 9)
	for _, v := range []models.Variant{sleeve, pack, box} {
		tagged(t, ctx, v, "cards")
	}
	sam, kim := person(t, ctx, "sam@example.com"), person(t, ctx, "kim@example.com")
	must(t, rewards.Adjust(ctx, sam.ID, 100, "Hello", "start", nil))

	signIn(client, models.RoleManager).PostJSON("/admin/rewards", obj{"name": "Anything", "points": 80, "kind": "free_item"}).AssertInvalid("applies_to")
	free := gives(t, client, obj{"name": "Free pack", "points": 80, "kind": "free_item", "applies_to": []obj{{"kind": "tag", "tag": "Cards"}}, "highest_price": 600})

	shopper := customer(t, client, *sam.Email)
	redeem := obj{"reward_id": free.ID, "key": "one"}
	shopper.GetJSON(api+"/account/rewards").AssertJSONPath("rewards.0.gives", "coupon").AssertJSONPath("rewards.0.applies_to.0.name", "Cards")
	shopper.PostJSON(api+"/account/redemptions", redeem).AssertOK()
	code := shopper.PostJSON(api+"/account/redemptions", redeem).AssertOK().AssertJSONPath("points", 20).AssertJSONCount("coupons", 1).
		JSON[obj]()["coupons"].([]any)[0].(obj)["code"].(string)

	// It's nobody else's...
	client.PutJSON(api+"/carts/"+newCart(t, client, pack.ID, 1)+"/discount", obj{"code": code}).AssertJSONPath("problems.0.message", "Sign in to use this code.")
	client.PutJSON(api+"/carts/"+cartOf(t, client, kim, pack)+"/discount", obj{"code": code}).AssertJSONPath("problems.0.message", "This discount code isn't valid.")

	// The most expensive one that it's good for is free...
	cart := cartOf(t, client, sam, sleeve, pack, box)
	client.PutJSON(api+"/carts/"+cart+"/discount", obj{"code": code}).AssertJSONCount("problems", 0).AssertJSONPath("discount_total", 500)
	page := place(t, client, cart, 12300)
	shopper.GetJSON(api+"/account/rewards").AssertJSONCount("coupons", 0)

	// Someone who doesn't pay keeps it...
	pay(client, page, "no")
	client.Get("/checkout/orders/"+onlyOrder(t, ctx).Token).AssertProp("order.status", "canceled")
	shopper.GetJSON(api+"/account/rewards").AssertJSONCount("coupons", 1)

	again := cartOf(t, client, sam, pack)
	client.PutJSON(api+"/carts/"+again+"/discount", obj{"code": code})
	place(t, client, again, 0)
	client.PutJSON(api+"/carts/"+cartOf(t, client, sam, pack)+"/discount", obj{"code": code}).AssertJSONPath("problems.0.message", "This discount code has been used up.")

	// Staff made none of this, so it isn't with their discounts...
	signIn(client, models.RoleManager).Get("/admin/discounts").AssertProp("discounts.data", []any{})
}

func TestCustomersGiveBackACoupon(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	startRewards(t, ctx, 1)
	pack := sell(t, ctx, "Pack", 500, 9)
	sam, kim := person(t, ctx, "sam@example.com"), person(t, ctx, "kim@example.com")
	must(t, rewards.Adjust(ctx, sam.ID, 100, "Hello", "start", nil))
	percent := gives(t, client, obj{"name": "Ten percent off", "points": 60, "kind": "percentage", "percent_off": 1000, "most_off": 40})

	shopper := customer(t, client, *sam.Email)
	coupon := shopper.PostJSON(api+"/account/redemptions", obj{"reward_id": percent.ID, "key": "one"}).AssertOK().JSON[obj]()["coupons"].([]any)[0].(obj)
	id := text(int64(coupon["id"].(float64)))
	cart := cartOf(t, client, sam, pack)
	client.PutJSON(api+"/carts/"+cart+"/discount", obj{"code": coupon["code"]}).AssertJSONPath("discount_total", 40)

	customer(t, client, *kim.Email).DeleteJSON(api + "/account/coupons/" + id).AssertUnprocessable()
	shopper = customer(t, client, *sam.Email)
	shopper.DeleteJSON(api+"/account/coupons/"+id).AssertOK().AssertJSONPath("points", 100).AssertJSONCount("coupons", 0)
	shopper.DeleteJSON(api + "/account/coupons/" + id).AssertUnprocessable()
	wantPoints(t, client, sam.ID, 100)
	client.GetJSON(api+"/carts/"+cart).AssertJSONPath("discount_total", 0)
}

func TestMoneyOffSomeProductsIsACoupon(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	startRewards(t, ctx, 1)
	pack := sell(t, ctx, "Pack", 500, 9)
	sam := person(t, ctx, "sam@example.com")
	must(t, rewards.Adjust(ctx, sam.ID, 300, "Hello", "start", nil))
	some := gives(t, client, obj{"name": "2 off packs", "points": 100, "amount": 200, "applies_to": []obj{{"kind": "product", "id": pack.ProductID}}})
	path := "/admin/rewards/customers/" + text(sam.ID)

	// At the counter it's just points, and for later it's a coupon...
	counter := signIn(client, models.RoleFulfillment).WithoutRedirects()
	counter.PostJSON(path+"/redemptions", obj{"key": "a", "reward_id": some.ID}).AssertFound()
	counter.Get(path).AssertProp("coupons", []any{})
	counter.PostJSON(path+"/redemptions", obj{"key": "b", "reward_id": some.ID, "as_credit": true}).AssertFound()
	if wantPoints(t, client, sam.ID, 100); balance(t, ctx, sam.ID) != 0 {
		t.Fatal("a reward for some products became store credit for everything")
	}

	coupon, err := model.Query[models.Discount]().With("codes").First(ctx)
	must(t, err)
	client.PutJSON(api+"/carts/"+cartOf(t, client, sam, pack)+"/discount", obj{"code": coupon.Codes[0].Code}).AssertJSONPath("discount_total", 200)

	counter.Delete(path + "/coupons/" + text(coupon.ID)).AssertFound()
	wantPoints(t, client, sam.ID, 200)

	// Nobody pays for something that isn't on sale...
	_, err = model.Query[models.Product]().WhereEq("id", pack.ProductID).Update(ctx, db.Values{"deleted_at": date.Now(ctx)})
	must(t, err)
	customer(t, client, *sam.Email).PostJSON(api+"/account/redemptions", obj{"reward_id": some.ID, "key": "c"}).AssertInvalid("reward_id")
}

func TestAHighestPriceLooksAtWhatTheCustomerPays(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	startRewards(t, ctx, 1)
	soda := sell(t, ctx, "Soda", 1000, 99)
	free := gives(t, client, obj{"name": "Free soda", "points": 100, "kind": "free_item", "highest_price": 600})

	half := priceList(t, ctx, models.PriceList{Name: "Half", PercentOff: 5000})
	byTheCase := priceList(t, ctx, models.PriceList{Name: "Cases"})
	must(t, model.Create(ctx, &models.PriceListPrice{PriceListID: byTheCase.ID, VariantID: soda.ID, Quantity: 12, Price: 550}))
	company(t, ctx, models.Company{Name: "Corner Shop", PriceListID: &half.ID}, "corner@example.com")
	company(t, ctx, models.Company{Name: "Big Shop", PriceListID: &byTheCase.ID}, "big@example.com")
	person(t, ctx, "sam@example.com")
	// 30% off makes this 6.01...
	sell(t, ctx, "Syrup", 858, 9)
	third := priceList(t, ctx, models.PriceList{Name: "Third", PercentOff: 3000})
	company(t, ctx, models.Company{Name: "Cent Shop", PriceListID: &third.ID}, "cent@example.com")

	for email, works := range map[string]bool{"corner@example.com": true, "big@example.com": true, "cent@example.com": false, "sam@example.com": false} {
		must(t, rewards.Adjust(ctx, customerByEmail(t, ctx, email).ID, 100, "Hello", email, nil))
		answer := customer(t, client, email).PostJSON(api+"/account/redemptions", obj{"reward_id": free.ID, "key": email})
		if works {
			answer.AssertOK().AssertJSONCount("coupons", 1)
		} else {
			answer.AssertInvalid("reward_id")
		}
	}
}

func TestAFreeItemHasToBeSoldWithoutAPlan(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	startRewards(t, ctx, 1)
	enable(t, ctx, "subscriptions", nil)
	coffee := sell(t, ctx, "Coffee", 1000, 9)
	addPlan(t, ctx, coffee, true)
	sam := person(t, ctx, "sam@example.com")
	must(t, rewards.Adjust(ctx, sam.ID, 100, "Hello", "start", nil))
	free := gives(t, client, obj{"name": "Free coffee", "points": 100, "kind": "free_item", "applies_to": []obj{{"kind": "product", "id": coffee.ProductID}}})

	shopper := customer(t, client, *sam.Email)
	redeem := obj{"reward_id": free.ID, "key": "one"}
	shopper.PostJSON(api+"/account/redemptions", redeem).AssertInvalid("reward_id")
	wantPoints(t, client, sam.ID, 100)

	_, err := model.Query[models.Product]().WhereEq("id", coffee.ProductID).Update(ctx, db.Values{"subscription_only": false})
	must(t, err)
	shopper.PostJSON(api+"/account/redemptions", redeem).AssertOK().AssertJSONCount("coupons", 1)
}
