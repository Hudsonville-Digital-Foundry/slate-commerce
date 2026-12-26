package feature_test

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/prints"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const bambuddyKey = "bb_test"

// fakeBatch is prints in the queue of a fake Bambuddy.
type fakeBatch struct {
	ref, status                                           string
	target, pending, printing, completed, failed, removed int
	queued                                                obj // What was asked for.
}

// fakeBambuddy plays the server that looks after the printers.
type fakeBambuddy struct {
	*httpclienttest.Fake
	version string
	silent  string // A path that does its work, but whose answer gets lost.
	refuses string // Why the queue takes nothing.
	down    bool
	batches []*fakeBatch
}

func newBambuddy(t testing.TB, client *laraveltest.Client) *fakeBambuddy {
	t.Helper()
	b := &fakeBambuddy{Fake: httpclienttest.New(client).PreventStrayRequests(), version: "1.4.1"}

	b.Respond("printers.test/*", httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
		address, err := url.Parse(r.URL)
		if err != nil || b.down {
			return httpclienttest.JSON(obj{}).WithStatus(502)
		}

		path := strings.TrimPrefix(address.Path, "/api/v1")
		answer := b.answer(r, path, address.Query())
		if b.silent != "" && r.Method == http.MethodPost && path == b.silent {
			b.silent = ""

			return httpclienttest.JSON(obj{}).WithStatus(504)
		}

		return answer
	}))

	enable(t, client.Context(), "bambuddy", module.Settings{"address": "http://printers.test", "key": bambuddyKey})

	return b
}

func (b *fakeBambuddy) answer(r *httpclienttest.Request, path string, query url.Values) httpclienttest.Answer {
	refuse := func(status int, reason string) httpclienttest.Answer {
		return httpclienttest.JSON(obj{"detail": reason}).WithStatus(status)
	}

	if path == "/updates/version" {
		return httpclienttest.JSON(obj{"version": b.version})
	}
	if r.Header.Get("X-API-Key") != bambuddyKey {
		return refuse(401, "Invalid API key")
	}

	files := []obj{
		{"id": 1, "filename": "dragon.gcode.3mf", "file_type": "gcode.3mf", "sliced_for_model": "X1C", "print_time_seconds": 5400},
		{"id": 2, "filename": "chess.gcode.3mf", "file_type": "gcode.3mf", "sliced_for_model": "P1S"},
		{"id": 3, "filename": "dragon.3mf", "file_type": "3mf"},
	}
	plates := []obj{{"index": 1, "name": "Pawns"}, {"index": 2, "name": "Kings"}}

	parts := strings.Split(strings.Trim(path, "/"), "/")
	switch {
	case path == "/library/files":
		return httpclienttest.JSON(files)
	case strings.HasPrefix(path, "/library/files/"):
		id, _ := strconv.Atoi(parts[2])
		if id < 1 || id > len(files) {
			return refuse(404, "File not found")
		}
		if len(parts) == 3 {
			return httpclienttest.JSON(files[id-1])
		}

		return httpclienttest.JSON(obj{"plates": plates[:min(id, 2)]})
	case path == "/queue/batches" && r.Method == http.MethodGet:
		found := []obj{}
		for i, batch := range b.batches {
			if batch.ref == query.Get("external_ref") && query.Get("external_source") == "slate" {
				found = append(found, batch.json(i+1))
			}
		}

		return httpclienttest.JSON(found)
	case path == "/queue/batches":
		data := r.Data()
		for _, batch := range b.batches {
			if batch.ref == data["external_ref"] {
				return refuse(409, "A batch with this reference exists")
			}
		}
		target := data["plates"].([]any)[0].(obj)["quantity_target"].(float64)
		b.batches = append(b.batches, &fakeBatch{ref: data["external_ref"].(string), status: "active", target: int(target)})

		return httpclienttest.JSON(b.batches[len(b.batches)-1].json(len(b.batches))).WithStatus(201)
	case path == "/queue/":
		if b.refuses != "" {
			return refuse(400, b.refuses)
		}
		data := r.Data()
		batch := b.batches[int(data["batch_id"].(float64))-1]
		batch.queued = data
		batch.pending += int(data["quantity"].(float64))

		return httpclienttest.JSON(obj{"id": 1})
	}

	id, _ := strconv.Atoi(parts[2])
	if id < 1 || id > len(b.batches) {
		return refuse(404, "Batch not found")
	}
	batch := b.batches[id-1]

	switch {
	case r.Method == http.MethodDelete:
		batch.status, batch.removed, batch.pending = "cancelled", batch.removed+batch.pending, 0
	case parts[len(parts)-1] == "dispatch":
		batch.pending += batch.remaining()
	}

	return httpclienttest.JSON(batch.json(id))
}

