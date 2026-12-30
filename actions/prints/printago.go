package prints

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/printago"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// fleet is what Printago has of the orders that Slate follows.
type fleet struct {
	client printago.Client
	start  bool
	orders map[string]printago.Order
	items  map[string]printago.Item
	jobs   map[string][]printago.Job // By item.
}

// WorkOnPrintago adds what is waiting to the orders in Printago, and finds out
// how the rest is doing. Only one process may run it at a time.
func WorkOnPrintago(ctx context.Context) error {
	settings, err := module.Load(ctx, Printago)
	if err != nil {
		return err
	}

	f := fleet{client: PrintagoOf(settings), start: settings.On("start")}
	err = f.work(ctx)

	_, silent := errors.AsType[*printago.UnavailableError](err)
	_, locked := errors.AsType[*printago.AccessError](err)
	_, refused := errors.AsType[*printago.Error](err)
	if silent || locked || refused {
		return postpone(ctx, Printago, err)
	}

	return err
}

func (f *fleet) work(ctx context.Context) error {
	jobs, err := model.Query[models.PrintJob]().With("order", "order_item").WhereEq("service", Printago).
		WhereRaw(`(status in ('waiting', 'canceling') or (status in ('queued', 'failed') and remote_item <> ''
			and exists (select 1 from orders o where o.id = order_id and o.status = 'open')))`).
		OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	if err := f.place(ctx, jobs); err != nil {
		return err
	}
	if err := f.look(ctx, jobs); err != nil {
		return err
	}

	for _, job := range jobs {
		if job.RemoteItem == "" && job.Status != models.PrintCanceling {
			continue
		}

		err := f.advance(ctx, job)
		if refused, ok := errors.AsType[*printago.Error](err); ok {
			err = needHelp(ctx, job, db.Values{"printing": 0, "problem": refused.Message})
		}
		if err != nil {
			return err
		}
	}

	return f.tidy(ctx)
}

// place makes sure that Printago has the jobs. An order's jobs that are waiting
// become one order there.
func (f *fleet) place(ctx context.Context, jobs []models.PrintJob) error {
	unknown := map[string]*models.PrintJob{}
	for i := range jobs {
		if jobs[i].RemoteItem == "" {
			unknown[jobs[i].Ref] = &jobs[i]
		}
	}
	if len(unknown) == 0 {
		return nil
	}

	// Slate may have added them before, and never heard back...
	found, err := f.client.Find(ctx, slices.Sorted(maps.Keys(unknown)))
	if err != nil {
		return err
	}
	if err := remember(ctx, unknown, found); err != nil {
		return err
	}

	orders := map[int64][]*models.PrintJob{}
	for i := range jobs {
		if job := &jobs[i]; job.RemoteItem == "" && job.Status == models.PrintWaiting {
			orders[job.OrderID] = append(orders[job.OrderID], job)
		}
	}

	for _, id := range slices.Sorted(maps.Keys(orders)) {
		created, err := f.create(ctx, orders[id])
		if refused, ok := errors.AsType[*printago.Error](err); ok {
			for _, job := range orders[id] {
				if err := needHelp(ctx, *job, db.Values{"problem": refused.Message}); err != nil {
					return err
				}
			}

			continue
		}
		if err != nil {
			return err
		}

		if err := remember(ctx, unknown, created); err != nil {
			return err
		}
	}

	return nil
}

func (f *fleet) create(ctx context.Context, jobs []*models.PrintJob) ([]printago.Item, error) {
	order := jobs[0].Order
	shop, err := store.Find(ctx, order.StoreID)
	if err != nil {
		return nil, err
	}

	lines := make([]printago.Line, len(jobs))
	for i, job := range jobs {
		lines[i] = printago.Line{Ref: job.Ref, Code: job.FileName, Quantity: job.Prints}
	}

	return f.client.Create(ctx, printago.NewOrder{
		Number: order.Number, Address: shop.URL + "/admin/orders/" + strconv.FormatInt(order.ID, 10), Lines: lines,
	})
}

