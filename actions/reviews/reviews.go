// Package reviews collects what customers think of products. Staff decide which
// reviews the shop shows.
package reviews

import (
	"context"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Review is what a customer fills in.
type Review struct {
	Rating int
	Title  string
	Body   string
	// Name is how the shop shows the customer. When it is empty, it is their
	// first name and the first letter of their last name.
	Name string
}

// Submit saves a customer's review of a product and leaves it for staff to
// check. A customer has one review of each product, so another one replaces it.
func Submit(ctx context.Context, productID int64, customer models.Customer, r Review) (models.Review, error) {
	verified, err := Bought(ctx, customer.ID, productID)
	if err != nil {
		return models.Review{}, err
	}

	name := strings.TrimSpace(r.Name)
	if name == "" {
		name = PublicName(customer.FirstName, customer.LastName)
	}

	review, _, err := model.UpdateOrCreate[models.Review](ctx, db.Values{"product_id": productID, "customer_id": customer.ID}, db.Values{
		"rating": r.Rating, "title": strings.TrimSpace(r.Title), "body": strings.TrimSpace(r.Body), "name": name, "verified": verified,
		"status": models.ReviewPending, "reviewed_at": date.Now(ctx),
	})

	return review, err
}

// PublicName leaves out most of a last name, because reviews are public.
func PublicName(first, last string) string {
	first, last = strings.TrimSpace(first), strings.TrimSpace(last)

	switch {
	case first == "":
		return "A customer"
	case last == "":
		return first
	}

	return first + " " + string([]rune(last)[0]) + "."
}

// Bought reports whether a customer paid for a product. Orders from other
// systems may only know it by its SKU.
func Bought(ctx context.Context, customerID, productID int64) (bool, error) {
	return db.SelectOne[bool](ctx, `
		select exists (
			select 1 from order_items i join orders o on o.id = i.order_id
			where o.customer_id = ? and o.payment_status in ('paid', 'partially_refunded') and (
				i.product_id = ? or
				i.product_id is null and i.sku <> '' and i.sku in (select sku from variants where product_id = ? and deleted_at is null)
			)
		)`, customerID, productID, productID)
}

// Summary is what all published reviews of a product come to.
type Summary struct {
	// Average is nil when there are no reviews.
	Average *float64 `json:"average"`
	Count   int64    `json:"count"`
}

// Summaries returns the summary of each product that has published reviews.
func Summaries(ctx context.Context, productIDs []int64) (map[int64]Summary, error) {
	type row struct {
		ProductID int64
		Average   float64
		Count     int64
	}

	found := map[int64]Summary{}
	if len(productIDs) == 0 {
		return found, nil
	}

	rows, err := db.Select[row](ctx, `
		select product_id, round(avg(rating), 2)::float8 as average, count(*) as count
		from reviews where product_id in (?) and status = ? group by product_id`, db.In(productIDs), models.ReviewPublished)
	for _, r := range rows {
		found[r.ProductID] = Summary{&r.Average, r.Count}
	}

	return found, err
}

// Stars counts the published reviews of a product by their rating, from one
// star to five.
func Stars(ctx context.Context, productID int64) ([5]int64, error) {
	type row struct {
		Rating int
		Count  int64
	}

	var stars [5]int64

	rows, err := db.Select[row](ctx, `
		select rating, count(*) as count from reviews where product_id = ? and status = 'published' group by rating`, productID)
	for _, r := range rows {
		stars[r.Rating-1] = r.Count
	}

	return stars, err
}