func (b *fakeBatch) remaining() int { return max(b.target-b.pending-b.printing-b.completed, 0) }

func (b *fakeBatch) json(id int) obj {
	return obj{
		"id": id, "status": b.status, "external_ref": b.ref, "pending_count": b.pending, "printing_count": b.printing, "completed_count": b.completed,
		"failed_count": b.failed, "cancelled_count": b.removed, "skipped_count": 0, "remaining_count": b.remaining(),
	}
}

// printed adds something that is made to order from file 1, so that three of it
// need two prints.
func printed(t testing.TB, client *laraveltest.Client) models.Variant {
	t.Helper()
	ctx := client.Context()

	dragon := sell(t, ctx, "Dragon", 1000, 0)
	must(t, model.Update(ctx, &dragon, db.Values{"track_inventory": false}))
	must(t, prints.Choose(ctx, 0, prints.Choice{VariantID: dragon.ID, FileID: 1, Makes: 2, Needs: 1}))

	return dragon
}

// buy pays for things, and lets Slate handle the news.
func buy(t testing.TB, client *laraveltest.Client, variantID, quantity int64) models.Order {
	t.Helper()
	ctx := client.Context()

	enable(t, ctx, "test_payments", nil)
	flatRate(t, ctx, 500)
	pay(client, place(t, client, newCart(t, client, variantID, quantity), 1000*quantity+500), "yes")
	client.Get("/checkout/orders/" + onlyOrder(t, ctx).Token).AssertOK()
	deliver(t, client)

	return onlyOrder(t, ctx)
}

func deliver(t testing.TB, client *laraveltest.Client) {
	t.Helper()

	for {
		n, err := outbox.DeliverDue(client.Context())
		must(t, err)
		if n == 0 {
			return
		}
	}
}

func jobsOf(t testing.TB, client *laraveltest.Client) []models.PrintJob {
	t.Helper()

	jobs, err := model.Query[models.PrintJob]().OrderBy("id").Get(client.Context())
	must(t, err)

	return jobs
}

func onlyJob(t testing.TB, client *laraveltest.Client, status string) models.PrintJob {
	t.Helper()

	jobs := jobsOf(t, client)
	if len(jobs) != 1 || jobs[0].Status != status {
		t.Fatalf("not one %s job: %+v", status, jobs)
	}

	return jobs[0]
}

func TestAPaidOrderGoesToThePrintQueue(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	bambuddy := newBambuddy(t, client)
	order := buy(t, client, printed(t, client).ID, 3)

	must(t, prints.Plan(ctx, order.ID))
	onlyJob(t, client, models.PrintWaiting)

	must(t, prints.Work(ctx))
	must(t, prints.Work(ctx))
	if job := onlyJob(t, client, models.PrintQueued); job.Prints != 2 || job.Printed != 0 {
		t.Fatalf("job: %+v", job)
	}
	if len(bambuddy.batches) != 1 || bambuddy.batches[0].pending != 2 {
		t.Fatalf("batches: %+v", bambuddy.batches)
	}
	queued := bambuddy.batches[0].queued
	if queued["label"] != order.Number || queued["manual_start"] != true || queued["target_model"] != "X1C" || queued["library_file_id"] != 1.0 {
		t.Fatalf("queued: %v", queued)
	}

	bambuddy.batches[0].pending, bambuddy.batches[0].printing, bambuddy.batches[0].completed = 0, 1, 1
	must(t, prints.Work(ctx))
	staff := signIn(client, models.RoleFulfillment)
	staff.Get("/admin/prints").AssertOK().AssertInertia("Admin/Prints/Index").AssertPropCount("orders", 1).
		AssertProp("orders.0.number", order.Number).AssertProp("orders.0.jobs.0.title", "Dragon").
		AssertProp("orders.0.jobs.0.printing", 1).AssertProp("orders.0.jobs.0.printed", 1)

	bambuddy.batches[0].printing, bambuddy.batches[0].completed = 0, 2
	must(t, prints.Work(ctx))
	onlyJob(t, client, models.PrintPrinted)
	staff.Get("/admin/orders/"+text(order.ID)).AssertProp("prints.jobs.0.status", "printed").AssertProp("prints.printable", false)
}

