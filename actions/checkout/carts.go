package checkout

import (
	"context"
	"crypto/rand"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/plans"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	maxLines = 100
	// MaxQuantity is how many of one variant a cart can hold. Shops buy by the
	// case, so this is more than people need for themselves.
	MaxQuantity = 10_000

	maxProperties    = 20
	maxPropertyName  = 100
	maxPropertyValue = 1000
	// Carts that nobody touches are deleted after this long.
	cartLifetime = 60 * 24 * time.Hour
)

// ErrOrdered is returned for a cart that has already become an order.
var ErrOrdered = &Problem{"cart", "This cart has already been ordered. Start a new one."}

// NewCart starts a cart. The customer is nil unless the shopper is signed in.
func NewCart(ctx context.Context, customerID *int64) (models.Cart, error) {
	cart := models.Cart{StoreID: store.From(ctx).ID, Token: rand.Text(), CustomerID: customerID}
	err := model.Create(ctx, &cart)

	return cart, err
}

// CompletedOrder returns the order that a cart became, or nil.
func CompletedOrder(ctx context.Context, cart models.Cart) (*models.Order, error) {
	order, err := openOrder(ctx, cart.ID)
	if err != nil || order == nil || !order.Collected() && !order.Owed() {
		return nil, err
	}

	return order, nil
}

// Choice is what tells the lines of a cart apart: a variant, what the shopper
// asked for on it, such as a name to engrave, and how often they want it.
type Choice struct {
	VariantID  int64
	Properties models.Properties
	// PlanID is nil for something that the shopper buys once.
	PlanID *int64
}

// SetQuantity changes how many of a choice are in a cart. Zero removes it.
// With add, the quantity is added to what is already there.
func SetQuantity(ctx context.Context, cart models.Cart, choice Choice, quantity int64, add bool) error {
	properties, err := checkProperties(choice.Properties)
	if err != nil {
		return err
	}

	return edit(ctx, cart, func(ctx context.Context) error {
		items, err := model.Query[models.CartItem]().WhereEq("cart_id", cart.ID).WhereEq("variant_id", choice.VariantID).Get(ctx)
		if err != nil {
			return err
		}

		var item models.CartItem
		if at := slices.IndexFunc(items, func(i models.CartItem) bool {
			return slices.Equal(i.Properties.V, properties) && samePlan(i.SubscriptionPlanID, choice.PlanID)
		}); at >= 0 {
			item = items[at]
		}

		if add {
			quantity += item.Quantity
		}

		if quantity > MaxQuantity {
			return &Problem{"quantity", "That's more than one order can hold."}
		}

		if quantity <= 0 {
			_, err := model.Query[models.CartItem]().WhereEq("id", item.ID).Delete(ctx)

			return err
		}

		if item.ID == 0 {
			if err := checkAddable(ctx, cart, choice.VariantID); err != nil {
				return err
			}
			if err := checkPlan(ctx, choice); err != nil {
				return err
			}
		}

		item.CartID, item.VariantID, item.Quantity, item.Properties = cart.ID, choice.VariantID, quantity, db.NewJSON(properties)
		item.SubscriptionPlanID = choice.PlanID

		return models.Save(ctx, item.ID, &item)
	})
}

func checkProperties(given models.Properties) (models.Properties, error) {
	properties := models.Properties{}

	for _, p := range given {
		p.Name, p.Value = strings.TrimSpace(p.Name), strings.TrimSpace(p.Value)
		if p.Value == "" {
			continue
		}

		switch {
		case strings.ContainsRune(p.Name+p.Value, 0):
			return nil, &Problem{"properties", "Text can't have empty characters in it."}
		case p.Name == "" || utf8.RuneCountInString(p.Name) > maxPropertyName:
			return nil, &Problem{"properties", "Give each property a name of up to 100 characters."}
		case utf8.RuneCountInString(p.Value) > maxPropertyValue:
			return nil, &Problem{"properties", p.Name + " can have up to 1,000 characters."}
		}

		properties = append(properties, p)
	}

	if len(properties) > maxProperties {
		return nil, &Problem{"properties", "A line can have up to 20 properties."}
	}

	return properties, nil
}

func checkAddable(ctx context.Context, cart models.Cart, variantID int64) error {
	forSale, err := models.OnSale(cart.StoreID).
		WhereRaw("id = (select product_id from variants where id = ? and deleted_at is null)", variantID).Exists(ctx)
	if err != nil {
		return err
	}

	if !forSale {
		return &Problem{"variant_id", "This product isn't for sale."}
	}

	lines, err := model.Query[models.CartItem]().WhereEq("cart_id", cart.ID).Count(ctx)
	if err == nil && lines >= maxLines {
		return &Problem{"variant_id", "This cart is full."}
	}

	return err
}

func samePlan(a, b *int64) bool { return a == b || a != nil && b != nil && *a == *b }

func checkPlan(ctx context.Context, choice Choice) error {
	variant, err := model.Query[models.Variant]().With("product").Find(ctx, choice.VariantID)
	if err != nil {
		return err
	}

	offers, err := plans.For(ctx, []int64{variant.ProductID})

	switch {
	case err != nil:
		return err
	case choice.PlanID == nil && offers.Only(*variant.Product):
		return &Problem{"plan_id", "This only comes as a subscription. Choose how often you want it."}
	case choice.PlanID != nil && offers.Find(variant.ProductID, *choice.PlanID) == nil:
		return &Problem{"plan_id", "You can't subscribe to this product that way."}
	}

	return nil
}

func SetDiscount(ctx context.Context, cart models.Cart, code string) error {
	return edit(ctx, cart, func(ctx context.Context) error {
		return model.Update(ctx, &cart, db.Values{"discount_code": NormalizeCode(code)})
	})
}

// SetCustomer says which signed-in customer a cart belongs to, or nobody.
func SetCustomer(ctx context.Context, cart models.Cart, customerID *int64) error {
	return edit(ctx, cart, func(ctx context.Context) error {
		return model.Update(ctx, &cart, db.Values{"customer_id": customerID})
	})
}

// SetContact remembers who is checking out, so that they can be reminded of
// what they left behind.
func SetContact(ctx context.Context, cart models.Cart, email string, acceptsMarketing bool) error {
	return edit(ctx, cart, func(ctx context.Context) error {
		return model.Update(ctx, &cart, db.Values{"email": NormalizeEmail(email), "accepts_marketing": acceptsMarketing})
	})
}

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func edit(ctx context.Context, cart models.Cart, change func(ctx context.Context) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.Cart]().LockForUpdate().Find(ctx, cart.ID); err != nil {
			return err
		}

		if order, err := CompletedOrder(ctx, cart); err != nil || order != nil {
			if err != nil {
				return err
			}

			return ErrOrdered
		}

		if err := change(ctx); err != nil {
			return err
		}

		_, err := model.Query[models.Cart]().WhereEq("id", cart.ID).Update(ctx, db.Values{"updated_at": date.Now(ctx)})

		return err
	})
}

// PruneCarts deletes carts that were left behind.
func PruneCarts(ctx context.Context) error {
	_, err := db.Exec(ctx, `
		delete from carts c where c.updated_at < ?
		and not exists (select 1 from orders o where o.cart_id = c.id and o.status = 'pending')`,
		date.Now(ctx).Add(-cartLifetime))

	return err
}
