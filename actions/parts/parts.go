// Package parts keeps track of what the store repairs things with, and orders
// more of it.
package parts

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Problem is something about a part or an order that has to be corrected.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Details is what staff enter about a part.
type Details struct {
	SupplierID      *int64 `json:"supplier_id"`
	SupplierSKU     string `json:"supplier_sku"`
	Cost            int64  `json:"cost"`
	ReorderLevel    *int64 `json:"reorder_level"`
	ReorderQuantity int64  `json:"reorder_quantity"`
}

// New is a part that the store doesn't sell yet.
type New struct {
	Title string
	SKU   string
	// Price is what customers pay for it.
	Price int64
}

const (
	mostUnits = 1_000_000
	mostMoney = 100_000_000_00
)

func check(ctx context.Context, d Details) error {
	switch {
	case d.Cost < 0 || d.Cost > mostMoney:
		return &Problem{"cost", "Check the cost."}
	case d.ReorderLevel != nil && (*d.ReorderLevel < 0 || *d.ReorderLevel > mostUnits):
		return &Problem{"reorder_level", "Enter how few may be left, or nothing."}
	case d.ReorderQuantity < 1 || d.ReorderQuantity > mostUnits:
		return &Problem{"reorder_quantity", "Enter how many you order at a time."}
	}

	return checkSupplier(ctx, d.SupplierID)
}

func checkSupplier(ctx context.Context, id *int64) error {
	if id == nil {
		return nil
	}

	if known, err := model.Query[models.Supplier]().WhereEq("id", *id).Exists(ctx); err != nil {
		return err
	} else if !known {
		return &Problem{"supplier_id", "Choose a supplier."}
	}

	return nil
}

func refuseBundle(ctx context.Context, variantID int64, field string) error {
	bundle, err := inventory.IsBundle(ctx, variantID)
	if err == nil && bundle {
		return &Problem{field, "This is a bundle, which has no stock of its own. Choose what's in it instead."}
	}

	return err
}

// Add makes a part of a variant that the store has.
func Add(ctx context.Context, variantID int64, d Details) error {
	if err := check(ctx, d); err != nil {
		return err
	}

	if known, err := models.Kept[models.Variant]().WhereEq("id", variantID).Exists(ctx); err != nil {
		return err
	} else if !known {
		return &Problem{"variant_id", "Choose a product."}
	}

	if err := refuseBundle(ctx, variantID, "variant_id"); err != nil {
		return err
	}

	err := model.Create(ctx, &models.Part{
		VariantID: variantID, SupplierID: d.SupplierID, SupplierSKU: strings.TrimSpace(d.SupplierSKU), Cost: d.Cost,
		ReorderLevel: d.ReorderLevel, ReorderQuantity: d.ReorderQuantity,
	})
	if db.IsUniqueViolation(err) {
		return &Problem{"variant_id", "This is a part already."}
	}

	return err
}

// AddNew adds a part as a draft product, so that the shop doesn't show it.
func AddNew(ctx context.Context, n New, d Details) error {
	if err := check(ctx, d); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		product, err := catalog.Save(ctx, catalog.Product{
			Title: strings.TrimSpace(n.Title), ProductType: models.PartType, Status: models.ProductDraft,
			Variants: []catalog.Variant{{SKU: strings.TrimSpace(n.SKU), Price: n.Price, TrackInventory: true, RequiresShipping: true, Taxable: true}},
		})
		if err != nil {
			return err
		}

		id, err := models.Kept[models.Variant]().WhereEq("product_id", product.ID).Value[int64](ctx, "id")
		if err != nil {
			return err
		}

		return Add(ctx, id, d)
	})
}

func Update(ctx context.Context, part *models.Part, d Details) error {
	if err := check(ctx, d); err != nil {
		return err
	}

	return model.Update(ctx, part, db.Values{
		"supplier_id": d.SupplierID, "supplier_sku": strings.TrimSpace(d.SupplierSKU), "cost": d.Cost,
		"reorder_level": d.ReorderLevel, "reorder_quantity": d.ReorderQuantity,
	})
}

// Need is a part that runs out, or that repairs wait for.
type Need struct {
	VariantID   int64  `json:"variant_id"`
	Title       string `json:"title"`
	SKU         string `json:"sku"`
	SupplierID  *int64 `json:"supplier_id"`
	SupplierSKU string `json:"supplier_sku"`
	Cost        int64  `json:"cost"`
	// Available counts what is on order too, and is below zero when more is
	// promised than there will be.
	Available    int64  `json:"available"`
	ReorderLevel *int64 `json:"reorder_level"`
	Quantity     int64  `json:"quantity"`
	// Repairs are the numbers of the repairs that hold it.
	Repairs string `json:"repairs"`
}

// Needs are the parts to order now, with how many.
func Needs(ctx context.Context) ([]Need, error) {
	// A location that lacks units needs them even when another one has enough...
	return db.Select[Need](ctx, `
		with outstanding as (
			select i.variant_id, o.location_id, sum(greatest(0, i.quantity - i.received_quantity))::bigint as units
			from part_order_items i join part_orders o on o.id = i.part_order_id
			where o.status = 'ordered' group by i.variant_id, o.location_id
		), places as (
			select coalesce(l.variant_id, o.variant_id) as variant_id, coalesce(l.on_hand - l.committed, 0) + coalesce(o.units, 0) as available
			from inventory_levels l full join outstanding o on o.variant_id = l.variant_id and o.location_id = l.location_id
		), totals as (
			select variant_id, sum(available)::bigint as available, sum(greatest(0, -available))::bigint as short from places group by variant_id
		), stocks as (
			select v.id as variant_id, p.title || case when p.options = '[]'::jsonb then '' else ', ' || v.title end as title, v.sku,
				parts.supplier_id, coalesce(parts.supplier_sku, '') as supplier_sku, coalesce(parts.cost, 0)::bigint as cost,
				parts.reorder_level, coalesce(parts.reorder_quantity, 1)::bigint as reorder_quantity,
				coalesce(t.available, 0)::bigint as available, coalesce(t.short, 0)::bigint as short,
				coalesce((select string_agg(r.number, ', ' order by r.id) from repairs r
					where r.id in (select repair_id from repair_stocks where variant_id = v.id and held > 0)), '') as repairs
			from variants v join products p on p.id = v.product_id
			left join parts on parts.variant_id = v.id
			left join totals t on t.variant_id = v.id
			where v.deleted_at is null and p.deleted_at is null and v.track_inventory
				and (parts.id is not null or exists (select 1 from repair_stocks where variant_id = v.id and held > 0))
		)
		select variant_id, title, sku, supplier_id, supplier_sku, cost, available, reorder_level, repairs,
			case when available <= reorder_level then greatest(short, reorder_quantity, reorder_level - available + 1) else short end as quantity
		from stocks where short > 0 or available <= reorder_level
		order by title, variant_id`)
}
