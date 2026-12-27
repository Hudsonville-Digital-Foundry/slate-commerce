package feature_test

import (
	"net/http"
	"net/url"
	"slices"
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
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const printagoKey = "pk_test"

type farmItem struct {
	id, order, sku, ref string
	quantity            int
	ignored             bool
}

type farmJob struct{ id, item, status string }

// fakePrintago plays a print farm in the cloud. It knows DRAGON and STAND, and
// makes one print for each unit.
type fakePrintago struct {
	*httpclienttest.Fake
	silent  string // A path that does its work, but whose answer gets lost.
	refuses string // Why an order can't be printed.
	down    bool
	orders  []obj
	items   []*farmItem
	jobs    []*farmJob
}

func newPrintago(t testing.TB, client *laraveltest.Client, start string) *fakePrintago {
	t.Helper()
	p := &fakePrintago{Fake: httpclienttest.New(client).PreventStrayRequests()}

	p.Respond("api.printago.io/*", httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
		address, err := url.Parse(r.URL)
		if err != nil || p.down {
			return httpclienttest.JSON(obj{}).WithStatus(502)
		}

		answer := p.answer(r, address.Path, address.Query())
		if p.silent != "" && r.Method != http.MethodGet && address.Path == p.silent {
			p.silent = ""

			return httpclienttest.JSON(obj{}).WithStatus(504)
		}

		return answer
	}))

	enable(t, client.Context(), "printago", module.Settings{"key": printagoKey, "start": start})

	return p
}

func (p *fakePrintago) answer(r *httpclienttest.Request, path string, query url.Values) httpclienttest.Answer {
	refuse := func(status int, reason string) httpclienttest.Answer {
		return httpclienttest.JSON(obj{"statusCode": status, "message": reason}).WithStatus(status)
	}
	if r.Header.Get("Authorization") != "ApiKey "+printagoKey {
		return refuse(401, "Unauthorized")
	}

	among := func(key string) func(string) bool {
		return func(id string) bool { return slices.Contains(strings.Split(query.Get(key), ","), id) }
	}
	data := r.Data()
	ids := func(key string) []string {
		var all []string
		list, _ := data[key].([]any)
		for _, id := range list {
			all = append(all, id.(string))
		}

		return all
	}

	switch r.Method + " " + path {
	case "GET /v1/skus":
		return httpclienttest.JSON([]obj{{"id": "s1", "sku": "DRAGON", "aliases": []string{"DRG"}}, {"id": "s2", "sku": "STAND", "aliases": nil}})
	case "GET /v1/orders":
		found := []obj{}
		for _, order := range p.orders {
			if among("id.in")(order["id"].(string)) {
				order["items"] = p.itemsOf(func(i *farmItem) bool { return i.order == order["id"] })
				found = append(found, order)
			}
		}

		return httpclienttest.JSON(found)
	case "GET /v1/order-items":
		return httpclienttest.JSON(p.itemsOf(func(i *farmItem) bool { return among("externalId.in")(i.ref) }))
	case "GET /v1/print-jobs":
		found := []obj{}
		for _, job := range p.jobs {
			if among("orderId.in")(p.item(job.item).order) {
				found = append(found, obj{"id": job.id, "orderItemId": job.item, "status": job.status})
			}
		}

		return httpclienttest.JSON(found)
	case "POST /v1/orders":
		order, ok := data["order"].(obj)
		if !ok {
			return refuse(400, "Validation failed")
		}
		id := "o" + strconv.Itoa(len(p.orders)+1)
		p.orders = append(p.orders, obj{"id": id, "status": "open", "orderNumber": order["orderNumber"], "externalUrl": order["externalUrl"]})
		for _, line := range data["items"].([]any) {
			line := line.(obj)
			p.items = append(p.items, &farmItem{
				"i" + strconv.Itoa(len(p.items)+1), id, line["sku"].(string), line["externalId"].(string), int(line["quantity"].(float64)), false,
			})
		}

		return httpclienttest.JSON(obj{"order": p.orders[len(p.orders)-1], "customer": nil, "items": p.itemsOf(func(i *farmItem) bool { return i.order == id })}).WithStatus(201)
	case "POST /v1/orders/print":
		if p.refuses != "" {
			return httpclienttest.JSON(obj{"errors": []string{p.refuses}}).WithStatus(201)
		}
		p.print(ids("orderIds")[0])

		return httpclienttest.JSON(obj{"errors": []string{}}).WithStatus(201)
	case "PATCH /v1/orders/batch/close":
		for _, order := range p.orders {
			if slices.Contains(ids("orderIds"), order["id"].(string)) {
				order["status"] = "closed"
			}
		}

		return httpclienttest.JSON(obj{"closed": []obj{}, "errors": []obj{}})
	case "PATCH /v1/print-jobs/cancel", "PATCH /v1/print-jobs/retry":
		if data["printJobIds"] == nil {
			return refuse(400, "Validation failed")
		}
		for _, job := range p.jobs {
			switch {
			case !slices.Contains(ids("printJobIds"), job.id):
			case strings.HasSuffix(path, "retry"):
				job.status = "pending"
			case job.status != "printing" || !slices.Contains(ids("unlessStarted"), job.id):
				job.status = "cancelled"
			}
		}

		return httpclienttest.JSON([]string{})
	}

	if id, ok := strings.CutPrefix(path, "/v1/orders/items/"); ok && r.Method == http.MethodPut {
		p.item(id).ignored = data["ignored"].(bool)

		return httpclienttest.JSON(obj{"id": id})
	}

	return refuse(404, "Not found")
}

