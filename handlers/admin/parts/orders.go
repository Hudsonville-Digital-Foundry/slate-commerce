package parts

import (
	"slices"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/parts"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

func IndexOrders(r *web.Request) *web.Response {
	found, err := model.Query[models.PartOrder]().With("supplier", "items").OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Parts/Orders", inertia.Props{"orders": found})
}

// CreateOrder suggests what runs out and what repairs wait for.
func CreateOrder(r *web.Request) *web.Response {
	needs, err := parts.Needs(r)
	if err != nil {
		return web.Fail(err)
	}

	suppliers, err := model.Query[models.Supplier]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	locations, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Parts/NewOrder", inertia.Props{
		"needs": append([]parts.Need{}, needs...), "suppliers": suppliers, "locations": locations,
	})
}

type orderForm struct {
	Key        string            `json:"key"`
	SupplierID *int64            `json:"supplier_id"`
	LocationID int64             `json:"location_id"`
	Note       string            `json:"note"`
	Items      []parts.OrderItem `json:"items"`
}

func (f *orderForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Key, rule.Max(100)), rule.Field(&f.Note, rule.Max(255)))
}

func StoreOrder(r *web.Request) *web.Response {
	f, err := r.Validate[orderForm]()
	if err != nil {
		return web.Fail(err)
	}

	order, err := parts.Place(r, parts.Order{
		Key: f.Key, SupplierID: f.SupplierID, LocationID: f.LocationID, Note: f.Note, Items: f.Items, UserID: &models.CurrentUser(r).ID,
	})

	return respond.Moved(r, err, "/admin/parts/orders/"+strconv.FormatInt(order.ID, 10), "Order saved.")
}

func ShowOrder(r *web.Request) *web.Response {
	order, err := model.Query[models.PartOrder]().With("supplier", "location", "user", "items.variant.product").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	slices.SortFunc(order.Items, func(a, b models.PartOrderItem) int { return int(a.ID - b.ID) })

	return inertia.Render("Admin/Parts/Order", inertia.Props{"order": order})
}

// DestroyOrder stops waiting for what hasn't arrived. The order stays.
func DestroyOrder(r *web.Request) *web.Response {
	order, err := model.FromRoute[models.PartOrder](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, parts.Close(r, order.ID), "Order closed.")
}

type receiptForm struct {
	Key   string `json:"key"`
	Items []struct {
		ID       int64 `json:"id"`
		Quantity int64 `json:"quantity"`
	} `json:"items"`
}

func (f *receiptForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Key, rule.Max(100)))
}

func StoreReceipt(r *web.Request) *web.Response {
	order, err := model.FromRoute[models.PartOrder](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[receiptForm]()
	if err != nil {
		return web.Fail(err)
	}

	arrived := map[int64]int64{}
	for _, item := range f.Items {
		arrived[item.ID] = item.Quantity
	}

	return respond.Saved(r, parts.Receive(r, order.ID, f.Key, arrived, &models.CurrentUser(r).ID), "Added to your stock.")
}
