package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func TestStaffDecideWhichReviewsTheShopShows(t *testing.T) {
	client := tests.New(t)
	order, _ := paidOrder(t, client, 5, 2)
	buyer, browser := customer(t, client, order.Email), customer(t, client, "browser@example.com")
	path := api + "/products/shirt/reviews"

	client.PostJSON(path, obj{"rating": 5}).AssertStatus(401)
	buyer.PostJSON(path, obj{"rating": 6}).AssertInvalid("rating")
	buyer.PostJSON(api+"/products/nothing/reviews", obj{"rating": 5}).AssertNotFound()
	buyer.PostJSON(path, obj{"rating": 4, "title": "Soft", "body": "Fits well."}).AssertCreated().
		AssertJSONPath("name", "Robin V.").AssertJSONPath("verified", true).AssertJSONPath("status", "pending")
	browser.PostJSON(path, obj{"rating": 1, "name": "Bea"}).AssertCreated().AssertJSONPath("verified", false).AssertJSONPath("name", "Bea")

	client.GetJSON(path).AssertOK().AssertJSONCount("data", 0).AssertJSONPath("average", nil)
	client.GetJSON(api+"/products/shirt").AssertJSONPath("rating.count", 0)

	manager := signIn(client, models.RoleManager)
	manager.Get("/admin").AssertProp("summary.reviews", 2)
	written, err := model.Query[models.Review]().OrderBy("id").Get(client.Context())
	must(t, err)
	first, second := "/admin/reviews/"+text(written[0].ID), "/admin/reviews/"+text(written[1].ID)
	manager.PutJSON(first, obj{"status": "loved"}).AssertInvalid("status")
	manager.WithoutRedirects().PutJSON(first, obj{"status": "published", "reply": "Thanks!"}).AssertFound()
	manager.WithoutRedirects().PutJSON(second, obj{"status": "published"}).AssertFound()

	client.GetJSON(path+"?sort=lowest").AssertJSONCount("data", 2).AssertJSONPath("data.0.rating", 1).AssertJSONPath("data.1.reply", "Thanks!").
		AssertJSONPath("average", 2.5).AssertJSONPath("stars", []any{1, 0, 0, 1, 0}).AssertJSONMissingPath("data.0.customer_id")
	client.GetJSON(api+"/products").AssertJSONPath("data.0.rating.average", 2.5)

	manager.WithoutRedirects().PutJSON(second, obj{"status": "rejected"}).AssertFound()
	client.GetJSON(path).AssertJSONCount("data", 1)

	// Another review replaces the first, and staff have to look at it again...
	buyer.PostJSON(path, obj{"rating": 2, "title": "It shrank"}).AssertCreated()
	client.AssertDatabaseCount("reviews", 2)
	client.GetJSON(path).AssertJSONCount("data", 0)
	buyer.GetJSON(api+"/account/reviews").AssertJSONCount("data", 1).AssertJSONPath("data.0.status", "pending").AssertJSONPath("data.0.product.handle", "shirt")

	browser.DeleteJSON(api + "/account/reviews/" + text(written[0].ID)).AssertNotFound()
	buyer.DeleteJSON(api + "/account/reviews/" + text(written[0].ID)).AssertNoContent()
	manager.WithoutRedirects().DeleteJSON(second).AssertFound()
	client.AssertDatabaseCount("reviews", 0)
}

func TestReviewsAreForManagers(t *testing.T) {
	client := tests.New(t)
	signIn(client, models.RoleFulfillment).Get("/admin/reviews").AssertForbidden()
	signIn(client, models.RoleManager).Get("/admin/reviews?status=pending&search=mug").AssertOK().AssertInertia("Admin/Reviews")
}

func TestABuyerReviewsFromTheOrderPage(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	order, shirt := paidOrder(t, client, 5, 2)
	other := sell(t, ctx, "Hat", 1000, 5)
	page := "/checkout/orders/" + order.Token

	client.Get(page).AssertProp("reviews", []any{})
	client.PostJSON(page+"/reviews", obj{"product_id": shirt.ProductID, "rating": 5}).AssertInvalid("rating")

	signIn(client, models.RoleOwner).WithoutRedirects().PostJSON("/admin/orders/"+text(order.ID)+"/fulfillments", obj{}).AssertFound()
	client.Get(page).AssertProp("reviews.0.title", "Shirt").AssertProp("reviews.0.review", nil)

	client.PostJSON(page+"/reviews", obj{"product_id": other.ProductID, "rating": 5}).AssertInvalid("rating")
	client.PostJSON(page+"/reviews", obj{"product_id": shirt.ProductID}).AssertInvalid("rating")
	client.WithoutRedirects().PostJSON(page+"/reviews", obj{"product_id": shirt.ProductID, "rating": 5, "body": "Lovely"}).AssertFound()

	client.AssertDatabaseHas("reviews", db.Values{"product_id": shirt.ProductID, "customer_id": *order.CustomerID, "verified": true, "status": "pending"})
	client.Get(page).AssertProp("reviews.0.review.rating", 5)
}
