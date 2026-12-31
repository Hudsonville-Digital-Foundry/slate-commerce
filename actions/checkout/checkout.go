package checkout

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/tax"
)

// paymentWindow is how long stock is held for a shopper who is paying. Stripe
// doesn't accept less than 30 minutes.
const paymentWindow = 35 * time.Minute

// Details is what a shopper fills in at checkout.
type Details struct {
	Destination
	// Billing is nil when it is the same as the address of the destination.
	Billing *models.Address
	Email   string
	// AcceptsMarketing says that the shopper agreed to marketing emails.
	AcceptsMarketing bool
	Provider         string
	// ExpectedTotal is the total the shopper saw. Nobody is asked to pay
	// anything else.
	ExpectedTotal int64
	// PONumber is what the customer's own books know the order by.
	PONumber string
	// ExpectedCredit is the store credit that the shopper saw being used.
	ExpectedCredit int64
	// AgreesToRenew says that the shopper agreed to the orders that follow when
	// they subscribe to something.
	AgreesToRenew bool
	// Texts is set when the shopper wants texts about the order.
	Texts *models.TextAgreement
}

// Place turns a cart into an order that waits for payment, and returns where
// to send the shopper: the payment page, or the order's own page when there
// is nothing left to pay.
func Place(ctx context.Context, cart models.Cart, details Details) (string, error) {
	previous, err := openOrder(ctx, cart.ID)
	if err != nil {
		return "", err
	}

	if previous != nil {
		settled, err := CancelPending(ctx, *previous)
		if err != nil {
			return "", err
		}

		if settled.Collected() || settled.Owed() {
			return OrderURL(ctx, settled), nil
		}
	}

	order, items, err := place(ctx, cart, details)
	if err != nil {
		return "", err
	}

	if order.Collected() || order.Owed() {
		return OrderURL(ctx, order), nil
	}

	return startPayment(ctx, order, items)
}

// OrderURL is the page where a shopper follows their order.
func OrderURL(ctx context.Context, order models.Order) string {
	return store.From(ctx).URL + "/checkout/orders/" + order.Token
}

// DownloadURL is where a shopper gets a file that came with their order.
func DownloadURL(orderURL string, download models.Download) string {
	return orderURL + "/downloads/" + strconv.FormatInt(download.ID, 10)
}

func openOrder(ctx context.Context, cartID int64) (*models.Order, error) {
	order, err := model.Query[models.Order]().WhereEq("cart_id", cartID).WhereNe("status", models.OrderCanceled).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &order, err
}

func place(ctx context.Context, cart models.Cart, details Details) (order models.Order, items []models.OrderItem, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if cart, err = model.Query[models.Cart]().LockForUpdate().Find(ctx, cart.ID); err != nil {
			return err
		}

		err = model.Update(ctx, &cart, db.Values{"email": NormalizeEmail(details.Email), "accepts_marketing": details.AcceptsMarketing})
		if err != nil {
			return err
		}

		// Store credit is money now, so it doesn't mix with paying later...
		if details.Provider == PayLater {
			details.UseStoreCredit = false
		}

		quote, err := Price(ctx, cart, details.Destination)
		if err != nil {
			return err
		}

		if len(quote.Problems) > 0 {
			return &quote.Problems[0]
		}

		if quote.TaxPending {
			return &Problem{"address.postal_code", "Enter a complete postal code, so that we can work out the tax."}
		}

		if quote.Total != details.ExpectedTotal {
			return &Problem{"cart", "The total has changed to " + money.Format(quote.Total, quote.Currency) + ". Check it and try again."}
		}

		if quote.StoreCredit != details.ExpectedCredit {
			return &Problem{"cart", "Your store credit has changed to " + money.Format(quote.StoreCreditAvailable, quote.Currency) + ". Check it and try again."}
		}

		switch {
		case quote.Subscribes() && !details.AgreesToRenew:
			return &Problem{"agrees_to_renew", "Tick the box to agree to the orders that follow. Without that, we can't start your subscription."}
		case quote.Subscribes() && quote.AmountDue == 0:
			return &Problem{"cart", "There's nothing to pay now, so we can't save a card for the orders that follow. Remove the discount code to continue."}
		}

		later := details.Provider == PayLater && quote.PaymentDays() > 0
		if quote.AmountDue > 0 && !later {
			if err := checkProvider(ctx, details.Provider, quote.Subscribes()); err != nil {
				return err
			}
		}

		customer, err := buyer(ctx, cart, NormalizeEmail(details.Email), details.Address)
		if err != nil {
			return err
		}

		if order, err = newOrder(ctx, quote, customer, details); err != nil {
			return err
		}
		order.CartID = &cart.ID
		if err := agreeToTexts(ctx, &order, details.Texts); err != nil {
			return err
		}
		if later {
			owe(&order, quote.PaymentDays())
		}

		if items, err = save(ctx, &order, quote); err != nil {
			return err
		}

		if later {
			return announceOwed(ctx, &order)
		}

		if err := outbox.Publish(ctx, outbox.OrderPlaced, orders.Event(order)); err != nil {
			return err
		}

		if err := payWithCredit(ctx, order, quote.StoreCredit); err != nil {
			return err
		}

		if quote.AmountDue == 0 {
			return markPaid(ctx, &order)
		}

		return model.Create(ctx, &models.Payment{
			OrderID: order.ID, Provider: details.Provider, Status: string(payment.Pending), Amount: quote.AmountDue, Currency: order.Currency,
		})
	})

	if short, ok := errors.AsType[*inventory.OutOfStock](err); ok {
		return order, items, &Problem{"cart", "There isn't enough left of " + strings.Join(short.Titles, ", ") + "."}
	}

	if db.IsUniqueViolation(err) {
		return order, items, &Problem{"cart", "This cart is already being checked out. Wait a moment and try again."}
	}

	return order, items, err
}

