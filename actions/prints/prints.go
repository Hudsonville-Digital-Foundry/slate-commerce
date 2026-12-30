// Package prints makes what a store sells on its own 3D printers. It decides
// what an order needs, and Bambuddy or Printago looks after the printers.
package prints

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/bambuddy"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/printago"
)

// The modules that switch this on and have its settings.
const (
	Bambuddy = "bambuddy"
	Printago = "printago"
)

// Desk is the pages that those modules share.
const Desk = "prints"

// Service is something that looks after the printers.
type Service struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Services lists those that are switched on.
func Services(ctx context.Context) ([]Service, error) {
	on := []Service{}
	for _, service := range []Service{{Bambuddy, "Bambuddy"}, {Printago, "Printago"}} {
		enabled, err := module.Enabled(ctx, service.ID)
		if err != nil {
			return nil, err
		}
		if enabled {
			on = append(on, service)
		}
	}

	return on, nil
}

// serviceIDs lists what may print now.
func serviceIDs(ctx context.Context) ([]string, error) {
	on, err := Services(ctx)

	ids := make([]string, len(on))
	for i, service := range on {
		ids[i] = service.ID
	}

	return ids, err
}

// Problem is something about a print that has to be corrected.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

func connect(ctx context.Context) (bambuddy.Client, module.Settings, error) {
	settings, err := module.Load(ctx, Bambuddy)

	return ClientOf(settings), settings, err
}

func ClientOf(settings module.Settings) bambuddy.Client {
	return bambuddy.Client{Address: settings["address"], Key: settings["key"]}
}

// PrintagoOf is the client for the settings of Printago's module.
func PrintagoOf(settings module.Settings) printago.Client {
	return printago.Client{Key: settings["key"]}
}

// Handle plans or stops the prints of an order when something happens to it.
func Handle(ctx context.Context, event outbox.Event) error {
	var order struct {
		ID int64 `json:"order_id"`
	}
	if err := json.Unmarshal(event.Data, &order); err != nil {
		return err
	}

	if event.Topic == outbox.OrderPaid || event.Topic == outbox.OrderOwed {
		return Plan(ctx, order.ID)
	}

	return Drop(ctx, order.ID)
}

// Explain says in words why Bambuddy or Printago can't be used right now.
func Explain(err error) string {
	if refused, ok := errors.AsType[*printago.AccessError](err); ok {
		return refused.Error()
	}

	if refused, ok := errors.AsType[*printago.Error](err); ok {
		return refused.Message
	}

	if _, ok := errors.AsType[*printago.UnavailableError](err); ok {
		return "Printago isn't answering right now."
	}

	if refused, ok := errors.AsType[*bambuddy.AccessError](err); ok {
		return refused.Error()
	}

	if moved, ok := errors.AsType[*bambuddy.MovedError](err); ok {
		return "This address sends visitors on to " + moved.To + ". Enter that address under Modules, or the one that Bambuddy itself has."
	}

	if errors.Is(err, bambuddy.ErrStranger) {
		return "Something answered at this address, but it doesn't look like Bambuddy."
	}

	return "Slate couldn't reach Bambuddy. Check that it's running."
}

// need is a print file that an order wants something from. Units is how many
// of its variant aren't on the shelf for the order.
type need struct {
	item  models.OrderItem
	file  models.PrintFile
	units int64
}

// needsOf finds what an order has that is printed for it by some services, and
// that nothing was planned for. What an order took from the shelf was printed
// before.
func needsOf(ctx context.Context, orderID int64, services []string) ([]need, error) {
	items, err := model.Query[models.OrderItem]().WhereEq("order_id", orderID).WhereRaw(`quantity > fulfilled_quantity + removed_quantity
		and not exists (select 1 from print_jobs j where j.order_item_id = order_items.id)`).With("components").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	var needs []need
	for _, item := range items {
		missing, err := missingOf(ctx, item)
		if err != nil {
			return nil, err
		}

		// Staff may have started to count it since the order...
		files, err := model.Query[models.PrintFile]().WhereIn("variant_id", slices.Collect(maps.Keys(missing))).WhereIn("service", services).
			WhereRaw("(? or variant_id in (select id from variants where not track_inventory or made_to_order))", item.MadeQuantity > 0).OrderBy("id").Get(ctx)
		if err != nil {
			return nil, err
		}

		for _, file := range files {
			if units := missing[file.VariantID]; units > 0 {
				needs = append(needs, need{item, file, units})
			}
		}
	}

	return needs, nil
}

// missingOf is how many of each variant an order item still needs that the
// order has nothing on the shelf for.
func missingOf(ctx context.Context, item models.OrderItem) (map[int64]int64, error) {
	held, err := model.Query[models.Allocation]().WhereEq("order_item_id", item.ID).Get(ctx)

	missing := map[int64]int64{}
	for variantID, each := range unitsOf(item) {
		missing[variantID] = item.Unfulfilled() * each
	}
	for _, a := range held {
		missing[a.VariantID] -= a.Quantity
	}

	return missing, err
}

