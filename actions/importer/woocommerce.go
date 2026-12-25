package importer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/redirects"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/woocommerce"
)

const (
	WooCommerce = "woocommerce"

	Coupons = "coupons"
	Reviews = "reviews"

	// An import is taken over when its server wasn't heard of for this long...
	abandonedAfter = 5 * time.Minute
	// ...but one that keeps stopping servers isn't tried forever.
	maxAttempts = 3
	// namesInNote is how many names a note about many things lists.
	namesInNote = 5
)

// WooCommerceParts can be imported from a WooCommerce store.
var WooCommerceParts = []string{Products, Customers, Orders, Coupons, Reviews}

// Problem is something that whoever starts an import has to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Source is a WooCommerce store, a key for it, and what to import from it.
type Source struct {
	Site   string
	Key    string
	Secret string
	Parts  []string
}

func (s Source) client(ctx context.Context) woocommerce.Client {
	return woocommerce.Client{
		Site: s.Site, Key: s.Key, Secret: s.Secret, Public: store.From(ctx).Production,
	}
}

// check finds out whether Slate can read the store before the work starts.
func (s Source) check(ctx context.Context) error {
	if len(s.Parts) == 0 {
		return &Problem{"parts", "Choose what to import."}
	}

	var currency struct {
		Value string `json:"value"`
	}

	_, err := s.client(ctx).Do(ctx, http.MethodGet, "/settings/general/woocommerce_currency", nil, nil, &currency)
	if errors.Is(err, woocommerce.ErrAccess) {
		return &Problem{"key", "WooCommerce refused this key. Check that you copied the key and its secret completely, and that an administrator or shop manager made it."}
	}
	if err != nil {
		return &Problem{"site", err.Error()}
	}

	if own := store.From(ctx).Currency; currency.Value != own {
		return &Problem{"site", fmt.Sprintf("This store sells in %s, and Slate in %s. Slate can't convert prices, so set STORE_CURRENCY to %s before you add products.", currency.Value, own, currency.Value)}
	}

	return nil
}

// Queue checks the store and lets the server import it in the background.
func Queue(ctx context.Context, source Source) (models.Import, error) {
	if err := source.check(ctx); err != nil {
		return models.Import{}, err
	}

	busy, err := model.Query[models.Import]().WhereIn("status", []string{models.ImportWaiting, models.ImportRunning}).Exists(ctx)
	if err != nil {
		return models.Import{}, err
	}
	if busy {
		return models.Import{}, &Problem{"site", "Another import is still running. Wait until it's done."}
	}

	return add(ctx, source, models.ImportWaiting)
}

// RunWooCommerce imports a store right away.
func RunWooCommerce(ctx context.Context, source Source) (models.Import, error) {
	if err := source.check(ctx); err != nil {
		return models.Import{}, err
	}

	record, err := add(ctx, source, models.ImportRunning)
	if err != nil {
		return record, err
	}

	return perform(ctx, record)
}

func add(ctx context.Context, source Source, status string) (models.Import, error) {
	record := models.Import{
		StoreID: store.From(ctx).ID, Kind: WooCommerce, Filename: source.Site, Status: status, Problems: db.NewJSON([]string{}), Parts: db.NewJSON(source.Parts),
		Credentials: new(crypt.NewEncrypted(map[string]string{"key": source.Key, "secret": source.Secret})),
	}

	if status == models.ImportRunning {
		record.SeenAt = new(date.Now(ctx))
	}

	return record, model.Create(ctx, &record)
}

// Work runs an import that waits, or that a stopped server left behind.
func Work(ctx context.Context) error {
	now := date.Now(ctx)

	record, err := model.Query[models.Import]().
		WhereRaw("(status = ? or status = ? and seen_at < ?)", models.ImportWaiting, models.ImportRunning, now.Add(-abandonedAfter)).
		OrderBy("id").First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	// Another server may have taken it in the meantime...
	taken, err := db.Exec(ctx, "update imports set status = ?, seen_at = ?, attempts = attempts + 1 where id = ? and attempts = ?",
		models.ImportRunning, now, record.ID, record.Attempts)
	if err != nil {
		return err
	}
	if count, err := taken.RowsAffected(); err != nil || count == 0 {
		return err
	}

	if record, err = model.Find[models.Import](ctx, record.ID); err != nil {
		return err
	}

	_, err = perform(ctx, record)

	return err
}