func agreeToTexts(ctx context.Context, order *models.Order, agreed *models.TextAgreement) error {
	if agreed == nil {
		return nil
	}

	order.TextPhone = agreed.Phone

	return model.Create(ctx, agreed.Consent(order.StoreID))
}

func payWithCredit(ctx context.Context, order models.Order, amount int64) error {
	if amount == 0 {
		return nil
	}

	err := credit.Add(ctx, credit.Entry{
		CustomerID: *order.CustomerID, Amount: -amount, Kind: models.CreditOrder, Note: "Order " + order.Number,
		Key: fmt.Sprintf("order:%d", order.ID), OrderID: &order.ID,
	})
	if _, ok := errors.AsType[*credit.Problem](err); ok {
		return &Problem{"cart", "Your store credit has changed. Check the total and try again."}
	}
	if err != nil {
		return err
	}

	return model.Create(ctx, &models.Payment{
		OrderID: order.ID, Provider: models.PaidWithCredit, Status: string(payment.Paid), Amount: amount, Currency: order.Currency,
		PaidAt: new(date.Now(ctx)),
	})
}

// returnCredit gives back the store credit of an order that nobody finished
// paying for.
func returnCredit(ctx context.Context, order models.Order) error {
	paid, err := model.Query[models.Payment]().WhereEq("order_id", order.ID).
		WhereEq("provider", models.PaidWithCredit).WhereEq("status", payment.Paid).Get(ctx)
	if err != nil {
		return err
	}

	for _, p := range paid {
		if err := model.Update(ctx, &p, db.Values{"status": payment.Canceled}); err != nil {
			return err
		}

		err := credit.Add(ctx, credit.Entry{
			CustomerID: *order.CustomerID, Amount: p.Amount, Kind: models.CreditReleased, Note: "Order " + order.Number + " wasn't paid",
			Key: fmt.Sprintf("released:%d", p.ID), OrderID: &order.ID,
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// Providers lists the ways to pay for something. A subscription needs one that
// can keep the shopper's card.
func Providers(ctx context.Context, subscribes bool) ([]module.PaymentOption, error) {
	options, err := module.From(ctx).Payments(ctx)

	if subscribes {
		options = slices.DeleteFunc(options, func(o module.PaymentOption) bool {
			_, keeps := o.Provider.(payment.Keeper)

			return !keeps
		})
	}

	return options, err
}

func checkProvider(ctx context.Context, id string, subscribes bool) error {
	options, err := Providers(ctx, subscribes)
	if err != nil {
		return err
	}

	if !slices.ContainsFunc(options, func(o module.PaymentOption) bool { return o.ID == id }) {
		return &Problem{"provider", "Choose how to pay."}
	}

	return nil
}

func boughtFor(order *models.Order, company *models.Company) {
	if company == nil {
		return
	}

	order.CompanyID, order.TaxExempt = &company.ID, company.TaxExempt
	if company.TaxExempt {
		order.TaxCertificate = company.TaxCertificate
	}
}

// newOrder describes an order that waits for its payment. It isn't saved yet.
func newOrder(ctx context.Context, quote Quote, customer models.Customer, details Details) (models.Order, error) {
	number, err := NextNumber(ctx)
	if err != nil {
		return models.Order{}, err
	}

	now := date.Now(ctx)
	order := models.Order{
		StoreID:           quote.storeID,
		Number:            number,
		Token:             rand.Text(),
		Source:            models.SourceOnline,
		CustomerID:        &customer.ID,
		Email:             NormalizeEmail(details.Email),
		PONumber:          strings.TrimSpace(details.PONumber),
		Currency:          quote.Currency,
		Subtotal:          quote.Subtotal,
		DiscountTotal:     quote.DiscountTotal,
		ShippingTotal:     quote.ShippingTotal,
		TaxTotal:          quote.TaxTotal,
		TaxProvider:       quote.taxProvider,
		TaxReference:      quote.taxReference,
		TaxEstimated:      quote.taxEstimated,
		TaxesIncluded:     quote.TaxesIncluded,
		Total:             quote.Total,
		ShippingAddress:   new(db.NewJSON(details.Address)),
		Status:            models.OrderPending,
		PaymentStatus:     models.PaymentPending,
		FulfillmentStatus: models.Unfulfilled,
		PlacedAt:          now,
		ExpiresAt:         new(now.Add(paymentWindow)),
	}

	boughtFor(&order, quote.terms.Company)

	if details.Billing != nil && *details.Billing != details.Address {
		order.BillingAddress = new(db.NewJSON(*details.Billing))
	}

	if quote.ShippingRate != nil {
		order.ShippingMethod, order.ShippingRateID = quote.ShippingRate.Name, quote.ShippingRate.ID
	}

	return order, nil
}

// save writes down an order with its items, and takes the stock and the
// discount that they use.
func save(ctx context.Context, order *models.Order, quote Quote) ([]models.OrderItem, error) {
	if err := model.Create(ctx, order); err != nil {
		return nil, err
	}

	items, err := createItems(ctx, *order, quote)
	if err != nil {
		return nil, err
	}

	if err := catalog.KeepCosts(ctx, order.ID); err != nil {
		return nil, err
	}

	if err := inventory.Reserve(ctx, items); err != nil {
		return nil, err
	}

	return items, useDiscount(ctx, *order, quote)
}

// NextNumber takes the next number that people know orders by.
func NextNumber(ctx context.Context) (string, error) {
	number, err := db.SelectOne[int64](ctx, "select nextval('order_numbers')")

	return strconv.FormatInt(number, 10), err
}

// buyer is whoever is signed in, or else the customer with the email address. An
// order that a signed-in customer has sent to another address stays theirs.
func buyer(ctx context.Context, cart models.Cart, email string, address models.Address) (models.Customer, error) {
	if cart.CustomerID == nil {
		return Customer(ctx, email, address)
	}

	customer, err := model.Query[models.Customer]().With("addresses").Find(ctx, *cart.CustomerID)
	if err != nil || len(customer.Addresses) > 0 {
		return customer, err
	}

	if customer.FirstName+customer.LastName == "" {
		if err := model.Update(ctx, &customer, db.Values{"first_name": address.FirstName, "last_name": address.LastName}); err != nil {
			return customer, err
		}
	}

	return customer, SaveAddress(ctx, customer.ID, address)
}

// Customer finds the customer with an email address, or creates one. A new
// customer's address book starts with the given address.
func Customer(ctx context.Context, email string, address models.Address) (models.Customer, error) {
	customer, created, err := model.FirstOrCreate[models.Customer](ctx, db.Values{"email": email}, db.Values{
		"first_name": address.FirstName, "last_name": address.LastName, "phone": address.Phone,
	})
	if err != nil || !created {
		return customer, err
	}

	return customer, SaveAddress(ctx, customer.ID, address)
}

// CustomerByPhone finds the customer of a sale that has a phone number and no
// email address, or adds one. It returns nil when there is no usable number.
//
// Customers type their own number in their account, so one with an email address
// only matches when the last name does too.
func CustomerByPhone(ctx context.Context, address models.Address) (*models.Customer, error) {
	number := strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}

		return r
	}, address.Phone)
	if len(number) < 7 {
		return nil, nil
	}
	number = number[max(len(number)-10, 0):]

	return db.TransactionValue(ctx, func(ctx context.Context) (*models.Customer, error) {
		// Two sales at once would otherwise add the same person twice...
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtext('customer phone'), hashtext(?))", number); err != nil {
			return nil, err
		}

		customer, err := model.Query[models.Customer]().
			WhereRaw(`phone <> '' and right(regexp_replace(phone, '\D', '', 'g'), 10) = ?`, number).
			WhereRaw("(email is null or last_name <> '' and lower(last_name) = lower(?))", address.LastName).
			OrderByRaw("email is null desc, id").First(ctx)
		if !db.IsNotFound(err) {
			return &customer, err
		}

		customer = models.Customer{FirstName: address.FirstName, LastName: address.LastName, Phone: address.Phone}
		if err := model.Create(ctx, &customer); err != nil {
			return nil, err
		}

		return &customer, SaveAddress(ctx, customer.ID, address)
	})
}

