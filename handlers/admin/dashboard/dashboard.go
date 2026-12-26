package dashboard

import (
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/sites"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/updates"
)

type numbers struct {
	Sales       int64 `json:"sales"`
	Orders      int64 `json:"orders"`
	Unfulfilled int64 `json:"unfulfilled"`
	Overdue     int   `json:"overdue"`
	Attention   int64 `json:"attention"`
	LowStock    int64 `json:"low_stock"`
	Products    int64 `json:"products"`
	Problems    int64 `json:"problems"`
	Reviews     int64 `json:"reviews"`
	// Applications counts the businesses that wait for an account.
	Applications int64 `json:"applications"`
}

// keepTo empties the numbers about what someone may not see.
func (n *numbers) keepTo(may *access.Access) {
	for permission, about := range map[access.Permission][]*int64{
		access.ViewSales:     {&n.Sales, &n.Orders},
		access.ViewOrders:    {&n.Unfulfilled, &n.Attention},
		access.ViewInventory: {&n.LowStock},
		access.ViewReviews:   {&n.Reviews},
		access.ViewWholesale: {&n.Applications},
	} {
		if !may.Can(permission) {
			for _, number := range about {
				*number = 0
			}
		}
	}

	if !may.Can(access.CreateOrders) {
		n.Overdue = 0
	}

	if !may.CanAny(access.ManageModules, access.ManageAPI) {
		n.Problems = 0
	}
}

type filters struct {
	StoreID int64 `json:"store_id"`
}

func Show(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	// Stock, products and reviews belong to every store...
	const chosen = " and (? = 0 or store_id = ?) "

	summary, err := db.SelectOne[numbers](r, `
		select
			(select coalesce(sum(total - refunded_total), 0)::bigint from orders
				where payment_status in ('paid', 'partially_refunded', 'refunded') and currency = ? and placed_at > ?`+chosen+`) as sales,
			(select count(*) from orders
				where payment_status in ('paid', 'partially_refunded', 'refunded') and status <> 'canceled' and placed_at > ?`+chosen+`) as orders,
			(select count(*) from orders
				where status = 'open' and source = 'online' and fulfillment_status <> 'fulfilled'
				and (payment_status in ('paid', 'partially_refunded') or payment_status = 'pending' and due_at > placed_at)`+chosen+`) as unfulfilled,
			(select count(*) from orders where attention <> ''`+chosen+`) as attention,
			(select count(*) from (
				select v.id from variants v join products p on p.id = v.product_id
				left join inventory_levels l on l.variant_id = v.id
				where v.track_inventory and v.deleted_at is null and p.status = 'active' and v.id not in (select bundle_id from bundle_items)
				group by v.id having coalesce(sum(l.on_hand - l.committed), 0) <= `+strconv.Itoa(models.LowStock)+`
			) low) as low_stock,
			(select count(*) from products where deleted_at is null) as products,
			(select count(*) from sync_issues) + (select count(*) from outbox_deliveries where status = 'failed') as problems,
			(select count(*) from reviews where status = 'pending') as reviews,
			(select count(*) from company_applications where status = 'pending' and (? = 0 or store_id = ?)
				and exists(select from module_installs where module = 'wholesale' and enabled)) as applications`,
		store.From(r).Currency, date.Now(r).AddDate(0, 0, -30), f.StoreID, f.StoreID, date.Now(r).AddDate(0, 0, -30), f.StoreID, f.StoreID,
		f.StoreID, f.StoreID, f.StoreID, f.StoreID, f.StoreID, f.StoreID)
	if err != nil {
		return web.Fail(err)
	}

	if summary.Overdue, err = checkout.Overdue(model.Query[models.Order]().WhereEqIf(f.StoreID != 0, "store_id", f.StoreID), date.Now(r)).Count(r); err != nil {
		return web.Fail(err)
	}

	may := access.From(r)
	summary.keepTo(may)

	recent, err := model.Query[models.Order]().WhereNe("status", models.OrderCanceled).WhereEqIf(f.StoreID != 0, "store_id", f.StoreID).OrderByDesc("placed_at").Limit(8).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	testing, testTax := []string{}, ""
	if store.From(r).Production {
		if testing, err = module.From(r).TestPayments(r); err != nil {
			return web.Fail(err)
		}
		if testTax, err = module.From(r).TestTax(r); err != nil {
			return web.Fail(err)
		}
	}

	if !may.Can(access.ViewOrders) {
		recent = nil
	}

	props := inertia.Props{"summary": summary, "filters": f, "recent": recent, "test_payments": testing, "test_tax": testTax}

	if may.CanAny(access.EditProducts, access.ManageSettings, access.ManageModules, access.PublishSite) {
		if props["setup"], err = setup(r, summary.Products > 0); err != nil {
			return web.Fail(err)
		}
	}

	if may.Can(access.ManageSystem) {
		if props["newer"], _, err = updates.From(r).Newer(r); err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("Admin/Dashboard", props)
}

// progress is what a new store still needs before shoppers can order.
type progress struct {
	Products bool `json:"products"`
	Delivery bool `json:"delivery"`
	Payments bool `json:"payments"`
	Site     bool `json:"site"`
}

func setup(r *web.Request, products bool) (progress, error) {
	delivery, err := model.Query[models.ShippingRate]().WhereEq("store_id", store.Managed(r).ID).WhereEq("active", true).Exists(r)
	if err != nil {
		return progress{}, err
	}

	payments, err := module.From(r).Payments(r)
	if err != nil {
		return progress{}, err
	}

	// A storefront that is hosted somewhere else has no release here.
	site := store.Managed(r).SiteURL != store.Managed(r).URL
	if !site {
		live, err := sites.Live(r, store.Managed(r).ID)
		if err != nil {
			return progress{}, err
		}
		site = live != nil
	}

	return progress{Products: products, Delivery: delivery, Payments: len(payments) > 0, Site: site}, nil
}
