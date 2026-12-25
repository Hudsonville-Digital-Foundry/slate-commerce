package importer

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func (j *job) customers(ctx context.Context, rows []row) error {
	if err := require(rows, "email"); err != nil {
		return err
	}

	for _, r := range rows {
		email := strings.ToLower(r.get("email"))
		if !strings.Contains(email, "@") {
			j.Skipped++
			j.problem(r, "it has no email address, which Slate knows customers by.")

			continue
		}

		address := models.Address{
			FirstName:  r.get("first name"),
			LastName:   r.get("last name"),
			Company:    r.get("default address company"),
			Address1:   r.get("default address address1"),
			Address2:   r.get("default address address2"),
			City:       r.get("default address city"),
			Region:     r.get("default address province code"),
			PostalCode: strings.TrimPrefix(r.get("default address zip"), "'"),
			Country:    strings.ToUpper(r.get("default address country code")),
			Phone:      r.get("default address phone"),
		}

		customer, created, err := model.UpdateOrCreate[models.Customer](ctx, db.Values{"email": email}, db.Values{
			"first_name": address.FirstName,
			"last_name":  address.LastName,
			"phone":      strings.TrimPrefix(cmp.Or(r.get("phone"), address.Phone), "'"),
			"note":       r.get("note"),
			"tags":       db.NewJSON(list(r.get("tags"))),
		})
		if err != nil {
			return err
		}

		if _, err := marketing.SetAgreed(ctx, email, yes(r.get("accepts email marketing", "accepts marketing"))); err != nil {
			return err
		}

		if err := checkout.SaveAddress(ctx, customer.ID, address); err != nil {
			return err
		}

		j.count(created)
	}

	return nil
}

func (j *job) orders(ctx context.Context, rows []row) error {
	if err := require(rows, "name"); err != nil {
		return err
	}

	if err := require(rows, "lineitem name"); err != nil {
		return err
	}

	for _, group := range groups(rows, func(r row) string { return r.get("name") }) {
		err := db.Transaction(ctx, func(ctx context.Context) error { return j.order(ctx, group) })

		if problem, ok := errors.AsType[*rowProblem](err); ok {
			j.Skipped++
			j.problem(problem.row, "%s", problem.message)
		} else if err != nil {
			return err
		}
	}

	return continueNumbers(ctx)
}

// continueNumbers lets new orders carry on after the highest imported number.
func continueNumbers(ctx context.Context) error {
	_, err := db.Exec(ctx, `
		select setval('order_numbers', greatest(
			(select max(number::bigint) from orders where number ~ '^[0-9]{1,15}$'),
			(select last_value from order_numbers)
		))`)

	return err
}