// SaveAddress makes an address the default one in a customer's address book.
func SaveAddress(ctx context.Context, customerID int64, a models.Address) error {
	if a.Empty() {
		return nil
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.Customer]().LockForUpdate().Find(ctx, customerID); err != nil {
			return err
		}

		known, err := model.Query[models.CustomerAddress]().WhereEq("customer_id", customerID).OrderBy("id").Get(ctx)
		if err != nil {
			return err
		}

		_, err = model.Query[models.CustomerAddress]().WhereEq("customer_id", customerID).WhereEq("is_default", true).
			Update(ctx, db.Values{"is_default": false})
		if err != nil {
			return err
		}

		if at := slices.IndexFunc(known, func(k models.CustomerAddress) bool { return k.Address() == a }); at >= 0 {
			_, err := model.Query[models.CustomerAddress]().WhereEq("id", known[at].ID).Update(ctx, db.Values{"is_default": true})

			return err
		}

		return model.Create(ctx, &models.CustomerAddress{
			CustomerID: customerID, FirstName: a.FirstName, LastName: a.LastName, Company: a.Company, Address1: a.Address1, Address2: a.Address2,
			City: a.City, Region: a.Region, PostalCode: a.PostalCode, Country: a.Country, Phone: a.Phone, IsDefault: true,
		})
	})
}