// remember writes down what Printago calls the jobs, also when staff changed
// them in the meantime.
func remember(ctx context.Context, jobs map[string]*models.PrintJob, items []printago.Item) error {
	for _, item := range items {
		job, ok := jobs[item.Ref]
		if !ok || job.RemoteItem != "" {
			continue
		}

		_, err := model.Query[models.PrintJob]().WhereEq("id", job.ID).WhereEq("ref", job.Ref).
			Update(ctx, db.Values{"remote_order": item.OrderID, "remote_item": item.ID})
		if err != nil {
			return err
		}
		job.RemoteOrder, job.RemoteItem = item.OrderID, item.ID
	}

	return nil
}

// look asks for everything about the jobs' orders at once, because Printago
// limits how often it can be asked.
func (f *fleet) look(ctx context.Context, jobs []models.PrintJob) error {
	f.orders, f.items, f.jobs = map[string]printago.Order{}, map[string]printago.Item{}, map[string][]printago.Job{}

	var ids []string
	for _, job := range jobs {
		if job.RemoteItem != "" {
			ids = append(ids, job.RemoteOrder)
		}
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)

	orders, err := f.client.Orders(ctx, ids)
	if err != nil {
		return err
	}
	for _, order := range orders {
		f.orders[order.ID] = order
		for _, item := range order.Items {
			f.items[item.ID] = item
		}
	}

	found, err := f.client.Jobs(ctx, ids)
	for _, job := range found {
		f.jobs[job.ItemID] = append(f.jobs[job.ItemID], job)
	}

	return err
}

func (f *fleet) advance(ctx context.Context, job models.PrintJob) error {
	item, known := f.items[job.RemoteItem]

	switch {
	case job.Status == models.PrintCanceling:
		return f.cancel(ctx, job, known)
	case !known:
		return startOver(ctx, job, "These prints were deleted in Printago.")
	case job.Status == models.PrintWaiting:
		return f.send(ctx, job, item)
	}

	return f.follow(ctx, job)
}

// cancel takes what hasn't started out of the queue.
func (f *fleet) cancel(ctx context.Context, job models.PrintJob, known bool) error {
	var left []string
	var printed int64
	for _, print := range f.jobs[job.RemoteItem] {
		switch {
		case print.Completed():
			printed++
		case !print.Missed():
			left = append(left, print.ID)
		}
	}

	if known {
		if err := f.client.Ignore(ctx, job.RemoteItem); err != nil {
			return err
		}
	}
	if len(left) > 0 {
		if err := f.client.Cancel(ctx, left); err != nil {
			return err
		}
	}

	return save(ctx, job, db.Values{
		"status": models.PrintCanceled, "problem": "", "ref": rand.Text(), "remote_item": "", "printing": 0, "printed": printed,
	})
}

// send starts a job, or what is left of it when staff try it again.
func (f *fleet) send(ctx context.Context, job models.PrintJob, item printago.Item) error {
	if item.SKU == nil {
		if err := f.client.Ignore(ctx, item.ID); err != nil {
			return err
		}

		return startOver(ctx, job, "Printago doesn't know the SKU "+job.FileName+". Add it there, or choose another one under Print files.")
	}

	prints := f.jobs[item.ID]
	var missed []string
	for i, print := range prints {
		if print.Missed() {
			missed = append(missed, print.ID)
			prints[i].Status = "pending"
		}
	}

	switch {
	case len(missed) > 0:
		if err := f.client.Retry(ctx, missed); err != nil {
			return err
		}
	case len(prints) == 0 && f.start:
		if err := f.client.Print(ctx, item.OrderID, []string{*item.SKU}); err != nil {
			return err
		}
	}

	return f.follow(ctx, job)
}

// follow writes down how far the prints are.
func (f *fleet) follow(ctx context.Context, job models.PrintJob) error {
	var printing, printed, lost int64
	prints := f.jobs[job.RemoteItem]
	for _, print := range prints {
		switch {
		case print.Completed():
			printed++
		case print.Missed():
			lost++
		case print.Printing():
			printing++
		}
	}

	total := int64(len(prints))
	busy := printed+lost < total

	switch {
	case total == 0 && (f.orders[job.RemoteOrder].Closed() || f.items[job.RemoteItem].Ignored):
		return startOver(ctx, job, "This was closed in Printago before anything was printed.")
	case total == 0 && job.Status == models.PrintFailed:
		// Printago refused to print it, and that is still so...
		return nil
	case total == 0:
		return save(ctx, job, db.Values{"status": models.PrintQueued, "problem": ""})
	case !busy && lost > 0:
		return needHelp(ctx, job, db.Values{"prints": total, "printing": 0, "printed": printed, "problem": missed(lost)})
	}

	status := models.PrintQueued
	if !busy {
		status = models.PrintPrinted
	}
	if err := save(ctx, job, db.Values{"status": status, "problem": "", "prints": total, "printing": printing, "printed": printed}); err != nil {
		return err
	}

	return settle(ctx, job.OrderID)
}

