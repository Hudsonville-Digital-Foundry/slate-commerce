package orders

import (
	"context"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// bought finds the files of order items: those a variant has now, and those
// it had when it was ordered. A bundle has the files of what is in it too. An
// item that was returned gives no access.
const bought = `
	from order_items i join downloads d on d.path <> '' and (
		d.variant_id = i.variant_id
		or exists (select 1 from order_item_components c where c.order_item_id = i.id and c.variant_id = d.variant_id)
		or exists (select 1 from order_item_downloads o where o.order_item_id = i.id and o.download_id = d.id)
	)
	where i.order_id = ? and i.quantity > i.removed_quantity + i.returned_quantity`

// Downloads returns the files that come with an order, once it is paid.
func Downloads(ctx context.Context, order models.Order) ([]models.Download, error) {
	if !order.Collected() || order.PaymentStatus == models.PaymentRefunded {
		return []models.Download{}, nil
	}

	return db.Select[models.Download](ctx, "select distinct d.*"+bought+" order by d.variant_id, d.position, d.id", order.ID)
}

// RememberDownloads writes down which files an order was placed for, so that
// removing one from the product doesn't take it from whoever bought it.
func RememberDownloads(ctx context.Context, orderID int64) error {
	_, err := db.Exec(ctx, `
		insert into order_item_downloads (order_item_id, download_id)
		select i.id, d.id from order_items i join downloads d on d.variant_id = i.variant_id
			or exists (select 1 from order_item_components c where c.order_item_id = i.id and c.variant_id = d.variant_id)
		where i.order_id = ?`, orderID)

	return err
}

// Deliver marks what shoppers only download as sent, because nobody has to
// do anything for it. An order with nothing to send is completed right away.
// The order has to be locked.
func Deliver(ctx context.Context, order *models.Order) error {
	_, items, err := lock(ctx, order.ID)
	if err != nil {
		return err
	}

	ready, err := db.Select[int64](ctx, "select distinct i.id"+bought+" and not i.requires_shipping", order.ID)
	if err != nil || len(ready) == 0 && order.FulfillmentStatus != models.Fulfilled {
		return err
	}

	for i, item := range items {
		quantity := item.Unfulfilled()
		if !slices.Contains(ready, item.ID) || quantity == 0 {
			continue
		}

		if err := inventory.Ship(ctx, item, quantity, "download", inventory.Cause{}); err != nil {
			return err
		}

		if err := model.Update(ctx, &items[i], db.Values{"fulfilled_quantity": item.FulfilledQuantity + quantity}); err != nil {
			return err
		}
	}

	return refresh(ctx, order, items, nil)
}