// print adds what is missing of an order, as Print Order does.
func (p *fakePrintago) print(order string) {
	for _, item := range p.items {
		if item.order != order || item.ignored || slices.ContainsFunc(p.jobs, func(j *farmJob) bool { return j.item == item.id }) {
			continue
		}
		for range item.quantity {
			p.jobs = append(p.jobs, &farmJob{"j" + strconv.Itoa(len(p.jobs)+1), item.id, "pending"})
		}
	}
}

func (p *fakePrintago) set(statuses ...string) {
	for i, status := range statuses {
		p.jobs[i].status = status
	}
}

func (p *fakePrintago) item(id string) *farmItem {
	return p.items[slices.IndexFunc(p.items, func(i *farmItem) bool { return i.id == id })]
}

func (p *fakePrintago) itemsOf(want func(*farmItem) bool) []obj {
	found := []obj{}
	for _, item := range p.items {
		if want(item) {
			var sku any
			if strings.HasPrefix(item.sku, "DRAGON") || item.sku == "STAND" {
				sku = "s-" + item.sku
			}
			found = append(found, obj{"id": item.id, "orderId": item.order, "skuId": sku, "externalId": item.ref, "ignored": item.ignored, "quantity": item.quantity})
		}
	}

	return found
}

// farmed adds something that Printago makes to order.
func farmed(t testing.TB, client *laraveltest.Client, title, sku string) models.Variant {
	t.Helper()
	ctx := client.Context()

	variant := sell(t, ctx, title, 1000, 0)
	must(t, model.Update(ctx, &variant, db.Values{"track_inventory": false, "sku": sku}))
	must(t, prints.Choose(ctx, 0, prints.Choice{VariantID: variant.ID, Service: prints.Printago, SKU: sku}))

	return variant
}

func workOnPrintago(t testing.TB, client *laraveltest.Client) {
	t.Helper()
	must(t, prints.WorkOnPrintago(client.Context()))
}

func TestAPaidOrderWaitsInPrintago(t *testing.T) {
	client := tests.New(t)
	printago := newPrintago(t, client, "false")
	order := buy(t, client, farmed(t, client, "Dragon", "DRAGON-RED").ID, 3)

	workOnPrintago(t, client)
	workOnPrintago(t, client)
	if job := onlyJob(t, client, models.PrintQueued); job.Prints != 3 || job.Problem != "" {
		t.Fatalf("job: %+v", job)
	}
	if len(printago.orders) != 1 || len(printago.items) != 1 || len(printago.jobs) != 0 {
		t.Fatalf("orders: %v, jobs: %v", printago.orders, printago.jobs)
	}
	sent, address := printago.orders[0], printago.orders[0]["externalUrl"].(string)
	if sent["orderNumber"] != order.Number || !strings.HasSuffix(address, "/admin/orders/"+text(order.ID)) || printago.items[0].sku != "DRAGON-RED" {
		t.Fatalf("order: %v", sent)
	}

	// Someone chooses Print Order there...
	printago.print("o1")
	printago.set("completed", "printing")
	workOnPrintago(t, client)
	if job := onlyJob(t, client, models.PrintQueued); job.Printed != 1 || job.Printing != 1 || job.Prints != 3 {
		t.Fatalf("job: %+v", job)
	}

	printago.set("completed", "completed", "completed")
	workOnPrintago(t, client)
	onlyJob(t, client, models.PrintPrinted)
	signIn(client, models.RoleFulfillment).Get("/admin/prints").AssertOK().AssertProp("orders.0.jobs.0.service", "printago").
		AssertProp("services.0.name", "Printago")
	if printago.orders[0]["status"] != "open" {
		t.Fatal("it was closed before it was sent")
	}

	_, err := db.Exec(client.Context(), "update orders set status = 'completed'")
	must(t, err)
	workOnPrintago(t, client)
	if printago.orders[0]["status"] != "closed" {
		t.Fatal("it is still open")
	}
}