func TestPrintsCanStartByThemselves(t *testing.T) {
	client := tests.New(t)
	bambuddy := newBambuddy(t, client)
	enable(t, client.Context(), "bambuddy", module.Settings{"address": "http://printers.test/", "key": bambuddyKey, "start": "true"})
	buy(t, client, printed(t, client).ID, 1)

	must(t, prints.Work(client.Context()))
	if bambuddy.batches[0].queued["manual_start"] != false {
		t.Fatalf("queued: %v", bambuddy.batches[0].queued)
	}
}

func TestLostAnswersPrintNothingTwice(t *testing.T) {
	for _, path := range []string{"/queue/batches", "/queue/"} {
		t.Run(path, func(t *testing.T) {
			client := tests.New(t)
			ctx := client.Context()
			bambuddy := newBambuddy(t, client)
			buy(t, client, printed(t, client).ID, 3)

			bambuddy.silent = path
			must(t, prints.Work(ctx))
			if job := onlyJob(t, client, models.PrintWaiting); !strings.Contains(job.Problem, "keeps trying") {
				t.Fatalf("problem: %s", job.Problem)
			}

			must(t, prints.Work(ctx))
			if job := onlyJob(t, client, models.PrintQueued); job.Problem != "" {
				t.Fatalf("problem: %s", job.Problem)
			}
			if len(bambuddy.batches) != 1 || bambuddy.batches[0].pending != 2 {
				t.Fatalf("batches: %+v", bambuddy.batches[0])
			}
		})
	}
}

func TestCountedStockIsNotPrinted(t *testing.T) {
	client := tests.New(t)
	newBambuddy(t, client)
	shirt := sell(t, client.Context(), "Shirt", 1000, 5)
	must(t, prints.Choose(client.Context(), 0, prints.Choice{VariantID: shirt.ID, FileID: 1, Makes: 1, Needs: 1}))
	order := buy(t, client, shirt.ID, 1)

	if jobs := jobsOf(t, client); len(jobs) != 0 {
		t.Fatalf("jobs: %+v", jobs)
	}
	signIn(client, models.RoleManager).Get("/admin/orders/"+text(order.ID)).AssertProp("prints.on", true).AssertProp("prints.printable", false)
}

func TestPersonalizedPrintsWaitForAPerson(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	bambuddy := newBambuddy(t, client)
	order := buy(t, client, printed(t, client).ID, 1)
	_, err := db.Exec(ctx, "delete from print_jobs")
	must(t, err)
	_, err = db.Exec(ctx, `update order_items set properties = '[{"name": "Name", "value": "Ada"}]'`)
	must(t, err)

	staff := signIn(client, models.RoleFulfillment).WithoutRedirects()
	staff.Get("/admin/orders/"+text(order.ID)).AssertProp("prints.printable", true)
	staff.PostJSON("/admin/orders/"+text(order.ID)+"/prints", obj{}).AssertFound()
	must(t, prints.Work(ctx))
	job := onlyJob(t, client, models.PrintHeld)
	if len(bambuddy.batches) != 0 {
		t.Fatal("it was printed already")
	}
	staff.Get("/admin/prints").AssertProp("orders.0.jobs.0.properties.0.value", "Ada")

	staff.PostJSON("/admin/prints/"+text(job.ID)+"/retries", obj{}).AssertFound()
	must(t, prints.Work(ctx))
	onlyJob(t, client, models.PrintQueued)
}

