package storefront

import (
	"context"
	"errors"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/accounts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/forms"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type cartResource struct {
	Token string `json:"token"`
	checkout.Quote
	CheckoutURL string `json:"checkout_url"`
	// Completed is true once the cart has been ordered and paid. Start a new
	// cart then.
	Completed bool `json:"completed"`
}

func StoreCart(r *web.Request) *web.Response {
	var customerID *int64

	// A session that has ended is no reason to refuse a cart...
	customer, err := accounts.Authenticate(r, r.BearerToken())
	if err == nil {
		customerID = &customer.ID
	} else if !errors.Is(err, accounts.ErrSignedOut) {
		return web.Fail(err)
	}

	cart, err := checkout.NewCart(r, customerID)
	if err != nil {
		return web.Fail(err)
	}

	found, err := describeCart(r, cart, checkout.Destination{})
	if err != nil {
		return web.Fail(err)
	}

	return web.Created(found)
}

func ShowCart(r *web.Request) *web.Response {
	return withCart(r, func(models.Cart) error { return nil })
}

type itemForm struct {
	VariantID int64 `json:"variant_id"`
	Quantity  int64 `json:"quantity"`
	// Properties belong to the line, so the same variant with other properties
	// is another line.
	Properties models.Properties `json:"properties"`
	// PlanID is how the shopper subscribes, or null to buy it once. It belongs to
	// the line too.
	PlanID *int64 `json:"plan_id"`
}

func (f *itemForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.VariantID, rule.Required),
		rule.Field(&f.Quantity, rule.Between(int64(0), int64(10_000))),
	)
}

func AddItem(r *web.Request) *web.Response    { return changeItem(r, true) }
func UpdateItem(r *web.Request) *web.Response { return changeItem(r, false) }

func changeItem(r *web.Request, add bool) *web.Response {
	form, err := r.Validate[itemForm]()
	if err != nil {
		return web.Fail(err)
	}

	return withCart(r, func(cart models.Cart) error {
		choice := checkout.Choice{VariantID: form.VariantID, Properties: form.Properties, PlanID: form.PlanID}

		return checkout.SetQuantity(r, cart, choice, form.Quantity, add)
	})
}

type contactForm struct {
	Email            string `json:"email"`
	AcceptsMarketing bool   `json:"accepts_marketing"`
}

func (f *contactForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)))
}

func UpdateContact(r *web.Request) *web.Response {
	form, err := r.Validate[contactForm]()
	if err != nil {
		return web.Fail(err)
	}

	return withCart(r, func(cart models.Cart) error {
		return checkout.SetContact(r, cart, form.Email, form.AcceptsMarketing)
	})
}

type discountForm struct {
	Code string `json:"code"`
}

func (f *discountForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Max(100)))
}

func UpdateDiscount(r *web.Request) *web.Response {
	form, err := r.Validate[discountForm]()
	if err != nil {
		return web.Fail(err)
	}

	return withCart(r, func(cart models.Cart) error { return checkout.SetDiscount(r, cart, form.Code) })
}

// UpdateCustomer gives a cart to whoever is signed in, so that the checkout
// knows them.
func UpdateCustomer(r *web.Request) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		return withCart(r, func(cart models.Cart) error { return checkout.SetCustomer(r, cart, &customer.ID) })
	})
}

func DestroyCustomer(r *web.Request) *web.Response {
	return withCart(r, func(cart models.Cart) error { return checkout.SetCustomer(r, cart, nil) })
}

// Quote prices a cart for an address without saving anything.
func Quote(r *web.Request) *web.Response {
	to, err := r.JSON[checkout.Destination]()
	if err != nil {
		return web.Fail(err)
	}

	to.Address = forms.Address{Address: to.Address}.Tidy()

	cart, err := findCart(r)
	if err != nil {
		return web.Fail(err)
	}

	quote, err := checkout.Price(r, cart, to)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(quote)
}

func findCart(r *web.Request) (models.Cart, error) {
	return model.Query[models.Cart]().WhereEq("store_id", store.From(r).ID).FromRouteBy(r, "cart", "token")
}

func withCart(r *web.Request, change func(cart models.Cart) error) *web.Response {
	cart, err := findCart(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := change(cart); err != nil {
		return problems.Fail(err)
	}

	if cart, err = model.Fresh(r, &cart); err != nil {
		return web.Fail(err)
	}

	found, err := describeCart(r, cart, checkout.Destination{})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(found)
}

func describeCart(ctx context.Context, cart models.Cart, to checkout.Destination) (cartResource, error) {
	quote, err := checkout.Price(ctx, cart, to)
	if err != nil {
		return cartResource{}, err
	}

	order, err := checkout.CompletedOrder(ctx, cart)

	return cartResource{
		Token:       cart.Token,
		Quote:       quote,
		CheckoutURL: store.From(ctx).URL + "/checkout/" + cart.Token,
		Completed:   order != nil,
	}, err
}
