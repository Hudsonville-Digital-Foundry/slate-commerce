package parts

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Order is what the store buys from a supplier.
type Order struct {
	// Key makes repeating an order safe. A random one is used when it is empty.
	Key        string
	SupplierID *int64
	LocationID int64
	Note       string
	Items      []OrderItem
	UserID     *int64
}

type OrderItem struct {
	VariantID int64 `json:"variant_id"`
	Quantity  int64 `json:"quantity"`
	Cost      int64 `json:"cost"`
}

const mostItems = 500

func checkOrder(ctx context.Context, o Order) error {
	if err := checkSupplier(ctx, o.SupplierID); err != nil {
		return err
	}

	if known, err := models.Kept[models.Location]().WhereEq("id", o.LocationID).Exists(ctx); err != nil {
		return err
	} else if !known {
		return &Problem{"location_id", "Choose where the parts go."}
	}

	if len(o.Items) == 0 || len(o.Items) > mostItems {
		return &Problem{"items", "Choose between 1 and 500 parts."}
	}

	seen := map[int64]bool{}
	for i, item := range o.Items {
		field := "items." + strconv.Itoa(i)

		switch {
		case seen[item.VariantID]:
			return &Problem{field + ".variant_id", "This part is on the order twice."}
		case item.Quantity < 1 || item.Quantity > mostUnits:
			return &Problem{field + ".quantity", "Enter how many you ordered."}
		case item.Cost < 0 || item.Cost > mostMoney:
			return &Problem{field + ".cost", "Check the cost."}
		}
		seen[item.VariantID] = true

		if known, err := models.Kept[models.Variant]().WhereEq("id", item.VariantID).Exists(ctx); err != nil {
			return err
		} else if !known {
			return &Problem{field + ".variant_id", "Choose this part again."}
		}

		if err := refuseBundle(ctx, item.VariantID, field+".variant_id"); err != nil {
			return err
		}
	}

	return nil
}

// Place writes an order down. Staff order it at the supplier themselves.
func Place(ctx context.Context, o Order) (models.PartOrder, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.PartOrder, error) {
		o.Key = cmp.Or(o.Key, rand.Text())

		// Two requests with the same key wait for each other...
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended('part-order:' || ?, 0))", o.Key); err != nil {
			return models.PartOrder{}, err
		}

		if again, err := model.Query[models.PartOrder]().WhereEq("key", o.Key).First(ctx); !db.IsNotFound(err) {
			return again, err
		}

		if err := checkOrder(ctx, o); err != nil {
			return models.PartOrder{}, err
		}

		number, err := db.SelectOne[int64](ctx, "select nextval('part_order_numbers')")
		if err != nil {
			return models.PartOrder{}, err
		}

		order := models.PartOrder{
			Key: o.Key, Number: "P" + strconv.FormatInt(number, 10), SupplierID: o.SupplierID, LocationID: o.LocationID, UserID: o.UserID,
			Status: models.PartsOrdered, Note: strings.TrimSpace(o.Note),
		}
		if err := model.Create(ctx, &order); err != nil {
			return order, err
		}

		for _, item := range o.Items {
			err := model.Create(ctx, &models.PartOrderItem{PartOrderID: order.ID, VariantID: item.VariantID, Quantity: item.Quantity, Cost: item.Cost})
			if err != nil {
				return order, err
			}

			// Whatever the store orders for repairs is a part from now on...
			_, err = db.Exec(ctx, `
				insert into parts (variant_id, supplier_id, cost, created_at, updated_at) values (?, ?, ?, now(), now())
				on conflict (variant_id) do update set supplier_id = coalesce(parts.supplier_id, excluded.supplier_id)`,
				item.VariantID, o.SupplierID, item.Cost)
			if err != nil {
				return order, err
			}
		}

		return order, nil
	})
}

// Receive puts what arrived on the shelf, by the id of the order's items. With
// the same key again, it does nothing.
func Receive(ctx context.Context, id int64, key string, arrived map[int64]int64, userID *int64) error {
	key = cmp.Or(key, rand.Text())

	return db.Transaction(ctx, func(ctx context.Context) error {
		order, err := lockOrder(ctx, id)
		if err != nil {
			return err
		}

		var movements []inventory.Movement
		done := true
		for _, item := range order.Items {
			units := arrived[item.ID]
			if units < 0 || units > mostUnits {
				return &Problem{"items", "Enter how many arrived."}
			}

			if units > 0 {
				m := inventory.Movement{
					VariantID: item.VariantID, LocationID: order.LocationID, OnHand: units, Kind: models.MovementReceived,
					Reason: "Order " + order.Number, Key: fmt.Sprintf("parts:%d:%s", item.ID, key), Cause: inventory.Cause{UserID: userID},
				}
				if again, err := model.Query[models.InventoryMovement]().WhereEq("key", m.Key).Exists(ctx); err != nil || again {
					return err
				}
				movements = append(movements, m)

				if err := model.Update(ctx, &item, db.Values{"received_quantity": item.ReceivedQuantity + units}); err != nil {
					return err
				}

				_, err := model.Query[models.Part]().WhereEq("variant_id", item.VariantID).Update(ctx, db.Values{"cost": item.Cost})
				if err != nil {
					return err
				}
			}

			done = done && item.ReceivedQuantity >= item.Quantity
		}

		switch {
		case order.Status != models.PartsOrdered:
			return &Problem{"items", "This order is closed."}
		case len(movements) == 0:
			return &Problem{"items", "Enter how many arrived."}
		}

		if done {
			if err := model.Update(ctx, &order, db.Values{"status": models.PartsReceived}); err != nil {
				return err
			}
		}

		return inventory.Apply(ctx, movements...)
	})
}

// Close stops waiting for the rest of an order.
func Close(ctx context.Context, id int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		order, err := lockOrder(ctx, id)
		if err != nil {
			return err
		}

		if order.Status != models.PartsOrdered {
			return &Problem{"items", "This order is closed."}
		}

		status := models.PartsCanceled
		for _, item := range order.Items {
			if item.ReceivedQuantity > 0 {
				status = models.PartsReceived
			}
		}

		return model.Update(ctx, &order, db.Values{"status": status})
	})
}

func lockOrder(ctx context.Context, id int64) (models.PartOrder, error) {
	order, err := model.Query[models.PartOrder]().LockForUpdate().Find(ctx, id)
	if err != nil {
		return order, err
	}

	return order, model.Load(ctx, &order, "items")
}
