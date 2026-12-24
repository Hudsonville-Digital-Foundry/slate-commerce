package importer

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/woocommerce"
)

func (w *wooImport) customers(ctx context.Context) error {
	query := url.Values{"orderby": {"id"}, "order": {"asc"}}

	return each(ctx, w, "/customers", "Importing customers", query, func(ctx context.Context, c woocommerce.Customer) error {
		email := strings.ToLower(strings.TrimSpace(cmp.Or(c.Email, c.Billing.Email)))
		if !strings.Contains(email, "@") {
			w.skip(fmt.Sprintf("Customer %d", c.ID), "Slate knows customers by their email address, and this one has none.")

			return nil
		}

		address := wooAddress(c.Shipping, c.Billing)

		customer, err := model.Query[models.Customer]().WhereEq("email", email).First(ctx)
		if db.IsNotFound(err) {
			w.count(true)

			return addCustomer(ctx, email, cmp.Or(c.FirstName, address.FirstName), cmp.Or(c.LastName, address.LastName), c.Billing.Phone, address)
		}
		if err != nil {
			return err
		}

		w.count(false)

		err = model.Update(ctx, &customer, db.Values{
			"first_name": cmp.Or(c.FirstName, address.FirstName, customer.FirstName),
			"last_name":  cmp.Or(c.LastName, address.LastName, customer.LastName),
			"phone":      cmp.Or(c.Billing.Phone, customer.Phone),
		})
		if err != nil {
			return err
		}

		return checkout.SaveAddress(ctx, customer.ID, address)
	})
}

func addCustomer(ctx context.Context, email, first, last, phone string, address models.Address) error {
	customer := models.Customer{Email: &email, FirstName: first, LastName: last, Phone: phone, Tags: db.NewJSON([]string{})}
	if err := model.Create(ctx, &customer); err != nil {
		return err
	}

	return checkout.SaveAddress(ctx, customer.ID, address)
}

// wooAddress is where to send things, which is the billing address when the
// customer gave no other.
func wooAddress(shipping, billing woocommerce.Address) models.Address {
	a := shipping
	if a.Address1 == "" && a.City == "" {
		a = billing
	}

	a.Phone = cmp.Or(a.Phone, billing.Phone)

	return describeAddress(a)
}

func describeAddress(a woocommerce.Address) models.Address {
	return models.Address{
		FirstName: a.FirstName, LastName: a.LastName, Company: a.Company, Address1: a.Address1, Address2: a.Address2,
		City: a.City, Region: a.State, PostalCode: a.Postcode, Country: a.Country, Phone: a.Phone,
	}
}

func (w *wooImport) orders(ctx context.Context) error {
	query := url.Values{"orderby": {"id"}, "order": {"asc"}, "status": {"any"}}

	err := each(ctx, w, "/orders", "Importing orders", query, func(ctx context.Context, o woocommerce.Order) error {
		// Nobody paid for these...
		if slices.Contains([]string{"checkout-draft", "auto-draft", "trash", "failed"}, o.Status) {
			return nil
		}

		return db.Transaction(ctx, func(ctx context.Context) error { return w.saveOrder(ctx, o) })
	})
	if err != nil {
		return err
	}

	return continueNumbers(ctx)
}

func (w *wooImport) saveOrder(ctx context.Context, o woocommerce.Order) error {
	order := w.describeOrder(ctx, o)

	before, err := model.Query[models.Order]().WhereEq("source", models.SourceImport).WhereEq("external_id", *order.ExternalID).First(ctx)
	if err == nil {
		w.count(false)

		return advance(ctx, before, order)
	}
	if !db.IsNotFound(err) {
		return err
	}

	// Sync keeps the orders that it copies up to date itself...
	copied, err := model.Query[models.Order]().WhereEq("source", "woocommerce").WhereEq("store_id", store.From(ctx).ID).WhereEq("external_number", "#"+order.Number).
		WhereRaw("external_id like ?", fmt.Sprintf("%%:%d", o.ID)).Exists(ctx)
	if err != nil {
		return err
	}
	if copied {
		w.Skipped++
		w.note("Some orders were skipped, because sync already copies them.", "")

		return nil
	}

	taken, err := model.Query[models.Order]().WhereEq("number", order.Number).Exists(ctx)
	if err != nil {
		return err
	}
	if taken {
		order.Number = "woocommerce-" + order.Number
	}

	if strings.Contains(order.Email, "@") {
		if order.CustomerID, err = buyer(ctx, order, o); err != nil {
			return err
		}
	}

	if err := model.Create(ctx, &order); err != nil {
		return fmt.Errorf("order %s: %w", o.Number, err)
	}

	if err := saveDiscounts(ctx, order, o); err != nil {
		return err
	}

	items := orderItems(o, order)
	for i := range items {
		items[i].OrderID = order.ID
	}

	w.count(true)

	if len(items) == 0 {
		return nil
	}

	return model.InsertMany(ctx, items)
}

