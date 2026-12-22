package dashboard

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type numbers struct {
	Sales       int64 `json:"sales"`
	Orders      int64 `json:"orders"`
	Unfulfilled int64 `json:"unfulfilled"`
	Attention   int64 `json:"attention"`
	LowStock    int64 `json:"low_stock"`
	Products    int64 `json:"products"`
	Problems    int64 `json:"problems"`
}

func Show(r *web.Request) *web.Response {
	summary, err := db.SelectOne[numbers](r, `
		select
			(select coalesce(sum(total - refunded_total), 0)::bigint from orders
				where payment_status in ('paid', 'partially_refunded', 'refunded') and currency = ? and placed_at > ?) as sales,
			(select count(*) from orders
				where payment_status in ('paid', 'partially_refunded', 'refunded') and placed_at > ?) as orders,
			(select count(*) from orders
				where payment_status in ('paid', 'partially_refunded') and fulfillment_status <> 'fulfilled' and channel = 'online') as unfulfilled,
			(select count(*) from orders where attention <> '') as attention,
			(select count(*) from (
				select v.id from variants v join products p on p.id = v.product_id
				left join inventory_levels l on l.variant_id = v.id
				where v.track_inventory and p.status = 'active'
				group by v.id having coalesce(sum(l.on_hand - l.committed), 0) <= 3
			) low) as low_stock,
			(select count(*) from products) as products,
			(select count(*) from sync_issues) + (select count(*) from outbox_deliveries where status = 'failed') as problems`,
		store.From(r).Currency, date.Now(r).AddDate(0, 0, -30), date.Now(r).AddDate(0, 0, -30))
	if err != nil {
		return web.Fail(err)
	}

	recent, err := model.Query[models.Order]().WhereNe("payment_status", models.PaymentCanceled).OrderByDesc("placed_at").Limit(8).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	testing := []string{}
	if store.From(r).Production {
		if testing, err = module.From(r).TestPayments(r); err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("Admin/Dashboard", inertia.Props{"summary": summary, "recent": recent, "test_payments": testing})
}