func TestLostAnswersOrderNothingTwiceInPrintago(t *testing.T) {
	for _, path := range []string{"/v1/orders", "/v1/orders/print"} {
		t.Run(path, func(t *testing.T) {
			client := tests.New(t)
			printago := newPrintago(t, client, "true")
			buy(t, client, farmed(t, client, "Dragon", "DRAGON").ID, 2)

			printago.silent = path
			workOnPrintago(t, client)
			if job := onlyJob(t, client, models.PrintWaiting); !strings.Contains(job.Problem, "keeps trying") {
				t.Fatalf("problem: %s", job.Problem)
			}

			workOnPrintago(t, client)
			if job := onlyJob(t, client, models.PrintQueued); job.Problem != "" {
				t.Fatalf("problem: %s", job.Problem)
			}
			if len(printago.orders) != 1 || len(printago.jobs) != 2 {
				t.Fatalf("orders: %v, jobs: %v", printago.orders, printago.jobs)
			}
		})
	}
}

func TestFailedPrintsInPrintagoAreTriedAgain(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	printago := newPrintago(t, client, "true")
	buy(t, client, farmed(t, client, "Dragon", "DRAGON").ID, 3)
	workOnPrintago(t, client)

	printago.set("completed", "failed", "pending")
	workOnPrintago(t, client)
	onlyJob(t, client, models.PrintQueued)

	printago.set("completed", "failed", "cancelled")
	workOnPrintago(t, client)
	job := onlyJob(t, client, models.PrintFailed)
	if job.Printed != 1 || job.Problem != "2 prints failed or were canceled." || onlyOrder(t, ctx).Attention == "" {
		t.Fatalf("job: %+v", job)
	}

	must(t, prints.Retry(ctx, job.ID))
	workOnPrintago(t, client)
	onlyJob(t, client, models.PrintQueued)
	if len(printago.jobs) != 3 || printago.jobs[0].status != "completed" || printago.jobs[1].status != "pending" || printago.jobs[2].status != "pending" {
		t.Fatalf("jobs: %v %v %v", *printago.jobs[0], *printago.jobs[1], *printago.jobs[2])
	}

	// Someone tries one again in Printago itself...
	printago.set("completed", "failed", "completed")
	workOnPrintago(t, client)
	onlyJob(t, client, models.PrintFailed)
	printago.set("completed", "printing", "completed")
	workOnPrintago(t, client)
	onlyJob(t, client, models.PrintQueued)
	if got := onlyOrder(t, ctx).Attention; got != "" {
		t.Fatalf("attention: %s", got)
	}
}

func TestPrintagoSaysWhyItPrintsNothing(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	printago := newPrintago(t, client, "true")
	dragon := farmed(t, client, "Dragon", "DRG-RED")
	buy(t, client, dragon.ID, 1)

	workOnPrintago(t, client)
	job := onlyJob(t, client, models.PrintFailed)
	if !strings.Contains(job.Problem, "DRG-RED") || !printago.items[0].ignored || printago.orders[0]["status"] != "closed" {
		t.Fatalf("job: %+v, item: %+v, order: %v", job, printago.items[0], printago.orders[0])
	}

	file, err := model.Query[models.PrintFile]().First(ctx)
	must(t, err)
	must(t, prints.Choose(ctx, file.ID, prints.Choice{VariantID: dragon.ID, Service: prints.Printago, SKU: "DRAGON-RED"}))
	must(t, prints.Retry(ctx, job.ID))
	printago.refuses = "No material is assigned."
	workOnPrintago(t, client)
	workOnPrintago(t, client)
	if job := onlyJob(t, client, models.PrintFailed); job.Problem != printago.refuses {
		t.Fatalf("job: %+v", job)
	}

	printago.refuses = ""
	must(t, prints.Retry(ctx, job.ID))
	workOnPrintago(t, client)
	onlyJob(t, client, models.PrintQueued)
	if len(printago.orders) != 2 || len(printago.jobs) != 1 {
		t.Fatalf("orders: %v, jobs: %v", printago.orders, printago.jobs)
	}

	printago.orders[1]["status"], printago.jobs = "closed", nil
	workOnPrintago(t, client)
	if job := onlyJob(t, client, models.PrintFailed); !strings.Contains(job.Problem, "closed in Printago") {
		t.Fatalf("job: %+v", job)
	}
}

