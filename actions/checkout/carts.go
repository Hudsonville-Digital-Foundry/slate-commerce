package checkout

import (
	"context"
	"crypto/rand"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	maxLines    = 100
	maxQuantity = 1000
	// Carts that nobody touches are deleted after this long.
	cartLifetime = 60 * 24 * time.Hour
)

// ErrOrdered is returned for a cart that has already become an order.
var ErrOrdered = &Problem{"cart", "This cart has already been ordered. Start a new one."}

func NewCart(ctx context.Context) (models.Cart, error) {
	cart := models.Cart{Token: rand.Text()}
	err := model.Create(ctx, &cart)

	return cart, err
}

// CompletedOrder returns the paid order that a cart became, or nil.
func CompletedOrder(ctx context.Context, cart models.Cart) (*models.Order, error) {
	order, err := openOrder(ctx, cart.ID)
	if err != nil || order == nil || !order.Collected() {
		return nil, err
	}

	return order, nil
}

// SetQuantity changes how many of a variant are in a cart. Zero removes it.
// With add, the quantity is added to what is already there.
func SetQuantity(ctx context.Context, cart models.Cart, variantID, quantity int64, add bool) error {
	return edit(ctx, cart, func(ctx context.Context) error {
		item, err := model.Query[models.CartItem]().WhereEq("cart_id", cart.ID).WhereEq("variant_id", variantID).First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}

		if add {
			quantity += item.Quantity
		}

		if quantity > maxQuantity {
			return &Problem{"quantity", "That's more than one order can hold."}
		}

		if quantity <= 0 {
			_, err := model.Query[models.CartItem]().WhereEq("cart_id", cart.ID).WhereEq("variant_id", variantID).Delete(ctx)

			return err
		}

		if item.ID == 0 {
			if err := checkAddable(ctx, cart, variantID); err != nil {
				return err
			}
		}

		item.CartID, item.VariantID, item.Quantity = cart.ID, variantID, quantity

		return models.Save(ctx, item.ID, &item)
	})
}

func checkAddable(ctx context.Context, cart models.Cart, variantID int64) error {
	forSale, err := model.Query[models.Variant]().WhereEq("id", variantID).
		WhereRelationEq("product", "status", models.ProductActive).Exists(ctx)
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

func SetDiscount(ctx context.Context, cart models.Cart, code string) error {
	return edit(ctx, cart, func(ctx context.Context) error {
		return model.Update(ctx, &cart, db.Values{"discount_code": NormalizeCode(code)})
	})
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
		and not exists (select 1 from orders o where o.cart_id = c.id and o.payment_status = 'pending')`,
		date.Now(ctx).Add(-cartLifetime))

	return err
}