// startOver gives up on a job's line in Printago. Trying again adds another
// order there.
func startOver(ctx context.Context, job models.PrintJob, problem string) error {
	return needHelp(ctx, job, db.Values{"ref": rand.Text(), "remote_item": "", "printing": 0, "printed": 0, "problem": problem})
}

// tidy closes the orders in Printago that nothing has to be printed for
// anymore.
func (f *fleet) tidy(ctx context.Context) error {
	done, err := db.Select[struct {
		RemoteOrder string
	}](ctx, `
		select j.remote_order from print_jobs j join orders o on o.id = j.order_id where j.remote_order <> ''
		group by j.remote_order
		having bool_and(j.status not in ('waiting', 'canceling') and (o.status <> 'open' or j.remote_item = ''))`)
	if err != nil || len(done) == 0 {
		return err
	}

	ids := make([]string, len(done))
	for i, order := range done {
		ids[i] = order.RemoteOrder
	}

	err = f.client.Close(ctx, ids)
	if refused, ok := errors.AsType[*printago.Error](err); ok {
		slog.WarnContext(ctx, "Orders stay open in Printago", "error", refused)
	} else if err != nil {
		return err
	}

	_, err = model.Query[models.PrintJob]().WhereIn("remote_order", ids).Update(ctx, db.Values{"remote_order": "", "remote_item": ""})

	return err
}

// describeSKU makes sure that Printago knows a SKU.
func describeSKU(ctx context.Context, c Choice) (models.PrintFile, error) {
	code := strings.TrimSpace(c.SKU)
	if code == "" {
		return models.PrintFile{}, &Problem{"sku", "Enter the SKU that this product has in Printago."}
	}

	known, err := knownSKUs(ctx)
	if err != nil {
		return models.PrintFile{}, &Problem{"sku", Explain(err)}
	}
	if !known.has(code) {
		return models.PrintFile{}, &Problem{"sku", "Printago doesn't have this SKU. Capital letters count too."}
	}

	return models.PrintFile{FileName: code}, nil
}

// codes are the SKUs that Printago knows.
type codes map[string]bool

func knownSKUs(ctx context.Context) (codes, error) {
	settings, err := module.Load(ctx, Printago)
	if err != nil {
		return nil, err
	}

	skus, err := PrintagoOf(settings).SKUs(ctx)
	known := codes{}
	for _, sku := range skus {
		for _, code := range sku.Codes() {
			known[code] = code != ""
		}
	}

	return known, err
}

// has reports whether Printago may know a code. It reads what comes after a SKU,
// as in DRAGON-RED, as the options that someone chose.
func (c codes) has(code string) bool {
	for i, letter := range code {
		if letter == '-' && c[code[:i]] {
			return true
		}
	}

	return c[code]
}

// Match chooses Printago's SKUs for everything that is printed to order and has
// the same SKU in Slate. It returns how many there were.
func Match(ctx context.Context) (int, error) {
	known, err := knownSKUs(ctx)
	if err != nil {
		return 0, &Problem{"match", Explain(err)}
	}

	variants, err := models.Kept[models.Variant]().WhereRaw(`(not track_inventory or made_to_order) and sku <> ''
		and exists (select 1 from products p where p.id = product_id and p.deleted_at is null)
		and not exists (select 1 from print_files f where f.variant_id = variants.id)`).OrderBy("id").Get(ctx)
	if err != nil {
		return 0, err
	}

	matched := 0
	for _, variant := range variants {
		if !known.has(variant.SKU) {
			continue
		}

		file := models.PrintFile{VariantID: variant.ID, Service: Printago, FileName: variant.SKU, Makes: 1, Needs: 1}
		if err := model.Create(ctx, &file); err != nil && !db.IsUniqueViolation(err) {
			return matched, err
		}
		matched++
	}

	return matched, nil
}
