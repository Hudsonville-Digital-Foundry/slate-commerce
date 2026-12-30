package storefront

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/accounts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/subscriptions"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/forms"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
)

type account struct {
	Email            string                   `json:"email"`
	FirstName        string                   `json:"first_name"`
	LastName         string                   `json:"last_name"`
	Phone            string                   `json:"phone"`
	AcceptsMarketing bool                     `json:"accepts_marketing"`
	StoreCredit      int64                    `json:"store_credit"`
	Currency         string                   `json:"currency"`
	Addresses        []models.CustomerAddress `json:"addresses"`
	// Company is the business account that the customer buys for, or null.
	Company *company `json:"company"`
}

type company struct {
	Name string `json:"name"`
	// OwnPrices says that the prices of this account may differ from everyone's.
	OwnPrices    bool  `json:"own_prices"`
	MinimumOrder int64 `json:"minimum_order"`
	TaxExempt    bool  `json:"tax_exempt"`
}

func describeAccount(r *web.Request, c models.Customer) (account, error) {
	addresses, err := accounts.Addresses(r, c.ID)
	if err != nil {
		return account{}, err
	}

	subscribed, err := accounts.Subscribed(r, c)
	described := account{
		FirstName: c.FirstName, LastName: c.LastName, Phone: c.Phone, AcceptsMarketing: subscribed,
		StoreCredit: max(c.StoreCredit, 0), Currency: store.From(r).Currency,
		Addresses: append([]models.CustomerAddress{}, addresses...),
	}
	if c.Email != nil {
		described.Email = *c.Email
	}
	if err != nil {
		return described, err
	}

	terms, err := pricing.For(r, &c.ID, nil)
	if terms.Company != nil {
		described.Company = &company{terms.Company.Name, terms.Own(), terms.MinimumOrder(), terms.TaxExempt()}
	}

	return described, err
}

// signedIn passes on the customer whose session the request has. What it
// answers is about one person, so nothing may keep a copy.
func signedIn(r *web.Request, answer func(customer models.Customer) *web.Response) *web.Response {
	customer, err := accounts.Authenticate(r, r.BearerToken())
	if errors.Is(err, accounts.ErrSignedOut) {
		return web.Abortf(http.StatusUnauthorized, "Sign in first.")
	}
	if err != nil {
		return web.Fail(err)
	}

	return private(answer(customer))
}

func private(res *web.Response) *web.Response {
	return res.WithHeader("Cache-Control", "private, no-store")
}

type signInForm struct {
	Email string `json:"email" transform:"lowercase"`
	// ByText asks for the code by text. It is emailed after all when that can't be.
	ByText bool `json:"by_text"`
}

func (f *signInForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)))
}

// StoreSignIn sends a code. It answers the same for everyone, so it doesn't
// tell who is a customer, or whether they get codes by text.
func StoreSignIn(r *web.Request) *web.Response {
	f, err := r.Validate[signInForm]()
	if err != nil {
		return web.Fail(err)
	}

	email := strings.TrimSpace(f.Email)

	// Nobody can fill someone else's mailbox, or keep guessing codes...
	if _, err := rate.Attempt(r, "sign-in:"+email, rate.PerHour(6)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "We've sent several codes to this address. Use the last one, or try again later."))
		}

		return web.Fail(err)
	}

	token, code, err := accounts.StartSignIn(r, email)
	if err != nil {
		return web.Fail(err)
	}

	number, err := texts.UpdatesNumber(r)
	if err != nil {
		return web.Fail(err)
	}

	answer := private(web.Created(map[string]any{
		"token": token, "expires_at": date.Now(r).Add(accounts.CodeLifetime), "can_text": number != "",
	}))

	if f.ByText && number != "" {
		phone, err := accounts.CodePhone(r, email)
		if err != nil {
			return web.Fail(err)
		}

		if phone != "" {
			if err := texts.TextCode(r, phone, code, accounts.CodeLifetime); err == nil {
				return answer
			} else if _, ok := errors.AsType[*texts.Problem](err); !ok {
				r.Report(err)
			}
		}
	}

	message := mails.NewSignIn(store.From(r), code, int(accounts.CodeLifetime/time.Minute))
	if err := mail.To(mail.Addr(email)).Send(r, message); err != nil {
		r.Report(err)

		return web.Abortf(http.StatusServiceUnavailable, "We couldn't send the email. Try again in a moment.")
	}

	return answer
}