// Backlog counts the imports that wait or run. A failed one is only news for a
// day, because nobody can clear it from the list.
func Backlog(ctx context.Context) (monitor.Counts, error) {
	return db.SelectOne[monitor.Counts](ctx, `
		select count(*) filter (where status = ?) as waiting, count(*) filter (where status = ?) as running,
			count(*) filter (where status = ? and updated_at > ?) as failed, min(created_at) filter (where status = ?) as oldest
		from imports`,
		models.ImportWaiting, models.ImportRunning, models.ImportFailed, date.Now(ctx).AddDate(0, 0, -1), models.ImportWaiting)
}

func perform(ctx context.Context, record models.Import) (models.Import, error) {
	w := &wooImport{job: job{record}, notes: map[string][]string{}}
	w.Created, w.Updated, w.Skipped, w.Problems = 0, 0, 0, db.NewJSON([]string{})

	ctx, err := store.On(ctx, record.StoreID)
	if err != nil {
		return record, err
	}

	if record.Attempts > maxAttempts {
		err = errors.New("the server stopped several times during this import")
	} else {
		err = w.run(ctx)
	}

	// Stopping the server isn't a failure: the next one starts over...
	if ctx.Err() != nil && record.Attempts > 0 {
		w.Status, w.Step = models.ImportWaiting, ""

		return w.Import, model.Save(context.WithoutCancel(ctx), &w.Import)
	}

	w.Problems.V = append(w.summary(), w.Problems.V...)
	w.Status, w.Step, w.Credentials = models.ImportFinished, "", nil

	if err != nil {
		w.Status, w.Error = models.ImportFailed, explain(err)
	}

	return w.Import, errors.Join(err, model.Save(context.WithoutCancel(ctx), &w.Import))
}

func explain(err error) string {
	if refused, ok := errors.AsType[*woocommerce.Error](err); ok {
		return refused.Message
	}

	if errors.Is(err, woocommerce.ErrAccess) {
		return "WooCommerce refused access to a part of the store. The key needs read permission and has to belong to an administrator or shop manager."
	}

	return "The import stopped: " + err.Error() + ". What came before was imported, and you can start again."
}

// wooImport is one import from a WooCommerce store. It reads the API, because
// WooCommerce's own CSV export only has products.
type wooImport struct {
	job
	client woocommerce.Client
	// notes has the names of what each of the remarks is about.
	notes   map[string][]string
	remarks []string
	// grams is what one unit of the store's weights is.
	grams float64
}

func (w *wooImport) run(ctx context.Context) error {
	w.client = Source{Site: w.Filename, Key: w.Credentials.Value["key"], Secret: w.Credentials.Value["secret"]}.client(ctx)
	w.client.Patience = []time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second}

	for _, part := range []struct {
		name string
		run  func(context.Context) error
	}{
		{Products, w.products}, {Customers, w.customers}, {Orders, w.orders}, {Coupons, w.coupons}, {Reviews, w.reviews},
		// The files come last, because everything else works without them...
		{Products, w.images}, {Products, w.downloads},
	} {
		if !slices.Contains(w.Parts.V, part.name) {
			continue
		}

		if err := part.run(ctx); err != nil {
			return err
		}
	}

	return nil
}

// progress shows how far the import is, and that it is still running.
func (w *wooImport) progress(ctx context.Context, step string, done int) error {
	w.Step, w.SeenAt = step, new(date.Now(ctx))
	if done > 0 {
		w.Step = fmt.Sprintf("%s (%d so far)", step, done)
	}

	_, err := model.Query[models.Import]().WhereEq("id", w.ID).Update(ctx, db.Values{
		"step": w.Step, "seen_at": w.SeenAt, "created": w.Created, "updated": w.Updated, "skipped": w.Skipped,
	})

	return err
}

// each reads a whole list and passes on its items one by one.
func each[T any](ctx context.Context, w *wooImport, path, step string, query url.Values, use func(context.Context, T) error) error {
	if err := w.progress(ctx, step, 0); err != nil {
		return err
	}

	done := 0

	return woocommerce.All(ctx, w.client, path, query, func(found []T) error {
		for i, item := range found {
			if err := use(ctx, item); err != nil {
				return err
			}

			if done++; done%20 == 0 || i == len(found)-1 {
				if err := w.progress(ctx, step, done); err != nil {
					return err
				}
			}
		}

		return nil
	})
}