func TestACanceledOrderLeavesPrintago(t *testing.T) {
	client := tests.New(t)
	printago := newPrintago(t, client, "true")
	order := buy(t, client, farmed(t, client, "Dragon", "DRAGON").ID, 3)
	workOnPrintago(t, client)
	printago.set("completed", "printing", "pending")

	signIn(client, models.RoleManager).WithoutRedirects().PostJSON("/admin/orders/"+text(order.ID)+"/cancel", obj{}).AssertFound()
	deliver(t, client)
	printago.down = true
	workOnPrintago(t, client)
	onlyJob(t, client, models.PrintCanceling)

	printago.down = false
	workOnPrintago(t, client)
	if job := onlyJob(t, client, models.PrintCanceled); job.Printed != 1 {
		t.Fatalf("job: %+v", job)
	}
	if printago.jobs[1].status != "printing" || printago.jobs[2].status != "cancelled" || !printago.items[0].ignored || printago.orders[0]["status"] != "closed" {
		t.Fatalf("jobs: %v %v, order: %v", *printago.jobs[1], *printago.jobs[2], printago.orders[0])
	}
}

func TestSKUsInPrintagoAreMatched(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	newPrintago(t, client, "false")
	for _, sku := range []string{"DRAGON", "DRG", "STAND-BLUE", "STANDARD", "stand", ""} {
		variant := sell(t, ctx, "Thing "+sku, 1000, 0)
		must(t, model.Update(ctx, &variant, db.Values{"track_inventory": false, "sku": sku}))
	}
	counted := sell(t, ctx, "Counted", 1000, 5)
	must(t, model.Update(ctx, &counted, db.Values{"sku": "STAND"}))

	manager := signIn(client, models.RoleManager).WithoutRedirects()
	manager.PostJSON("/admin/print-files/matches", obj{}).AssertFound()
	manager.PostJSON("/admin/print-files/matches", obj{}).AssertFound()
	files, err := model.Query[models.PrintFile]().OrderBy("id").Pluck[string](ctx, "file_name")
	must(t, err)
	if !slices.Equal(files, []string{"DRAGON", "DRG", "STAND-BLUE"}) {
		t.Fatalf("matched: %v", files)
	}

	form := func(sku string) obj { return obj{"variant_id": counted.ID, "service": "printago", "sku": sku} }
	manager.PostJSON("/admin/print-files", form("")).AssertInvalid("sku")
	manager.PostJSON("/admin/print-files", form("UNKNOWN")).AssertInvalid("sku")
	manager.PostJSON("/admin/print-files", form("STAND")).AssertFound()
	manager.PostJSON("/admin/print-files", form("DRAGON")).AssertInvalid("sku")
	manager.Get("/admin/print-files?search=stand-blue").AssertPropCount("files.data", 1).AssertProp("files.data.0.service", "printago")
}

func TestOnlyWhatIsSwitchedOnPrints(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	printago := newPrintago(t, client, "false")
	dragon := farmed(t, client, "Dragon", "DRAGON")
	must(t, model.Create(ctx, &models.PrintFile{VariantID: dragon.ID, Service: prints.Bambuddy, FileID: 1, FileName: "dragon.gcode.3mf", Makes: 1, Needs: 1}))
	buy(t, client, dragon.ID, 1)

	workOnPrintago(t, client)
	if job := onlyJob(t, client, models.PrintQueued); job.Service != prints.Printago || len(printago.orders) != 1 {
		t.Fatalf("job: %+v", job)
	}
}

func TestPrintagoIsCheckedBeforeItIsSwitchedOn(t *testing.T) {
	client := tests.New(t)
	printago := newPrintago(t, client, "false")
	must(t, module.From(client.Context()).Configure(client.Context(), "printago", false, nil))
	owner := signIn(client, models.RoleOwner).WithoutRedirects()
	owner.Get("/admin/prints").AssertNotFound()

	owner.PutJSON("/admin/modules/printago", obj{"enabled": true, "values": obj{"key": "wrong"}}).AssertInvalid("key")
	owner.PutJSON("/admin/modules/printago", obj{"enabled": true, "values": obj{"key": printagoKey}}).AssertFound()
	owner.Get("/admin/prints").AssertOK()
	if len(printago.orders) != 0 {
		t.Fatalf("checking the key added orders: %v", printago.orders)
	}
}