type sessionForm struct {
	Token string `json:"token"`
	Code  string `json:"code"`
}

func (f *sessionForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Token, rule.Required, rule.Max(100)), rule.Field(&f.Code, rule.Required, rule.Max(20)))
}

func StoreSession(r *web.Request) *web.Response {
	f, err := r.Validate[sessionForm]()
	if err != nil {
		return web.Fail(err)
	}

	secret, customer, err := accounts.FinishSignIn(r, f.Token, f.Code)
	if err != nil {
		return problems.Fail(err)
	}

	described, err := describeAccount(r, customer)
	if err != nil {
		return web.Fail(err)
	}

	return private(web.Created(map[string]any{"token": secret, "account": described}))
}

func DestroySession(r *web.Request) *web.Response {
	if err := accounts.SignOut(r, r.BearerToken()); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func ShowAccount(r *web.Request) *web.Response {
	return changeAccount(r, func(*models.Customer) error { return nil })
}

// changeAccount answers with the account as it is after a change.
func changeAccount(r *web.Request, change func(customer *models.Customer) error) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		if err := change(&customer); err != nil {
			return problems.Fail(err)
		}

		described, err := describeAccount(r, customer)
		if err != nil {
			return web.Fail(err)
		}

		return web.JSON(described)
	})
}

type profileForm struct {
	FirstName        string `json:"first_name"`
	LastName         string `json:"last_name"`
	Phone            string `json:"phone"`
	AcceptsMarketing bool   `json:"accepts_marketing"`
}

func (f *profileForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.FirstName, rule.Max(100)), rule.Field(&f.LastName, rule.Max(100)), rule.Field(&f.Phone, rule.Max(30)),
	)
}

func UpdateAccount(r *web.Request) *web.Response {
	return changeAccount(r, func(customer *models.Customer) error {
		f, err := r.Validate[profileForm]()
		if err != nil {
			return err
		}

		return accounts.Update(r, customer, accounts.Profile{
			FirstName: f.FirstName, LastName: f.LastName, Phone: f.Phone, AcceptsMarketing: f.AcceptsMarketing,
		})
	})
}

type addressForm struct {
	forms.Address
	IsDefault bool `json:"is_default"`
}

func StoreAddress(r *web.Request) *web.Response {
	return saveAddress(r, func() (int64, error) { return 0, nil })
}

func UpdateAddress(r *web.Request) *web.Response {
	return saveAddress(r, func() (int64, error) { return addressID(r) })
}

func saveAddress(r *web.Request, which func() (int64, error)) *web.Response {
	return changeAccount(r, func(customer *models.Customer) error {
		id, err := which()
		if err != nil {
			return err
		}

		f, err := r.Validate[addressForm]()
		if err != nil {
			return err
		}

		return accounts.SaveAddress(r, customer.ID, id, f.Tidy(), f.IsDefault)
	})
}

func DestroyAddress(r *web.Request) *web.Response {
	return changeAccount(r, func(customer *models.Customer) error {
		id, err := addressID(r)
		if err != nil {
			return err
		}

		return accounts.DeleteAddress(r, customer.ID, id)
	})
}

// addressID finds the address without looking at whose it is. The actions do.
func addressID(r *web.Request) (int64, error) {
	address, err := model.Query[models.CustomerAddress]().FromRouteBy(r, "address", "id")

	return address.ID, err
}

type orderSummary struct {
	Number            string    `json:"number"`
	PlacedAt          time.Time `json:"placed_at"`
	Status            string    `json:"status"`
	PaymentStatus     string    `json:"payment_status"`
	FulfillmentStatus string    `json:"fulfillment_status"`
	Currency          string    `json:"currency"`
	Total             int64     `json:"total"`
	RefundedTotal     int64     `json:"refunded_total"`
	PONumber          string    `json:"po_number"`
	// DueAt is nil when there is nothing left to pay.
	DueAt *time.Time      `json:"due_at"`
	Items []itemOfAnOrder `json:"items"`
	// Parcels are on their way, or there already.
	Parcels []parcel `json:"parcels"`
	// URL is the page with everything about the order.
	URL string `json:"url"`
}