func TestFailedPrintsAskForHelp(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	bambuddy := newBambuddy(t, client)
	buy(t, client, printed(t, client).ID, 3)
	must(t, prints.Work(ctx))

	batch := bambuddy.batches[0]
	batch.pending, batch.completed, batch.failed = 0, 1, 1
	must(t, prints.Work(ctx))
	job := onlyJob(t, client, models.PrintFailed)
	if job.Printed != 1 || job.Problem != "A print failed or was canceled." || onlyOrder(t, ctx).Attention == "" {
		t.Fatalf("job: %+v", job)
	}

	staff := signIn(client, models.RoleFulfillment).WithoutRedirects()
	staff.PostJSON("/admin/prints/"+text(job.ID)+"/retries", obj{}).AssertFound()
	if got := onlyOrder(t, ctx).Attention; got != "" {
		t.Fatalf("attention: %s", got)
	}
	must(t, prints.Work(ctx))
	onlyJob(t, client, models.PrintQueued)
	if len(bambuddy.batches) != 1 || batch.pending != 1 {
		t.Fatalf("batch: %+v", batch)
	}
}

func TestPrintsThatAreGoneFromBambuddyStartOver(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	bambuddy := newBambuddy(t, client)
	buy(t, client, printed(t, client).ID, 6)
	must(t, prints.Work(ctx))

	batch := bambuddy.batches[0]
	batch.status, batch.pending, batch.completed, batch.removed = "cancelled", 0, 1, 2
	must(t, prints.Work(ctx))
	job := onlyJob(t, client, models.PrintFailed)

	must(t, prints.Retry(ctx, job.ID))
	must(t, prints.Work(ctx))
	if len(bambuddy.batches) != 2 || bambuddy.batches[1].pending != 2 {
		t.Fatalf("batches: %+v", bambuddy.batches)
	}

	bambuddy.batches[1].pending, bambuddy.batches[1].completed = 0, 2
	must(t, prints.Work(ctx))
	if job := onlyJob(t, client, models.PrintPrinted); job.Printed != 3 {
		t.Fatalf("job: %+v", job)
	}
}

func TestARefusedPrintCanUseAnotherFile(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	bambuddy := newBambuddy(t, client)
	buy(t, client, printed(t, client).ID, 2)

	bambuddy.refuses = "No active printers for model X1C"
	must(t, prints.Work(ctx))
	job := onlyJob(t, client, models.PrintFailed)
	if job.Problem != bambuddy.refuses || onlyOrder(t, ctx).Attention == "" || bambuddy.batches[0].status != "cancelled" {
		t.Fatalf("job: %+v", job)
	}

	bambuddy.refuses = ""
	file, err := model.Query[models.PrintFile]().First(ctx)
	must(t, err)
	must(t, prints.Choose(ctx, file.ID, prints.Choice{VariantID: file.VariantID, FileID: 2, Plate: 2, Makes: 1, Needs: 1}))
	must(t, prints.Retry(ctx, job.ID))
	must(t, prints.Work(ctx))
	onlyJob(t, client, models.PrintQueued)
	if queued := bambuddy.batches[1].queued; queued["library_file_id"] != 2.0 || queued["plate_id"] != 2.0 || queued["target_model"] != "P1S" || queued["quantity"] != 2.0 {
		t.Fatalf("queued: %v", queued)
	}
}

func TestACanceledOrderLeavesThePrintQueue(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	bambuddy := newBambuddy(t, client)
	order := buy(t, client, printed(t, client).ID, 3)
	must(t, prints.Work(ctx))
	bambuddy.batches[0].pending, bambuddy.batches[0].printing = 1, 1

	signIn(client, models.RoleManager).WithoutRedirects().PostJSON("/admin/orders/"+text(order.ID)+"/cancel", obj{}).AssertFound()
	deliver(t, client)
	bambuddy.down = true
	must(t, prints.Work(ctx))
	onlyJob(t, client, models.PrintCanceling)

	bambuddy.down = false
	must(t, prints.Work(ctx))
	job := onlyJob(t, client, models.PrintCanceled)
	if batch := bambuddy.batches[0]; batch.pending != 0 || batch.printing != 1 {
		t.Fatalf("batch: %+v", batch)
	}
	signIn(client, models.RoleFulfillment).PostJSON("/admin/prints/"+text(job.ID)+"/retries", obj{}).AssertInvalid("job")
}

