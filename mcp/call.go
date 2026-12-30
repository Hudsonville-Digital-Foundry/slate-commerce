package mcp

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Admin answers requests to the admin's own addresses, for someone who is known
// already.
type Admin struct{ Pages web.Handler }

// caller is who an assistant works for, and where it reached the store.
type caller struct {
	user *models.User
	root string
	ip   string
}

// visit is one request to the admin.
type visit struct {
	method, path string
	query        url.Values
	body         any
	// store is the one that the visit is about, or 0 for the first.
	store int64
}

// answer is what came back from the admin.
type answer struct {
	status  int
	body    []byte
	message string
	// to is the page that a browser would go to next, or empty for the same one.
	to string
}

// nowhere is where a visit says it comes from, so that being sent back there means
// staying on the same page.
const nowhere = "/admin/assistants/visit"

type visitKey struct{}

type visiting struct {
	session *session.Session
	store   int64
}

// Quietly gives a visit a session of its own that nobody keeps.
var Quietly = web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
	if v, ok := r.Value(visitKey{}).(*visiting); ok {
		r.SetSession(v.session)
	}

	return next(r)
})

// AtTheirStore turns a visit away that names a store its person doesn't work on.
var AtTheirStore = web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
	if v, ok := r.Value(visitKey{}).(*visiting); ok && v.store != 0 && store.Managed(r).ID != v.store {
		return web.Invalid("store", "There's no store with this ID.")
	}

	return next(r)
})

// Pages is what a page of the admin needs to answer with its data alone.
var Pages = inertia.Middleware{Version: func(*web.Request) string { return "" }}

