package importer

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/reviews"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/woocommerce"
)

// reviews imports the reviews that WooCommerce shows. What staff decided about
// one in Slate stays when it is imported again.
func (w *wooImport) reviews(ctx context.Context) error {
	products, err := w.reviewedProducts(ctx)
	if err != nil {
		return err
	}

	query := url.Values{"orderby": {"id"}, "order": {"asc"}, "status": {"approved"}}

	return each(ctx, w, "/products/reviews", "Importing reviews", query, func(ctx context.Context, r woocommerce.Review) error {
		productID, known := products[r.ProductID]

		switch {
		case !known:
			w.Skipped++
			w.note("Some reviews were skipped, because Slate doesn't have the product.", plain(r.ProductName))

			return nil
		case r.Rating < 1 || r.Rating > 5:
			w.Skipped++
			w.note("Some reviews were skipped, because they have no stars.", plain(r.ProductName))

			return nil
		}

		return w.saveReview(ctx, productID, r)
	})
}

// reviewedProducts finds Slate's product for each one in WooCommerce, which
// share their handle.
func (w *wooImport) reviewedProducts(ctx context.Context) (map[int64]int64, error) {
	handles := map[string]int64{}

	kept, err := models.Kept[models.Product]().Select("id", "handle").Get[models.Product](ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range kept {
		handles[p.Handle] = p.ID
	}

	products := map[int64]int64{}
	query := url.Values{"orderby": {"id"}, "order": {"asc"}, "_fields": {"id,slug"}}

	err = woocommerce.All(ctx, w.client, "/products", query, func(found []woocommerce.Product) error {
		for _, p := range found {
			if id, ok := handles[slugHandle(p.Slug)]; ok {
				products[p.ID] = id
			}
		}

		return nil
	})

	return products, err
}

func (w *wooImport) saveReview(ctx context.Context, productID int64, r woocommerce.Review) error {
	externalID := fmt.Sprintf("woocommerce:%d", r.ID)
	values := db.Values{"rating": r.Rating, "body": withoutHTML(r.Review), "name": cmp.Or(plain(r.Reviewer), reviews.PublicName("", ""))}

	exists, err := model.Query[models.Review]().WhereEq("external_id", externalID).Exists(ctx)
	if err != nil {
		return err
	}

	w.count(!exists)

	if exists {
		_, err := model.Query[models.Review]().WhereEq("external_id", externalID).Update(ctx, values)

		return err
	}

	review := models.Review{
		ProductID: productID, ExternalID: &externalID, Rating: r.Rating, Body: values["body"].(string), Name: values["name"].(string),
		Verified: r.Verified, Status: models.ReviewPublished, ReviewedAt: date.Now(ctx),
	}
	if written := wooTime(r.DateCreatedGMT); written != nil {
		review.ReviewedAt = *written
	}

	if review.CustomerID, err = reviewer(ctx, productID, r.Email); err != nil {
		return err
	}

	return model.Create(ctx, &review)
}

// reviewer finds the customer who wrote a review. In Slate they have one review
// of each product, so any others have no customer.
func reviewer(ctx context.Context, productID int64, email string) (*int64, error) {
	customer, err := model.Query[models.Customer]().WhereEq("email", strings.ToLower(strings.TrimSpace(email))).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	other, err := model.Query[models.Review]().WhereEq("product_id", productID).WhereEq("customer_id", customer.ID).Exists(ctx)
	if err != nil || other {
		return nil, err
	}

	return &customer.ID, nil
}

var (
	lineEnds = regexp.MustCompile(`(?i)\s*(<br\s*/?>|</p>)\s*`)
	tags     = regexp.MustCompile(`<[^>]*>`)
)

// withoutHTML keeps the text and lines of what WordPress formatted.
func withoutHTML(text string) string {
	return plain(tags.ReplaceAllString(lineEnds.ReplaceAllString(text, "\n"), ""))
}
