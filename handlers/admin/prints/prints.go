// Package prints is where staff follow what is 3D printed for orders, and choose
// what each product is printed from.
package prints

import (
	"context"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/prints"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// job is a print job with the name of what it is for.
type job struct {
	models.PrintJob

	Title        string            `json:"title"`
	VariantTitle string            `json:"variant_title"`
	Properties   models.Properties `json:"properties"`
}

type order struct {
	ID       int64     `json:"id"`
	Number   string    `json:"number"`
	PlacedAt time.Time `json:"placed_at"`
	Jobs     []job     `json:"jobs"`
}

func jobsOf(all []models.PrintJob) []job {
	jobs := make([]job, len(all))
	for i, j := range all {
		jobs[i] = job{j, j.OrderItem.Title, j.OrderItem.VariantTitle, j.OrderItem.Properties.V}
	}

	return jobs
}

// Index shows the open orders with prints, the oldest first.
func Index(r *web.Request) *web.Response {
	found, err := model.Query[models.Order]().WhereRaw(access.From(r).Within(0)).WhereEq("status", models.OrderOpen).
		WhereRaw("exists (select 1 from print_jobs j where j.order_id = orders.id)").
		OrderBy("placed_at").OrderBy("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	ids := make([]int64, len(found.Items()))
	for i, o := range found.Items() {
		ids[i] = o.ID
	}

	jobs, err := model.Query[models.PrintJob]().With("order_item").WhereIn("order_id", ids).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	byOrder := map[int64][]models.PrintJob{}
	for _, j := range jobs {
		byOrder[j.OrderID] = append(byOrder[j.OrderID], j)
	}

	orders := make([]order, len(found.Items()))
	for i, o := range found.Items() {
		orders[i] = order{o.ID, o.Number, o.PlacedAt, jobsOf(byOrder[o.ID])}
	}

	services, err := prints.Services(r)
	if err != nil {
		return web.Fail(err)
	}

	files, err := model.Query[models.PrintFile]().Exists(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Prints/Index", inertia.Props{"orders": orders, "page": found, "has_files": files, "services": services})
}

// Desk is what an order's page shows about its prints.
type Desk struct {
	On bool `json:"on"`
	// Printable says that there are lines that could be printed but aren't.
	Printable bool  `json:"printable"`
	Jobs      []job `json:"jobs"`
}

func DeskOf(ctx context.Context, o models.Order) (Desk, error) {
	desk := Desk{Jobs: []job{}}

	on, err := prints.Services(ctx)
	if err != nil || len(on) == 0 {
		return desk, err
	}
	desk.On = true

	if desk.Printable, err = prints.CanPlan(ctx, o); err != nil {
		return desk, err
	}

	jobs, err := model.Query[models.PrintJob]().With("order_item").WhereEq("order_id", o.ID).OrderBy("id").Get(ctx)
	desk.Jobs = jobsOf(jobs)

	return desk, err
}

// Store prints an order that Slate didn't print by itself.
func Store(r *web.Request) *web.Response {
	o, err := model.FromRoute[models.Order](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, prints.Plan(r, o.ID), "Slate adds the prints to the queue in a moment.")
}

// StoreRetry prints a job after all, or again.
func StoreRetry(r *web.Request) *web.Response {
	j, err := model.FromRoute[models.PrintJob](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, prints.Retry(r, j.ID), "Slate adds this to the queue in a moment.")
}

// Destroy doesn't print a job after all.
func Destroy(r *web.Request) *web.Response {
	j, err := model.FromRoute[models.PrintJob](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, prints.Stop(r, j), "This won't be printed. A print that already started keeps going.")
}