func TestStaffKeepSomethingFromPrinting(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	bambuddy := newBambuddy(t, client)
	order := buy(t, client, printed(t, client).ID, 1)
	must(t, prints.Work(ctx))

	staff := signIn(client, models.RoleFulfillment).WithoutRedirects()
	staff.DeleteJSON("/admin/prints/"+text(onlyJob(t, client, models.PrintQueued).ID), obj{}).AssertFound()
	must(t, prints.Work(ctx))
	job := onlyJob(t, client, models.PrintCanceled)
	if bambuddy.batches[0].status != "cancelled" {
		t.Fatal("it is still in the queue")
	}

	must(t, prints.Plan(ctx, order.ID))
	onlyJob(t, client, models.PrintCanceled)

	staff.PostJSON("/admin/prints/"+text(job.ID)+"/retries", obj{}).AssertFound()
	must(t, prints.Work(ctx))
	onlyJob(t, client, models.PrintQueued)
}

func TestManagersChoosePrintFiles(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	newBambuddy(t, client)
	chess := sell(t, ctx, "Chess set", 1000, 0)
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	manager.Get("/admin/print-files/library?search=DRAGON").AssertOK().AssertJSONCount("data", 1).AssertJSONPath("data.0.printer", "X1C")
	manager.Get("/admin/print-files/library/2").AssertOK().AssertJSONCount("plates", 2)
	manager.Get("/admin/print-files/library/9").AssertInvalid("file_id")

	choice := func(change obj) obj {
		form := obj{"variant_id": chess.ID, "file_id": 2, "plate": 1, "makes": 8, "needs": 16}
		for key, value := range change {
			form[key] = value
		}

		return form
	}
	for field, change := range map[string]obj{
		"variant_id": {"variant_id": 0}, "file_id": {"file_id": 9}, "plate": {"plate": 0}, "makes": {"makes": 0}, "needs": {"needs": 0},
	} {
		manager.PostJSON("/admin/print-files", choice(change)).AssertInvalid(field)
	}
	manager.PostJSON("/admin/print-files", choice(obj{"file_id": 3})).AssertInvalid("file_id")
	manager.PostJSON("/admin/print-files", choice(nil)).AssertFound()
	manager.PostJSON("/admin/print-files", choice(nil)).AssertInvalid("file_id")
	manager.PostJSON("/admin/print-files", choice(obj{"plate": 2, "makes": 1, "needs": 2})).AssertFound()

	manager.Get("/admin/print-files?search=chess").AssertInertia("Admin/Prints/Files").AssertPropCount("files.data", 2).
		AssertProp("files.data.0.plate_name", "Pawns").AssertProp("files.data.0.variant.product.title", "Chess set")

	file, err := model.Query[models.PrintFile]().OrderBy("id").First(ctx)
	must(t, err)
	manager.PutJSON("/admin/print-files/"+text(file.ID), choice(obj{"makes": 4})).AssertFound()
	if file, err = model.Query[models.PrintFile]().OrderBy("id").First(ctx); err != nil || file.Prints(3) != 12 {
		t.Fatalf("file: %+v, %v", file, err)
	}
	manager.DeleteJSON("/admin/print-files/"+text(file.ID), obj{}).AssertFound()
	manager.Get("/admin/print-files").AssertPropCount("files.data", 1)

	signIn(client, models.RoleFulfillment).Get("/admin/print-files").AssertForbidden()
}

func TestBambuddyIsCheckedBeforeItIsSwitchedOn(t *testing.T) {
	client := tests.New(t)
	bambuddy := newBambuddy(t, client)
	must(t, module.From(client.Context()).Configure(client.Context(), "bambuddy", false, nil))
	signIn(client, models.RoleFulfillment).Get("/admin/prints").AssertNotFound()
	owner := signIn(client, models.RoleOwner).WithoutRedirects()

	form := func(address, key string) obj {
		return obj{"enabled": true, "values": obj{"address": address, "key": key}}
	}
	owner.PutJSON("/admin/modules/bambuddy", form("printers.test", bambuddyKey)).AssertInvalid("address")
	owner.PutJSON("/admin/modules/bambuddy", form("http://printers.test", "wrong")).AssertInvalid("key")
	bambuddy.version = "1.2.5"
	owner.PutJSON("/admin/modules/bambuddy", form("http://printers.test", bambuddyKey)).AssertInvalid("address")
	bambuddy.version = "1.2.6b1"
	owner.PutJSON("/admin/modules/bambuddy", form("http://printers.test", bambuddyKey)).AssertFound()
	owner.Get("/admin/prints").AssertOK().AssertProp("has_files", false)
}