func createItems(ctx context.Context, order models.Order, quote Quote) ([]models.OrderItem, error) {
	items := make([]models.OrderItem, len(quote.Lines))

	for i, line := range quote.Lines {
		items[i] = models.OrderItem{
			OrderID:          order.ID,
			ProductID:        &line.ProductID,
			VariantID:        &line.VariantID,
			Title:            line.Title,
			VariantTitle:     line.VariantTitle,
			SKU:              line.SKU,
			Options:          db.NewJSON(line.options),
			Properties:       db.NewJSON(line.Properties),
			Price:            line.Price,
			Quantity:         line.Quantity,
			Discount:         line.Discount,
			Tax:              line.Tax,
			Total:            line.Total,
			RequiresShipping: line.variant.RequiresShipping,
			WeightGrams:      line.variant.WeightGrams,
		}
		if line.Plan != nil {
			items[i].Plan = new(db.NewJSON(*line.Plan))
		}

		if err := model.Create(ctx, &items[i]); err != nil {
			return nil, err
		}

		for _, c := range line.Contents {
			err := model.Create(ctx, &models.OrderItemComponent{
				OrderItemID: items[i].ID, VariantID: c.VariantID, Title: c.Title, VariantTitle: c.VariantTitle, SKU: c.SKU, Quantity: c.Quantity,
			})
			if err != nil {
				return nil, err
			}
		}

		if err := saveTaxes(ctx, order.ID, &items[i].ID, line.taxes); err != nil {
			return nil, err
		}
	}

	if err := saveTaxes(ctx, order.ID, nil, quote.shippingTaxes); err != nil {
		return nil, err
	}

	return items, orders.RememberDownloads(ctx, order.ID)
}

