package prints

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/bambuddy"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
)

// attention points staff to an order on the home page.
const attention = "Something went wrong with the 3D prints. See Prints on this page."

// Work adds what is waiting to the print queue of Bambuddy, and finds out how
// the rest is doing. Only one process may run it at a time.
func Work(ctx context.Context) error {
	client, settings, err := connect(ctx)
	if err != nil {
		return err
	}

	jobs, err := model.Query[models.PrintJob]().With("order", "order_item").
		WhereEq("service", Bambuddy).WhereRaw(`(status in ('waiting', 'canceling') or (status = 'queued' or status = 'failed' and batch_id is not null)
			and exists (select 1 from orders o where o.id = order_id and o.status = 'open'))`).
		OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	for _, job := range jobs {
		err := advance(ctx, client, settings.On("start"), job)
		if err == nil {
			continue
		}

		if refused, ok := errors.AsType[*bambuddy.Error](err); ok {
			if err := fail(ctx, client, job, refused.Message); err != nil {
				return err
			}

			continue
		}

		// The others would run into the same, so they wait for the next time...
		return postpone(ctx, Bambuddy, err)
	}

	return nil
}

// postpone says why nothing goes to the print queue right now.
func postpone(ctx context.Context, service string, reason error) error {
	slog.WarnContext(ctx, "The print queue couldn't be reached", "service", service, "error", reason)
	_, err := model.Query[models.PrintJob]().WhereEq("service", service).WhereIn("status", []string{models.PrintWaiting, models.PrintCanceling}).
		Update(ctx, db.Values{"problem": Explain(reason) + " Slate keeps trying."})

	return err
}

func advance(ctx context.Context, client bambuddy.Client, start bool, job models.PrintJob) error {
	switch job.Status {
	case models.PrintCanceling:
		printed, err := client.Cancel(ctx, job.Ref)
		if err != nil {
			return err
		}
		printed += job.Earlier

		return save(ctx, job, db.Values{
			"status": models.PrintCanceled, "problem": "", "batch_id": nil, "ref": rand.Text(), "printing": 0, "earlier": printed, "printed": printed,
		})
	case models.PrintWaiting:
		batch, err := client.Print(ctx, bambuddy.Order{
			Ref: job.Ref, Name: nameOf(job), Label: job.Order.Number, FileID: job.FileID, Plate: job.Plate, Printer: job.Printer,
			Prints: job.Prints - job.Earlier, Hold: !start,
		})
		if err != nil {
			return err
		}

		return follow(ctx, job, batch)
	}

	batch, err := client.Batch(ctx, *job.BatchID)
	if bambuddy.Missing(err) {
		return end(ctx, job, job.Printed, "These prints were deleted in Bambuddy.")
	}
	if err != nil {
		return err
	}

	return follow(ctx, job, batch)
}

func nameOf(job models.PrintJob) string {
	return strings.TrimSuffix("Order "+job.Order.Number+": "+strings.Join([]string{job.OrderItem.Title, job.OrderItem.VariantTitle}, ", "), ", ")
}

// follow writes down how far the prints are.
func follow(ctx context.Context, job models.PrintJob, batch bambuddy.Batch) error {
	busy, printed := batch.Pending+batch.Printing > 0, job.Earlier+batch.Completed

	switch {
	case !busy && printed >= job.Prints:
		if err := save(ctx, job, db.Values{"status": models.PrintPrinted, "problem": "", "printing": 0, "printed": printed}); err != nil {
			return err
		}

		return settle(ctx, job.OrderID)
	case batch.Ended():
		return end(ctx, job, printed, "These prints were canceled in Bambuddy.")
	case !busy:
		return needHelp(ctx, job, db.Values{"batch_id": batch.ID, "printing": 0, "printed": printed, "problem": missed(job.Prints - printed)})
	}

	err := save(ctx, job, db.Values{
		"status": models.PrintQueued, "problem": "", "batch_id": batch.ID, "printing": batch.Printing, "printed": printed,
	})
	if err != nil || job.Status != models.PrintFailed {
		return err
	}

	// Someone started it again in Bambuddy...
	return settle(ctx, job.OrderID)
}

func missed(prints int64) string {
	if prints == 1 {
		return "A print failed or was canceled."
	}

	return strconv.FormatInt(prints, 10) + " prints failed or were canceled."
}

// fail takes a job that Bambuddy refused out of the queue, so that staff can
// correct it and start over.
func fail(ctx context.Context, client bambuddy.Client, job models.PrintJob, reason string) error {
	printed, err := client.Cancel(ctx, job.Ref)
	if err != nil {
		slog.WarnContext(ctx, "A batch stays in the print queue", "error", err)
	}

	return end(ctx, job, job.Earlier+printed, reason)
}

// end gives up on a job's batch. Trying again starts another one for the
// prints that are left.
func end(ctx context.Context, job models.PrintJob, printed int64, problem string) error {
	return needHelp(ctx, job, db.Values{
		"batch_id": nil, "ref": rand.Text(), "printing": 0, "earlier": printed, "printed": printed, "problem": problem,
	})
}

func needHelp(ctx context.Context, job models.PrintJob, values db.Values) error {
	values["status"] = models.PrintFailed
	if err := save(ctx, job, values); err != nil || job.Status == models.PrintFailed {
		return err
	}

	_, err := model.Query[models.Order]().WhereEq("id", job.OrderID).WhereEq("attention", "").Update(ctx, db.Values{"attention": attention})

	return err
}

// save changes a job unless staff or the order changed it in the meantime.
func save(ctx context.Context, job models.PrintJob, values db.Values) error {
	_, err := model.Query[models.PrintJob]().WhereEq("id", job.ID).WhereEq("status", job.Status).Update(ctx, values)

	return err
}

// settle takes an order off the home page once its prints need nobody.
func settle(ctx context.Context, orderID int64) error {
	_, err := model.Query[models.Order]().WhereEq("id", orderID).WhereEq("attention", attention).
		WhereRaw("not exists (select 1 from print_jobs j where j.order_id = orders.id and j.status = 'failed')").
		Update(ctx, db.Values{"attention": ""})

	return err
}

// Backlog counts the prints for the system monitor. Those in the queue wait for
// a printer, not for Slate.
func Backlog(ctx context.Context) (monitor.Counts, error) {
	return db.SelectOne[monitor.Counts](ctx, `
		select count(*) filter (where j.status in ('waiting', 'canceling')) as waiting, 0 as running,
			count(*) filter (where j.status = 'failed' and o.status = 'open') as failed,
			min(j.updated_at) filter (where j.status in ('waiting', 'canceling')) as oldest
		from print_jobs j join orders o on o.id = j.order_id`)
}