// Plan decides what to print for an order that may be sent. What was planned
// before stays as it is.
func Plan(ctx context.Context, orderID int64) error {
	services, err := serviceIDs(ctx)
	if err != nil || len(services) == 0 {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		order, err := model.Query[models.Order]().WhereEq("id", orderID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if order.Status != models.OrderOpen || !order.Sendable() {
			return nil
		}

		needs, err := needsOf(ctx, orderID, services)
		if err != nil {
			return err
		}

		for _, n := range needs {
			job := models.PrintJob{OrderID: order.ID, OrderItemID: n.item.ID, Status: models.PrintWaiting}
			if len(n.item.Properties.V) > 0 {
				job.Status = models.PrintHeld
			}
			use(&job, n.file, n.units)

			if err := model.Create(ctx, &job); err != nil {
				return err
			}
		}

		return nil
	})
}

// unitsOf is how many of each variant one unit of an order item is made of. A
// bundle is made of what is in it.
func unitsOf(item models.OrderItem) map[int64]int64 {
	units := map[int64]int64{}
	if item.VariantID != nil {
		units[*item.VariantID] = 1
	}

	for _, c := range item.Components {
		units[c.VariantID] = c.Quantity
	}

	return units
}

// use starts a job over with a print file as it is now, for some units.
func use(job *models.PrintJob, file models.PrintFile, units int64) {
	job.PrintFileID, job.Service, job.Ref, job.BatchID = &file.ID, file.Service, rand.Text(), nil
	job.RemoteOrder, job.RemoteItem = "", ""
	job.FileID, job.FileName, job.Plate, job.PlateName, job.Printer = file.FileID, file.FileName, file.Plate, file.PlateName, file.Printer
	job.Prints, job.Earlier, job.Printing, job.Printed = file.Prints(units), 0, 0, 0
}

// CanPlan reports whether an order has lines that could be printed but aren't,
// such as one that another system took or that is older than its print files.
func CanPlan(ctx context.Context, order models.Order) (bool, error) {
	if order.Status != models.OrderOpen || !order.Sendable() {
		return false, nil
	}

	services, err := serviceIDs(ctx)
	if err != nil || len(services) == 0 {
		return false, err
	}

	needs, err := needsOf(ctx, order.ID, services)

	return len(needs) > 0, err
}

// Retry prints a job after all, or again. Prints that came out well count.
func Retry(ctx context.Context, jobID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		job, err := model.Query[models.PrintJob]().With("order", "order_item.components").WhereEq("id", jobID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}

		switch {
		case job.Order.Status != models.OrderOpen:
			return &Problem{"job", "This order is closed, so nothing is printed for it anymore."}
		case job.Status != models.PrintHeld && job.Status != models.PrintFailed && job.Status != models.PrintCanceled:
			return nil
		}

		values := db.Values{"status": models.PrintWaiting, "problem": ""}

		// Printago counts prints and not products, so there an order that is gone
		// has to start from the beginning...
		over := job.BatchID == nil && (job.Printed == 0 || job.Printed >= job.Prints)
		if job.Service == Printago {
			over = job.RemoteItem == ""
			if over && job.PrintFileID == nil {
				return &Problem{"job", "This product's SKU isn't under Print files anymore, so add this one in Printago yourself."}
			}
		}

		// Nothing of it is in the queue, so staff may have chosen another file since...
		if over && job.PrintFileID != nil {
			file, err := model.Query[models.PrintFile]().WhereEq("id", *job.PrintFileID).First(ctx)
			if err != nil {
				return err
			}

			missing, err := missingOf(ctx, *job.OrderItem)
			if err != nil {
				return err
			}

			// Whoever asks for a print gets at least one product...
			use(&job, file, cmp.Or(max(missing[file.VariantID], 0), max(unitsOf(*job.OrderItem)[file.VariantID], 1)))
			values["file_id"], values["file_name"], values["plate"], values["plate_name"] = job.FileID, job.FileName, job.Plate, job.PlateName
			values["printer"], values["prints"], values["ref"] = job.Printer, job.Prints, job.Ref
			values["earlier"], values["printed"] = 0, 0
			values["service"], values["remote_order"], values["remote_item"] = job.Service, "", ""
		}

		if _, err := model.Query[models.PrintJob]().WhereEq("id", job.ID).Update(ctx, values); err != nil {
			return err
		}

		return settle(ctx, job.OrderID)
	})
}

// Stop doesn't print a job after all. A print that is running goes on.
func Stop(ctx context.Context, job models.PrintJob) error {
	if err := stop(ctx, "id = ?", job.ID); err != nil {
		return err
	}

	return settle(ctx, job.OrderID)
}

// Drop stops what an order doesn't need anymore, because it was canceled or
// everything of a line was refunded.
func Drop(ctx context.Context, orderID int64) error {
	return stop(ctx, `order_id = ? and exists (
		select 1 from order_items i join orders o on o.id = i.order_id
		where i.id = print_jobs.order_item_id and (o.status = 'canceled' or i.removed_quantity >= i.quantity))`, orderID)
}

// stop takes prints out of the queue, or keeps them from getting there.
func stop(ctx context.Context, which string, id int64) error {
	_, err := db.Exec(ctx, `
		update print_jobs set status = case status when 'held' then 'canceled' else 'canceling' end, problem = '', updated_at = now()
		where status in ('held', 'waiting', 'queued', 'failed') and `+which, id)

	return err
}