// open visits a page of the admin as a member of staff. It goes through the admin's
// own routes, so whatever they check, they check here too.
func (a Admin) open(ctx context.Context, who caller, v visit) (answer, error) {
	v.query = maps.Clone(v.query)
	if v.store != 0 && v.method == http.MethodGet {
		v.query.Set("store", strconv.FormatInt(v.store, 10))
	}

	var body []byte
	if v.body != nil {
		var err error
		if body, err = json.Marshal(v.body); err != nil {
			return answer{}, err
		}
	}

	here := &visiting{session: session.New("", nil), store: v.store}
	ctx = context.WithValue(auth.WithUser(ctx, who.user), visitKey{}, here)

	request, err := http.NewRequestWithContext(ctx, v.method, who.root+v.path+"?"+v.query.Encode(), bytes.NewReader(body))
	if err != nil {
		return answer{}, err
	}
	request.RemoteAddr = net.JoinHostPort(who.ip, "0")
	if strings.HasPrefix(who.root, "https:") {
		request.TLS = &tls.ConnectionState{}
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Referer", who.root+nowhere)
	if v.body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if v.method == http.MethodGet {
		request.Header.Set("X-Inertia", "true")
	} else if v.store != 0 {
		request.Header.Set("X-Store", strconv.FormatInt(v.store, 10))
	}

	recorder := httptest.NewRecorder()
	kernel := web.Kernel{
		Config: config.From(ctx), Handler: a.Pages, Logger: slog.Default(),
		Scope: func(r *web.Request) context.Context { return r.Context() },
	}
	kernel.ServeHTTP(recorder, request)

	found := answer{status: recorder.Code, body: recorder.Body.Bytes()}
	if flashed, ok := here.session.Value[map[string]string]("inertia.flash_data"); ok {
		_ = json.Unmarshal([]byte(flashed["success"]), &found.message)
	}
	if to, err := url.Parse(recorder.Header().Get("Location")); err == nil && to.Path != nowhere {
		found.to = to.Path
		if !strings.HasPrefix(to.Path, "/admin") || to.Host != "" && !strings.HasPrefix(to.String(), who.root+"/") {
			found.to = to.String()
		}
	}

	return found, nil
}

// refused turns an answer that isn't a success into words for the assistant.
func (a answer) refused() error {
	if a.status < 400 {
		return nil
	}

	var said struct {
		Message string              `json:"message"`
		Errors  map[string][]string `json:"errors"`
	}
	_ = json.Unmarshal(a.body, &said)

	switch {
	case a.status == http.StatusUnprocessableEntity:
		lines := []string{}
		for _, field := range slices.Sorted(maps.Keys(said.Errors)) {
			lines = append(lines, field+": "+strings.Join(said.Errors[field], " "))
		}

		return mistaken("%s", cmp.Or(strings.Join(lines, "\n"), said.Message, "Slate didn't accept this."))
	case a.status == http.StatusNotFound:
		return mistaken("There's nothing with this ID. It may be gone, or in a store that this person doesn't work on.")
	case a.status == http.StatusForbidden:
		message := "This person's role doesn't allow this. An owner can change that under Staff."
		if strings.HasPrefix(said.Message, "Set up") || strings.HasPrefix(said.Message, "The stores") {
			message = said.Message
		}

		return mistaken("%s", message)
	case a.status == http.StatusServiceUnavailable:
		return mistaken("%s", cmp.Or(said.Message, "This took too long. Look at what is there before you try again."))
	case a.status >= 500:
		return mistaken("Something went wrong in Slate, and its log says what. Look at what is there before you try again.")
	}

	return mistaken("%s", cmp.Or(said.Message, "Slate didn't accept this."))
}

// call does what a tool is for, and returns the answer as text.
func (a Admin) call(ctx context.Context, who caller, t *Tool, arguments map[string]any) (string, error) {
	arguments = maps.Clone(arguments)

	v := visit{method: t.method, path: "/admin" + strings.TrimSuffix(t.path, "/"), query: url.Values{}}
	if id, ok := arguments["store"].(float64); ok {
		v.store = int64(id)
	}
	delete(arguments, "store")

	if err := check(t.input, arguments); err != nil {
		return "", err
	}

	parts := map[string]string{}
	for _, parameter := range t.parameters {
		name := t.argument(parameter)
		parts[parameter] = plain(arguments[name])
		if parts[parameter] == "" {
			return "", mistaken("%s can't be empty.", name)
		}
		v.path = strings.ReplaceAll(v.path, "{"+parameter+"}", url.PathEscape(parts[parameter]))
		delete(arguments, name)
	}

	for _, name := range t.queries {
		if value, ok := arguments[name]; ok && value != nil {
			v.query.Set(name, plain(value))
		}
		delete(arguments, name)
	}

	if t.Refuses != nil {
		if err := t.Refuses(ctx, parts, arguments); err != nil {
			return "", err
		}
	}

	if t.method != http.MethodGet {
		body, err := a.body(ctx, who, t, v, parts, arguments)
		if err != nil {
			return "", err
		}
		v.body = body
	}

	found, err := a.open(ctx, who, v)
	if err != nil {
		return "", err
	}
	if err := found.refused(); err != nil {
		return "", err
	}

	return t.render(found)
}

func plain(value any) string {
	switch value := value.(type) {
	case string:
		return value
	case float64:
		return strconv.FormatInt(int64(value), 10)
	}

	return fmt.Sprint(value)
}

// body is what a tool sends: what the assistant said, on top of the record as it is
// for a tool that changes one.
func (a Admin) body(ctx context.Context, who caller, t *Tool, v visit, parts map[string]string, given map[string]any) (map[string]any, error) {
	body := given

	if t.From != "" {
		current, err := a.current(ctx, who, t, v, parts)
		if err != nil {
			return nil, err
		}

		fields := inputs[t.Route].Body["properties"].(map[string]any)
		kept := map[string]any{}
		for name, field := range fields {
			value, there := t.now(current, name)
			if !there {
				continue
			}
			if value, ok := fit(field.(map[string]any), value); ok {
				kept[name] = value
			}
		}
		body = merge(kept, given).(map[string]any)
	}

	for path, value := range t.Defaults {
		fill(body, path, value)
	}

	for _, path := range t.Needs {
		if lacks(body, path) {
			return nil, mistaken("%s is missing.", path)
		}
	}

	if t.method == http.MethodPut {
		var missing []string
		for _, name := range t.needed() {
			if _, ok := body[name]; !ok {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			return nil, mistaken("Send %s too. This replaces the whole record, so what is left out would be lost. Look up what it has now, and send that where nothing changes.", strings.Join(missing, ", "))
		}
	}

	if fields, ok := inputs[t.Route].Body["properties"].(map[string]any); ok && fields["key"] != nil {
		if _, ok := body["key"]; !ok {
			body["key"] = rand.Text()
		}
	}

	return body, nil
}

// now returns what a field of the form is at the moment.
func (t *Tool) now(record map[string]any, name string) (any, bool) {
	if path, ok := t.Called[name]; ok {
		return calledSo(record, path)
	}

	var rows []any
	for of, path := range t.Called {
		field, ok := strings.CutPrefix(of, name+"[].")
		if !ok {
			continue
		}

		found, there := calledSo(record, path)
		values, _ := found.([]any)
		if !there || rows != nil && len(values) != len(rows) {
			return nil, false
		}
		if rows == nil {
			rows = make([]any, len(values))
			for i := range rows {
				rows[i] = map[string]any{}
			}
		}
		for i, value := range values {
			rows[i].(map[string]any)[field] = value
		}
	}
	if rows != nil {
		// An ID of nothing is a record that is gone, such as an account that someone
		// removed.
		return slices.DeleteFunc(rows, func(row any) bool {
			id, has := row.(map[string]any)["id"]

			return has && id == nil
		}), true
	}

	value, there := record[name]

	return value, there
}

func calledSo(record map[string]any, called string) (any, bool) {
	path, as, _ := strings.Cut(called, " ")
	value, there := find(record, path)
	switch as {
	case "day":
		moment, _ := value.(string)
		value = moment[:min(len(moment), len(time.DateOnly))]
	case "set":
		value = value != nil
	}

	return value, there
}

// find returns what is at a path. A part that ends in [] has the rest of the path in
// each of its items.
func find(value any, path string) (any, bool) {
	name, rest, more := strings.Cut(path, ".")
	part, listed := strings.CutSuffix(name, "[]")
	value, there := asObject(value)[part]
	if !there || !more {
		return value, there
	}
	if value == nil {
		return nil, true
	}
	if !listed {
		return find(value, rest)
	}

	list, _ := value.([]any)
	found := make([]any, len(list))
	for i, item := range list {
		if found[i], there = find(item, rest); !there {
			return nil, false
		}
	}

	return found, true
}

// mostPages is how far a list is searched for a record.
const mostPages = 40

// current returns a record the way that its page shows it.
func (a Admin) current(ctx context.Context, who caller, t *Tool, v visit, parts map[string]string) (map[string]any, error) {
	path, at, _ := strings.Cut(t.From, " ")
	for name, value := range parts {
		path = strings.ReplaceAll(path, "{"+name+"}", url.PathEscape(value))
	}
	path, narrowed, _ := strings.Cut(path, "?")
	query, err := url.ParseQuery(narrowed)
	if err != nil {
		return nil, err
	}

	for page := 1; page <= mostPages; page++ {
		at := at
		query.Set("page", strconv.Itoa(page))
		found, err := a.open(ctx, who, visit{method: http.MethodGet, path: "/admin" + path, store: v.store, query: query})
		if err != nil {
			return nil, err
		}
		if err := found.refused(); err != nil {
			return nil, err
		}

		props, err := found.props()
		if err != nil {
			return nil, err
		}

		var value any = props
		there := true
		for at != "" {
			var name string
			name, at, _ = strings.Cut(at, ".")
			value, there = asObject(value)[name]
		}

		record, _ := value.(map[string]any)
		list, isList := value.([]any)
		if data, ok := record["data"].([]any); ok && record["current_page"] != nil {
			list, isList = data, true
		}
		if !isList {
			if value == nil && there {
				// Nobody has set this up yet, so there's nothing to keep.
				return map[string]any{}, nil
			}
			if record == nil {
				return nil, fmt.Errorf("mcp: %s finds no record at %s", t.Name, t.From)
			}

			record = maps.Clone(record)
			record["/"] = props

			return record, nil
		}

		id := parts[t.parameters[len(t.parameters)-1]]
		for _, item := range list {
			if item := asObject(item); item["id"] != nil && plain(item["id"]) == id {
				return item, nil
			}
		}

		if last, _ := record["last_page"].(float64); float64(page) >= last {
			break
		}
	}

	return nil, mistaken("There's nothing with this ID. It may be gone, or in another store.")
}

func (a answer) props() (map[string]any, error) {
	var page struct {
		Props map[string]any `json:"props"`
	}
	err := json.Unmarshal(a.body, &page)
	for _, forBrowsers := range []string{"errors", "flash", "head"} {
		delete(page.Props, forBrowsers)
	}

	return page.Props, err
}