func saveTaxes(ctx context.Context, orderID int64, itemID *int64, taxes []tax.Tax) error {
	for _, t := range taxes {
		err := model.Create(ctx, &models.TaxLine{
			OrderID: orderID, OrderItemID: itemID, Name: t.Name, Jurisdiction: t.Jurisdiction, RatePPM: t.RatePPM, Amount: t.Amount,
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func useDiscount(ctx context.Context, order models.Order, quote Quote) error {
	if quote.discount == nil {
		return nil
	}

	used, err := model.Query[models.Discount]().WhereEq("id", quote.discount.ID).WhereEq("active", true).
		WhereRaw("(usage_limit is null or used_count < usage_limit)").Increment(ctx, "used_count", 1)
	if err != nil {
		return err
	}

	if used == 0 {
		return &Problem{"discount_code", "This discount code has been used up."}
	}

	if _, err := model.Query[models.DiscountCode]().WhereEq("code", quote.DiscountCode).Increment(ctx, "used_count", 1); err != nil {
		return err
	}

	return model.Create(ctx, &models.OrderDiscount{
		OrderID: order.ID, DiscountID: &quote.discount.ID, Code: quote.DiscountCode, Title: quote.discount.Title, Amount: quote.DiscountTotal,
	})
}

func startPayment(ctx context.Context, order models.Order, items []models.OrderItem) (string, error) {
	due, err := pendingPayment(ctx, order.ID)
	if err != nil {
		return "", err
	}

	if due == nil {
		return "", errReplaced
	}

	provider, _ := module.From(ctx).Payment(due.Provider)
	orderURL := OrderURL(ctx, order)

	key, expires := "order-"+order.Token, order.ExpiresAt
	if order.Owed() && order.Status == models.OrderOpen {
		// It can be tried as often as it takes...
		key += "-" + strconv.FormatInt(due.ID, 10)
		expires = new(date.Now(ctx).Add(paymentWindow))
	}

	req := payment.Request{
		Key:       key,
		Reference: order.Number,
		Email:     order.Email,
		Currency:  order.Currency,
		Amount:    due.Amount,
		ExpiresAt: *expires,
		ReturnURL: orderURL,
		CancelURL: orderURL + "?canceled=1",
		KeepCard:  slices.ContainsFunc(items, func(i models.OrderItem) bool { return i.Plan != nil }),
	}

	if order.ShippingAddress != nil && slices.ContainsFunc(items, func(i models.OrderItem) bool { return i.RequiresShipping }) {
		req.ShipTo = &order.ShippingAddress.V
	}

	for _, item := range items {
		amount := item.Total
		if !order.TaxesIncluded {
			amount -= item.Tax
		}

		if amount > 0 {
			req.Items = append(req.Items, payment.Item{Name: fmt.Sprintf("%s × %d", item.Title, item.Quantity), Amount: amount})
		}
	}
	if order.ShippingTotal > 0 {
		req.Items = append(req.Items, payment.Item{Name: "Delivery: " + order.ShippingMethod, Amount: order.ShippingTotal})
	}
	if order.TaxTotal > 0 && !order.TaxesIncluded {
		req.Items = append(req.Items, payment.Item{Name: "Tax", Amount: order.TaxTotal})
	}

	// Providers want lines that add up to what is left to pay...
	if due.Amount != order.Total {
		req.Items = []payment.Item{{Name: "Order " + order.Number + " after store credit", Amount: due.Amount}}
	}

	session, err := provider.Start(ctx, req)
	if err != nil {
		slog.ErrorContext(ctx, "a payment could not be started", "order", order.Number, "provider", due.Provider, "error", err)

		if err := cancel(ctx, order.ID, models.PaymentVoided); err != nil {
			return "", err
		}
		if err := dropPayment(ctx, *due); err != nil {
			return "", err
		}

		return "", &Problem{"provider", "We couldn't reach the payment service. You haven't been charged. Please try again."}
	}

	saved, err := model.Query[models.Payment]().WhereEq("id", due.ID).WhereEq("status", payment.Pending).
		Update(ctx, db.Values{"ref": session.Ref, "url": session.URL})
	if err != nil {
		return "", err
	}

	if saved == 0 {
		// Another tab canceled this order while the payment was being set up...
		if _, err := provider.Cancel(ctx, session.Ref); err != nil {
			return "", err
		}

		return "", errReplaced
	}

	return session.URL, nil
}

var errReplaced = &Problem{"cart", "This cart was checked out again in another window. Continue there, or try again."}

// pendingPayment returns the payment that an order is waiting for, or nil.
func pendingPayment(ctx context.Context, orderID int64) (*models.Payment, error) {
	found, err := model.Query[models.Payment]().WhereEq("order_id", orderID).WhereEq("status", payment.Pending).OrderByDesc("id").First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &found, err
}

// PaymentURL is where a shopper can still pay for an order, or empty.
func PaymentURL(ctx context.Context, order models.Order) (string, error) {
	if order.Status != models.OrderPending {
		return "", nil
	}

	due, err := pendingPayment(ctx, order.ID)
	if err != nil || due == nil {
		return "", err
	}

	return due.URL, nil
}

// Settle asks the payment provider what became of an order's payment and
// records the answer. Webhooks and shoppers coming back only trigger it, so
// neither can say that an order was paid.
func Settle(ctx context.Context, order models.Order) (models.Order, error) {
	due, err := pendingPayment(ctx, order.ID)
	if err != nil || due == nil || due.Ref == "" {
		return order, err
	}

	provider, ok := module.From(ctx).Payment(due.Provider)
	if !ok {
		return order, nil
	}

	paid, err := provider.Lookup(ctx, due.Ref)
	if err != nil {
		return order, err
	}

	return record(ctx, *due, paid, models.PaymentVoided)
}

// SettleRef settles the order that a payment belongs to, if there is one.
func SettleRef(ctx context.Context, provider, ref string) error {
	order, err := model.Query[models.Order]().HasWhere("payments", func(q *model.Builder[models.Payment]) *model.Builder[models.Payment] {
		return q.WhereEq("provider", provider).WhereEq("ref", ref)
	}).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	_, err = Settle(ctx, order)

	return err
}

// CancelPending stops an order from being paid and gives its stock back,
// unless it turns out that the shopper paid first.
func CancelPending(ctx context.Context, order models.Order) (models.Order, error) {
	return endPending(ctx, order, models.PaymentVoided)
}

func endPending(ctx context.Context, order models.Order, outcome string) (models.Order, error) {
	if order.Status != models.OrderPending {
		return order, nil
	}

	due, err := pendingPayment(ctx, order.ID)
	if err != nil {
		return order, err
	}

	if due != nil && due.Card != "" {
		return order, &Problem{"cart", "The card for order " + order.Number + " is being charged, so it can't be canceled right now. Try again in a few minutes."}
	}

	if due == nil || due.Ref == "" {
		if err := cancel(ctx, order.ID, outcome); err != nil {
			return order, err
		}

		return model.Find[models.Order](ctx, order.ID)
	}

	return cancelPayment(ctx, order, *due, outcome)
}

func cancelPayment(ctx context.Context, order models.Order, due models.Payment, outcome string) (models.Order, error) {
	provider, ok := module.From(ctx).Payment(due.Provider)
	if !ok {
		return order, fmt.Errorf("the module that took the payment for order %s isn't installed", order.Number)
	}

	ended, err := provider.Cancel(ctx, due.Ref)
	if err != nil {
		return order, err
	}

	if ended.Status == payment.Pending {
		return order, &Problem{"cart", "The payment for order " + order.Number + " is still being processed, so it can't be canceled yet. Try again later."}
	}

	return record(ctx, due, ended, outcome)
}

// ExpireOverdue cancels orders whose shoppers never paid.
func ExpireOverdue(ctx context.Context) error {
	overdue, err := model.Query[models.Order]().
		WhereEq("status", models.OrderPending).WhereLe("expires_at", date.Now(ctx)).
		OrderBy("expires_at").Limit(100).Get(ctx)
	if err != nil {
		return err
	}

	var failures []error
	for _, order := range overdue {
		if _, err := endPending(ctx, order, models.PaymentExpired); err != nil {
			failures = append(failures, fmt.Errorf("order %s: %w", order.Number, err))
		}
	}

	return errors.Join(failures...)
}

// record writes down what became of a payment. The outcome is the payment
// status of an order that ends because nobody paid.
func record(ctx context.Context, due models.Payment, result payment.Payment, outcome string) (models.Order, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.Order, error) {
		order, err := model.Query[models.Order]().LockForUpdate().Find(ctx, due.OrderID)
		if err != nil {
			return order, err
		}

		switch {
		case result.Status == payment.Canceled && order.Status == models.OrderPending:
			err = cancelLocked(ctx, &order, outcome)

			return order, err
		case result.Status == payment.Canceled:
			// An order that is owed can still be paid in another way...
			return order, dropPayment(ctx, due)
		case result.Status != payment.Paid || order.Collected():
			return order, nil
		case result.Amount != due.Amount || result.Currency != order.Currency:
			err = model.Update(ctx, &order, db.Values{
				"attention": "The payment is " + money.Format(result.Amount, result.Currency) + ", but it should be " +
					money.Format(due.Amount, order.Currency) + ". Check it at the payment provider.",
				"expires_at": nil,
			})

			return order, err
		}

		if err := model.Update(ctx, &due, db.Values{"status": payment.Paid, "paid_at": date.Now(ctx)}); err != nil {
			return order, err
		}

		if order.Status == models.OrderCanceled {
			err = model.Update(ctx, &order, db.Values{
				"payment_status": models.PaymentPaid, "paid_at": date.Now(ctx),
				"attention": "This order was paid after it was canceled. Refund it.",
			})

			return order, err
		}

		err = markPaid(ctx, &order)

		return order, err
	})
}

func markPaid(ctx context.Context, order *models.Order) error {
	values := db.Values{"status": models.OrderOpen, "payment_status": models.PaymentPaid, "paid_at": date.Now(ctx), "expires_at": nil}

	if order.TaxEstimated && order.Total > 0 {
		values["attention"] = "Your tax service didn't answer when this order was placed, so the tax comes from the rates under Settings. " +
			"Check it, and add the order to your tax reports yourself."
	}

	err := model.Update(ctx, order, values)
	if err != nil {
		return err
	}

	if err := orders.Deliver(ctx, order); err != nil {
		return err
	}

	if order.DueAt != nil {
		if err := orders.Refresh(ctx, order); err != nil {
			return err
		}
	}

	return outbox.Publish(ctx, outbox.OrderPaid, orders.Event(*order))
}

func cancel(ctx context.Context, orderID int64, outcome string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		order, err := model.Query[models.Order]().LockForUpdate().Find(ctx, orderID)
		if err != nil || order.Status != models.OrderPending {
			return err
		}

		return cancelLocked(ctx, &order, outcome)
	})
}

func cancelLocked(ctx context.Context, order *models.Order, outcome string) error {
	_, err := model.Query[models.Payment]().WhereEq("order_id", order.ID).WhereEq("status", payment.Pending).
		Update(ctx, db.Values{"status": payment.Canceled})
	if err != nil {
		return err
	}

	if err := returnCredit(ctx, *order); err != nil {
		return err
	}

	return orders.End(ctx, order, outcome, nil)
}

// shelvesFor is the stock a cart can order: what is for sale, and what the
// cart's own unpaid order is holding.
func shelvesFor(ctx context.Context, cart models.Cart, variantIDs []int64) (*inventory.Shelves, error) {
	shelves, err := inventory.Look(ctx, variantIDs)
	if err != nil {
		return nil, err
	}

	held, err := db.Select[models.Allocation](ctx, `
		select a.* from allocations a
		join order_items i on i.id = a.order_item_id
		join orders o on o.id = i.order_id
		where o.cart_id = ? and o.status = 'pending'`, cart.ID)

	for _, a := range held {
		shelves.Put(inventory.Spot{VariantID: a.VariantID, LocationID: a.LocationID}, a.Quantity)
	}

	return shelves, err
}
