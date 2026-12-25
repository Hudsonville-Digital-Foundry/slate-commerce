package storefront

import (
	"time"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/reviews"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/forms"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type review struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Rating int    `json:"rating"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	// Verified says that this person bought the product.
	Verified   bool      `json:"verified"`
	Reply      string    `json:"reply"`
	ReviewedAt time.Time `json:"reviewed_at"`
}

func describeReview(r models.Review) review {
	return review{r.ID, r.Name, r.Rating, r.Title, r.Body, r.Verified, r.Reply, r.ReviewedAt}
}

type ownReview struct {
	review
	Status  string           `json:"status"`
	Product *reviewedProduct `json:"product"`
}

type reviewedProduct struct {
	ID     int64  `json:"id"`
	Handle string `json:"handle"`
	Title  string `json:"title"`
}

func describeOwnReview(r models.Review) ownReview {
	own := ownReview{review: describeReview(r), Status: r.Status}
	if r.Product != nil {
		own.Product = &reviewedProduct{r.Product.ID, r.Product.Handle, r.Product.Title}
	}

	return own
}

type reviewPage struct {
	page[review]
	Average *float64 `json:"average"`
	// Stars counts the reviews with one star, two stars and so on.
	Stars [5]int64 `json:"stars"`
}

type reviewQuery struct {
	Sort    string `json:"sort"`
	PerPage int    `json:"per_page"`
}

func (q *reviewQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Sort, rule.In("newest", "highest", "lowest")),
		rule.Field(&q.PerPage, rule.Between(1, 100)),
	)
}

func findProduct(r *web.Request) (models.Product, error) {
	return models.OnSale(store.From(r).ID).FromRouteBy(r, "product", "handle")
}

func IndexReviews(r *web.Request) *web.Response {
	q := reviewQuery{Sort: "newest", PerPage: 10}
	if err := r.QueryInto(&q); err != nil {
		return web.Fail(err)
	}

	product, err := findProduct(r)
	if err != nil {
		return web.Fail(err)
	}

	query := model.Query[models.Review]().WhereEq("product_id", product.ID).WhereEq("status", models.ReviewPublished)

	switch q.Sort {
	case "highest":
		query = query.OrderByDesc("rating")
	case "lowest":
		query = query.OrderBy("rating")
	}

	found, err := query.OrderByDesc("reviewed_at").OrderByDesc("id").Paginate(r, r.Page(q.PerPage))
	if err != nil {
		return web.Fail(err)
	}

	summaries, err := reviews.Summaries(r, []int64{product.ID})
	if err != nil {
		return web.Fail(err)
	}

	stars, err := reviews.Stars(r, product.ID)
	if err != nil {
		return web.Fail(err)
	}

	described := []review{}
	for _, each := range found.Items() {
		described = append(described, describeReview(each))
	}

	return cached(web.JSON(reviewPage{page[review]{described, metaOf(found)}, summaries[product.ID].Average, stars}))
}

func StoreReview(r *web.Request) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		product, err := findProduct(r)
		if err != nil {
			return web.Fail(err)
		}

		f, err := r.Validate[forms.Review]()
		if err != nil {
			return web.Fail(err)
		}

		saved, err := reviews.Submit(r, product.ID, customer, f.Describe())
		if err != nil {
			return web.Fail(err)
		}
		saved.Product = &product

		return web.Created(describeOwnReview(saved))
	})
}

// IndexOwnReviews lists what a customer wrote, also when the shop doesn't show it.
func IndexOwnReviews(r *web.Request) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		found, err := model.Query[models.Review]().With("product").WhereEq("customer_id", customer.ID).
			OrderByDesc("reviewed_at").OrderByDesc("id").Paginate(r, r.Page(100))
		if err != nil {
			return web.Fail(err)
		}

		described := []ownReview{}
		for _, each := range found.Items() {
			described = append(described, describeOwnReview(each))
		}

		return web.JSON(page[ownReview]{described, metaOf(found)})
	})
}

func DestroyOwnReview(r *web.Request) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		own, err := model.Query[models.Review]().WhereEq("customer_id", customer.ID).FromRouteBy(r, "review", "id")
		if err != nil {
			return web.Fail(err)
		}

		if err := model.Delete(r, &own); err != nil {
			return web.Fail(err)
		}

		return web.NoContent()
	})
}