func (w *wooImport) skip(name, reason string) {
	w.Skipped++

	if len(w.Problems.V) < maxProblems {
		w.Problems.V = append(w.Problems.V, name+" was skipped: "+reason)
	}
}

// note collects remarks that are true of many things, so that a big store
// doesn't fill the list with the same one.
func (w *wooImport) note(remark, name string) {
	if !slices.Contains(w.remarks, remark) {
		w.remarks = append(w.remarks, remark)
	}

	if name != "" && !slices.Contains(w.notes[remark], name) {
		w.notes[remark] = append(w.notes[remark], name)
	}
}

func (w *wooImport) summary() []string {
	lines := make([]string, len(w.remarks))

	for i, remark := range w.remarks {
		names := w.notes[remark]
		if lines[i] = remark; len(names) == 0 {
			continue
		}

		lines[i] += " This is about " + strings.Join(names[:min(len(names), namesInNote)], ", ")
		if more := len(names) - namesInNote; more > 0 {
			lines[i] += fmt.Sprintf(" and %d more", more)
		}
		lines[i] += "."
	}

	return lines
}

func (w *wooImport) images(ctx context.Context) error {
	const step = "Copying images"
	if err := w.progress(ctx, step, 0); err != nil {
		return err
	}

	copied, err := catalog.CopyImages(ctx, func(copied int, address string, failure error) error {
		if failure != nil {
			w.note("Some images couldn't be copied, so they still come from the old site.", address)
		}

		return w.progress(ctx, step, copied)
	})
	if err != nil {
		return fmt.Errorf("after %d images: %w", copied, err)
	}

	return nil
}

func (w *wooImport) downloads(ctx context.Context) error {
	const step = "Copying files that customers download"
	if err := w.progress(ctx, step, 0); err != nil {
		return err
	}

	copied, err := catalog.CopyDownloads(ctx, func(copied int, name string, failure error) error {
		if failure != nil {
			w.note("Some files that customers download couldn't be copied, because WooCommerce usually protects them. Open the product in Slate and upload them.", name)
		}

		return w.progress(ctx, step, copied)
	})
	if err != nil {
		return fmt.Errorf("after %d files: %w", copied, err)
	}

	return nil
}

// moved redirects an address of the old store when Slate's differs.
func (w *wooImport) moved(ctx context.Context, from, to, name string) error {
	_, err := redirects.Put(ctx, redirects.Rule{From: from, To: to})
	if _, ok := errors.AsType[*redirects.Problem](err); ok {
		w.note("Slate's addresses only have letters, numbers and hyphens, so these addresses changed. Add a redirect for them.", name)

		return nil
	}
	if err != nil {
		return err
	}

	w.note("Slate's addresses only have letters, numbers and hyphens, so these addresses changed. Slate has redirects for them.", name)

	return nil
}

// plain turns a name that WordPress wrote for a web page, such as
// "Food &amp; drink", into text.
func plain(text string) string { return strings.TrimSpace(html.UnescapeString(text)) }

func plainNames(terms []woocommerce.Term) []string {
	names := make([]string, len(terms))
	for i, term := range terms {
		names[i] = plain(term.Name)
	}

	return names
}

// slugHandle reads a slug, which WordPress percent-encodes in other scripts.
func slugHandle(slug string) string {
	if decoded, err := url.PathUnescape(slug); err == nil {
		slug = decoded
	}

	return catalog.Handle(slug)
}

func amount(text, currency string) int64 {
	return connector.ParseAmount(connector.Money(text, currency))
}

func wooTime(text string) *time.Time {
	parsed, err := time.Parse("2006-01-02T15:04:05", text)
	if err != nil {
		return nil
	}

	return &parsed
}

// meta reads the first of the keys that has text.
func meta(values []woocommerce.Meta, keys ...string) string {
	for _, key := range keys {
		for _, value := range values {
			var text string
			if value.Key == key && json.Unmarshal(value.Value, &text) == nil && text != "" {
				return text
			}
		}
	}

	return ""
}