type parcel struct {
	Company string `json:"company"`
	Number  string `json:"number"`
	// URL is where the carrier says how far it is, or empty.
	URL    string    `json:"url"`
	SentAt time.Time `json:"sent_at"`
}

type itemOfAnOrder struct {
	ProductID    *int64 `json:"product_id"`
	Title        string `json:"title"`
	VariantTitle string `json:"variant_title"`
	Quantity     int64  `json:"quantity"`
	Total        int64  `json:"total"`
}

// IndexOrders lists what a customer ordered from this store. It leaves out
// orders that nobody paid for in Slate's own checkout.
func IndexOrders(r *web.Request) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		found, err := model.Query[models.Order]().With("items", "fulfillments").WhereEq("customer_id", customer.ID).WhereEq("store_id", store.From(r).ID).
			WhereRaw("(source <> ? or paid_at is not null or due_at is not null)", models.SourceOnline).
			OrderByDesc("placed_at").OrderByDesc("id").Paginate(r, r.Page(20))
		if err != nil {
			return web.Fail(err)
		}

		orders := []orderSummary{}
		for _, o := range found.Items() {
			summary := orderSummary{
				Number: o.Number, PlacedAt: o.PlacedAt, Status: o.Status, PaymentStatus: o.PaymentStatus, FulfillmentStatus: o.FulfillmentStatus,
				Currency: o.Currency, Total: o.Total, RefundedTotal: o.RefundedTotal, PONumber: o.PONumber, Items: []itemOfAnOrder{}, Parcels: []parcel{}, URL: checkout.OrderURL(r, o),
			}
			if o.Owed() {
				summary.DueAt = o.DueAt
			}
			for _, i := range o.Items {
				summary.Items = append(summary.Items, itemOfAnOrder{i.ProductID, i.Title, i.VariantTitle, i.Quantity, i.Total})
			}
			for _, f := range o.Fulfillments {
				if f.Status != models.FulfillmentCanceled {
					summary.Parcels = append(summary.Parcels, parcel{f.TrackingCompany, f.TrackingNumber, f.TrackingURL, f.CreatedAt})
				}
			}

			orders = append(orders, summary)
		}

		return web.JSON(page[orderSummary]{orders, metaOf(found)})
	})
}

type subscriptionSummary struct {
	Status string `json:"status"`
	// Every says how often an order follows, such as every 2 weeks.
	Every    string    `json:"every"`
	Currency string    `json:"currency"`
	Subtotal int64     `json:"subtotal"`
	NextAt   time.Time `json:"next_at"`
	// NeedsCard says that the card was declined, so the customer should give
	// another one.
	NeedsCard bool                 `json:"needs_card"`
	Items     []subscriptions.Line `json:"items"`
	// URL is the page where the customer changes or cancels it.
	URL string `json:"url"`
}

// IndexSubscriptions lists what a customer gets again and again. The canceled
// ones come last.
func IndexSubscriptions(r *web.Request) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		found, err := model.Query[models.Subscription]().With("items.variant.product").
			WhereEq("customer_id", customer.ID).WhereEq("store_id", store.From(r).ID).
			OrderByRaw("status = 'canceled'").OrderByDesc("id").Paginate(r, r.Page(20))
		if err != nil {
			return web.Fail(err)
		}

		summaries := []subscriptionSummary{}
		for _, s := range found.Items() {
			summaries = append(summaries, subscriptionSummary{
				Status: s.Status, Every: s.Interval().String(), Currency: s.Currency, Subtotal: s.Subtotal(), NextAt: s.NextAt,
				NeedsCard: s.Trouble == models.TroubleCard && s.Status != models.SubscriptionCanceled,
				Items:     subscriptions.Lines(s), URL: subscriptions.URL(r, s),
			})
		}

		return web.JSON(page[subscriptionSummary]{summaries, metaOf(found)})
	})
}