func (j *job) order(ctx context.Context, rows []row) error {
	first := rows[0]
	name := first.get("name")

	exists, err := model.Query[models.Order]().WhereEq("source", models.SourceImport).WhereEq("external_id", externalID(ctx, name)).Exists(ctx)
	if err != nil {
		return err
	}

	if exists {
		return &rowProblem{first, "order " + name + " was imported before."}
	}

	// Sync may have copied it from Shopify...
	copied, err := model.Query[models.Order]().WhereEq("source", "shopify").WhereEq("store_id", store.From(ctx).ID).WhereEq("external_number", name).Exists(ctx)
	if err != nil {
		return err
	}

	if copied {
		return &rowProblem{first, "order " + name + " was copied from Shopify already."}
	}

	currency := strings.ToUpper(cmp.Or(first.get("currency"), store.From(ctx).Currency))

	var problem error
	amount := func(r row, column string) int64 {
		value, err := money.Parse(cmp.Or(r.get(column), "0"), currency)
		if err != nil {
			problem = cmp.Or(problem, error(&rowProblem{r, column + ": " + err.Error() + "."}))
		}

		return value
	}
	when := func(column string) *time.Time {
		return parseTime(first.get(column))
	}

	number := strings.TrimPrefix(name, "#")
	taken, err := model.Query[models.Order]().WhereEq("number", number).Exists(ctx)
	if err != nil {
		return err
	}
	if taken {
		number = "shopify-" + number
	}

	email := strings.ToLower(first.get("email"))
	order := models.Order{
		Number:            number,
		Token:             rand.Text(),
		StoreID:           store.From(ctx).ID,
		Source:            models.SourceImport,
		ExternalID:        new(externalID(ctx, name)),
		Email:             email,
		Currency:          currency,
		Subtotal:          amount(first, "subtotal"),
		DiscountTotal:     amount(first, "discount amount"),
		ShippingTotal:     amount(first, "shipping"),
		TaxTotal:          amount(first, "taxes"),
		Total:             amount(first, "total"),
		ShippingMethod:    first.get("shipping method"),
		ShippingAddress:   new(db.NewJSON(orderAddress(first, "shipping"))),
		PaymentStatus:     paymentStatus(first.get("financial status")),
		FulfillmentStatus: cmp.Or(map[string]string{"fulfilled": models.Fulfilled, "partial": models.PartiallyFulfilled}[first.get("fulfillment status")], models.Unfulfilled),
		Note:              first.get("notes"),
		PlacedAt:          date.Now(ctx),
		PaidAt:            when("paid at"),
		CanceledAt:        cmp.Or(when("cancelled at"), when("canceled at")),
	}

	order.Status = order.StatusElsewhere()
	if billing := orderAddress(first, "billing"); !billing.Empty() && billing != order.ShippingAddress.V {
		order.BillingAddress = new(db.NewJSON(billing))
	}

	// Shopify's subtotal already has the discount taken off...
	order.Subtotal += order.DiscountTotal
	order.RefundedTotal = min(amount(first, "refunded amount"), order.Total)

	if placed := when("created at"); placed != nil {
		order.PlacedAt = *placed
	}

	if email != "" {
		customer, err := model.Query[models.Customer]().WhereEq("email", email).First(ctx)
		if err == nil {
			order.CustomerID = &customer.ID
		} else if !db.IsNotFound(err) {
			return err
		}
	}

	items := make([]models.OrderItem, 0, len(rows))
	for _, r := range rows {
		quantity, err := strconv.ParseInt(r.get("lineitem quantity"), 10, 64)
		if err != nil || quantity < 1 {
			continue
		}

		item := models.OrderItem{
			Title:            r.get("lineitem name"),
			SKU:              r.get("lineitem sku"),
			Price:            amount(r, "lineitem price"),
			Quantity:         quantity,
			Discount:         amount(r, "lineitem discount"),
			RequiresShipping: yes(r.get("lineitem requires shipping")),
		}
		item.Total = item.Price*quantity - item.Discount

		if order.FulfillmentStatus == models.Fulfilled || r.get("lineitem fulfillment status") == "fulfilled" {
			item.FulfilledQuantity = quantity
		}

		items = append(items, item)
	}

	if problem != nil {
		return problem
	}

	if err := model.Create(ctx, &order); err != nil {
		return fmt.Errorf("order %s: %w", name, err)
	}

	for i := range items {
		items[i].OrderID = order.ID
	}

	if code := first.get("discount code"); code != "" {
		err := model.Create(ctx, &models.OrderDiscount{OrderID: order.ID, Code: code, Title: code, Amount: order.DiscountTotal})
		if err != nil {
			return err
		}
	}

	j.Created++

	return model.InsertMany(ctx, items)
}

func paymentStatus(shopify string) string {
	switch shopify {
	case "paid":
		return models.PaymentPaid
	case "partially_refunded":
		return models.PaymentPartiallyRefunded
	case "refunded":
		return models.PaymentRefunded
	case "voided":
		return models.PaymentVoided
	case "expired":
		return models.PaymentExpired
	case "authorized":
		return models.PaymentAuthorized
	case "partially_paid":
		return models.PaymentPartiallyPaid
	}

	return models.PaymentPending
}

// orderAddress reads the shipping or the billing address of an order.
func orderAddress(r row, kind string) models.Address {
	first, last, _ := strings.Cut(r.get(kind+" name"), " ")

	return models.Address{
		FirstName:  first,
		LastName:   last,
		Company:    r.get(kind + " company"),
		Address1:   cmp.Or(r.get(kind+" address1"), r.get(kind+" street")),
		Address2:   r.get(kind + " address2"),
		City:       r.get(kind + " city"),
		Region:     r.get(kind + " province"),
		PostalCode: strings.TrimPrefix(r.get(kind+" zip"), "'"),
		Country:    r.get(kind + " country"),
		Phone:      r.get(kind + " phone"),
	}
}

func parseTime(text string) *time.Time {
	for _, layout := range []string{"2006-01-02 15:04:05 -0700", time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, text); err == nil {
			return &t
		}
	}

	return nil
}