func saveDiscounts(ctx context.Context, order models.Order, o woocommerce.Order) error {
	for _, coupon := range o.Coupons {
		code := checkout.NormalizeCode(coupon.Code)
		err := model.Create(ctx, &models.OrderDiscount{OrderID: order.ID, Code: code, Title: code, Amount: max(amount(coupon.Discount, order.Currency), 0)})
		if err != nil {
			return err
		}
	}

	for _, fee := range o.Fees {
		if value := amount(fee.Total, order.Currency); value < 0 {
			err := model.Create(ctx, &models.OrderDiscount{OrderID: order.ID, Title: cmp.Or(plain(fee.Name), "Fee"), Amount: -value})
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// advance brings an order that was imported before up to date, for stores
// that kept selling in WooCommerce after a first import.
func advance(ctx context.Context, before, now models.Order) error {
	changes := db.Values{
		"status": now.Status, "payment_status": now.PaymentStatus, "refunded_total": now.RefundedTotal, "paid_at": now.PaidAt, "canceled_at": now.CanceledAt,
	}

	if now.FulfillmentStatus == models.Fulfilled && before.FulfillmentStatus != models.Fulfilled {
		changes["fulfillment_status"] = models.Fulfilled

		if _, err := db.Exec(ctx, "update order_items set fulfilled_quantity = quantity where order_id = ?", before.ID); err != nil {
			return err
		}
	}

	return model.Update(ctx, &before, changes)
}

// buyer finds the order's customer. Guests have no account in WooCommerce, so
// they become customers here.
func buyer(ctx context.Context, order models.Order, o woocommerce.Order) (*int64, error) {
	customer, err := model.Query[models.Customer]().WhereEq("email", order.Email).First(ctx)
	if db.IsNotFound(err) {
		address := wooAddress(o.Shipping, o.Billing)
		if err := addCustomer(ctx, order.Email, o.Billing.FirstName, o.Billing.LastName, o.Billing.Phone, address); err != nil {
			return nil, err
		}

		customer, err = model.Query[models.Customer]().WhereEq("email", order.Email).First(ctx)
	}

	return &customer.ID, err
}

func (w *wooImport) describeOrder(ctx context.Context, o woocommerce.Order) models.Order {
	currency := cmp.Or(strings.ToUpper(o.Currency), store.From(ctx).Currency)
	order := models.Order{
		Number:            cmp.Or(o.Number, strconv.FormatInt(o.ID, 10)),
		Token:             rand.Text(),
		StoreID:           store.From(ctx).ID,
		Source:            models.SourceImport,
		ExternalID:        new(externalID(ctx, fmt.Sprintf("woocommerce:%d", o.ID))),
		Email:             strings.ToLower(strings.TrimSpace(o.Billing.Email)),
		Currency:          currency,
		DiscountTotal:     amount(o.DiscountTotal, currency),
		ShippingTotal:     amount(o.ShippingTotal, currency),
		TaxTotal:          amount(o.TotalTax, currency),
		Total:             amount(o.Total, currency),
		ShippingAddress:   new(db.NewJSON(wooAddress(o.Shipping, o.Billing))),
		PaymentStatus:     models.PaymentPending,
		FulfillmentStatus: models.Unfulfilled,
		Note:              o.CustomerNote,
		PlacedAt:          date.Now(ctx),
		PaidAt:            wooTime(o.DatePaidGMT),
	}

	if placed := wooTime(o.DateCreatedGMT); placed != nil {
		order.PlacedAt = *placed
	}

	for _, item := range o.Items {
		order.Subtotal += amount(item.Subtotal, currency)
	}
	// Slate has no fees, so one that was added is something bought, and one
	// that was taken off is a discount...
	for _, fee := range o.Fees {
		if value := amount(fee.Total, currency); value > 0 {
			order.Subtotal += value
		} else {
			order.DiscountTotal -= value
		}
	}

	if billing := describeAddress(o.Billing); !billing.Empty() && billing != order.ShippingAddress.V {
		order.BillingAddress = new(db.NewJSON(billing))
	}
	if len(o.ShippingLines) > 0 {
		order.ShippingMethod = plain(o.ShippingLines[0].MethodTitle)
	}

	for _, refund := range o.Refunds {
		order.RefundedTotal -= amount(refund.Total, currency)
	}
	order.RefundedTotal = min(max(order.RefundedTotal, 0), order.Total)

	if o.Status == "completed" {
		order.FulfillmentStatus = models.Fulfilled
	}

	switch {
	case o.Status == "refunded":
		order.PaymentStatus, order.RefundedTotal = models.PaymentRefunded, order.Total
	case o.Status == "cancelled" && order.PaidAt == nil:
		order.PaymentStatus = models.PaymentVoided
	case order.RefundedTotal > 0 && order.RefundedTotal == order.Total:
		order.PaymentStatus = models.PaymentRefunded
	case order.RefundedTotal > 0:
		order.PaymentStatus = models.PaymentPartiallyRefunded
	case order.PaidAt != nil || o.Status == "completed":
		order.PaymentStatus = models.PaymentPaid
	}

	if o.Status == "cancelled" {
		order.CanceledAt = cmp.Or(wooTime(o.DateModifiedGMT), &order.PlacedAt)
	}

	order.Status = order.StatusElsewhere()

	return order
}

func orderItems(o woocommerce.Order, order models.Order) []models.OrderItem {
	var items []models.OrderItem

	for _, line := range o.Items {
		quantity := int64(line.Quantity)
		if quantity < 1 {
			continue
		}

		subtotal, total := amount(line.Subtotal, order.Currency), amount(line.Total, order.Currency)
		items = append(items, models.OrderItem{
			ExternalID: strconv.FormatInt(line.ID, 10), Title: plain(line.Name), SKU: line.SKU, Price: subtotal / quantity, Quantity: quantity, Discount: max(subtotal-total, 0),
			Tax: amount(line.TotalTax, order.Currency), Total: total, RequiresShipping: true,
		})
	}

	for _, fee := range o.Fees {
		if value := amount(fee.Total, order.Currency); value > 0 {
			items = append(items, models.OrderItem{
				ExternalID: strconv.FormatInt(fee.ID, 10), Title: cmp.Or(plain(fee.Name), "Fee"), Price: value, Quantity: 1, Tax: amount(fee.TotalTax, order.Currency), Total: value,
			})
		}
	}

	if order.FulfillmentStatus == models.Fulfilled {
		for i := range items {
			items[i].FulfilledQuantity = items[i].Quantity
		}
	}

	return items
}

func (w *wooImport) coupons(ctx context.Context) error {
	query := url.Values{"orderby": {"id"}, "order": {"asc"}}

	return each(ctx, w, "/coupons", "Importing coupons", query, func(ctx context.Context, c woocommerce.Coupon) error {
		discount, reason := describeCoupon(ctx, c)
		if reason != "" {
			w.skip("Coupon "+c.Code, reason)

			return nil
		}

		known, err := model.Query[models.DiscountCode]().With("discount").WhereEq("code", discount.Title).First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil && known.Discount.StoreID != discount.StoreID {
			w.skip("Coupon "+c.Code, "Another store has a discount with this code.")

			return nil
		}
		w.count(err != nil)

		return saveCoupon(ctx, known, discount)
	})
}

func saveCoupon(ctx context.Context, known models.DiscountCode, coupon models.Discount) error {
	if known.ID == 0 {
		return db.Transaction(ctx, func(ctx context.Context) error {
			if err := model.Create(ctx, &coupon); err != nil {
				return err
			}

			return model.Create(ctx, &models.DiscountCode{DiscountID: coupon.ID, Code: coupon.Title, UsedCount: coupon.UsedCount})
		})
	}

	return model.Update(ctx, known.Discount, db.Values{
		"kind": coupon.Kind, "value": coupon.Value, "minimum_subtotal": coupon.MinimumSubtotal, "usage_limit": coupon.UsageLimit,
		"used_count": max(known.Discount.UsedCount, coupon.UsedCount), "active": coupon.Active, "ends_at": coupon.EndsAt,
	})
}

// describeCoupon explains why when Slate can't keep to a coupon's rules,
// because without them it would give more away than it should.
func describeCoupon(ctx context.Context, c woocommerce.Coupon) (discount models.Discount, reason string) {
	currency := store.From(ctx).Currency
	discount = models.Discount{
		StoreID: store.From(ctx).ID,
		Title:   checkout.NormalizeCode(c.Code), MinimumSubtotal: amount(c.MinimumAmount, currency), UsageLimit: c.UsageLimit,
		UsedCount: c.UsageCount, Active: c.Status == "" || c.Status == "publish", EndsAt: wooTime(c.DateExpiresGMT),
	}

	limited := func(limit *int) bool { return limit != nil && *limit > 0 }
	if !limited(c.UsageLimit) {
		discount.UsageLimit = nil
	}

	// Percentages are in hundredths too, like dollars and cents...
	percentage := amount(c.Amount, "USD")

	switch {
	case discount.Title == "":
		return discount, "it has no code."
	case len(c.ProductIDs)+len(c.ExcludedProductIDs)+len(c.Categories)+len(c.ExcludedCategories) > 0 || c.ExcludeSaleItems || limited(c.LimitUsageToItems) || c.DiscountType == "fixed_product":
		return discount, "it's only for some products, and Slate's discounts are for the whole order."
	case len(c.Emails) > 0 || limited(c.UsageLimitPerUser):
		return discount, "it's limited per customer, which Slate can't check."
	case amount(c.MaximumAmount, currency) > 0:
		return discount, "it has a maximum order amount, which Slate can't check."
	case c.FreeShipping && percentage > 0:
		return discount, "it gives both free delivery and money off, and Slate's discounts do one of them."
	case c.FreeShipping:
		discount.Kind = models.DiscountFreeShipping
	case percentage == 0:
		return discount, "it gives no discount."
	case c.DiscountType == "percent" && percentage <= 10_000:
		discount.Kind, discount.Value = models.DiscountPercentage, percentage
	case c.DiscountType == "fixed_cart":
		discount.Kind, discount.Value = models.DiscountFixedAmount, amount(c.Amount, currency)
	default:
		return discount, fmt.Sprintf("Slate doesn't have discounts of the type %q.", c.DiscountType)
	}

	return discount, ""
}
