// Package mcp lets AI assistants work with the store over the Model Context
// Protocol. Every tool is one address of the admin: calling it does what a person's
// browser would do there, with the same permissions, checks, and messages.
package mcp

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/mcp/describe"
)

//go:generate go run ./describe/write

//go:embed inputs.json
var inputsJSON []byte

// Tool is something that an assistant can do.
type Tool struct {
	// Name is the area and what it does there, such as orders_refund.
	Name  string
	Title string
	// Text says what it does and what comes of it.
	Text string
	// Route is the address in the admin, such as "PUT /orders/{order}".
	Route string

	// Reads is for what only looks something up without being a GET.
	Reads bool
	// Adds is for what makes something new and changes nothing that was there.
	Adds bool
	// Reaches is for what other people notice: customers who get an email, or anyone
	// who follows the store.
	Reaches bool

	// From is the page that has a record the way it is, and where on it, such as
	// "/discounts discounts". A list is searched for the ID in the route, so when it
	// leaves some out or can get long, ask for the one: "/parts?id={part} parts". What
	// a call leaves out then stays the way it is.
	From string
	// Called says where that page has a field under another name, by path, such as
	// "codes[].code" for codes. The word day after it takes the day of a moment, and
	// the word set takes whether there is anything. A list of records has a line for
	// each of their fields, such as "accounts[].id". What the page has next to the
	// record is under a slash, such as "/.guides[].id".
	Called map[string]string
	// Optional are the fields that may be missing when a record is replaced as a whole.
	Optional []string
	// Needs are the fields that have to be there, by path, although the admin itself
	// would take them for 0 or empty.
	Needs []string
	// Defaults are the values of fields that a call leaves out, by path, such as
	// "variants[].taxable".
	Defaults map[string]any

	// Pick are the parts of a page to answer with, or all of it when there are none.
	Pick []string
	// Fields says more about what the tool takes, by path.
	Fields map[string]string
	// Hide are the fields that assistants don't get, by path.
	Hide []string
	// Texts are the parts of the route that aren't numbers.
	Texts []string
	// Refuses says what is wrong with a call that the admin itself would take.
	Refuses func(ctx context.Context, parts map[string]string, given map[string]any) error

	method, path string
	input        Schema
	parameters   []string
	queries      []string
	guard        describe.Guard
}

type Schema = describe.Schema

var (
	inputs    map[string]describe.Input
	all       []*Tool
	byName    = map[string]*Tool{}
	parameter = regexp.MustCompile(`\{(\w+)\}`)
)

func init() {
	if err := json.Unmarshal(inputsJSON, &inputs); err != nil {
		panic(err)
	}

	for _, group := range [][]Tool{
		homeTools, orderTools, productTools, singleTools, customerTools, counterTools, repairTools, eventTools,
		marketingTools, websiteTools, reportTools, syncTools, setupTools,
	} {
		for _, tool := range group {
			tool.prepare()
			if byName[tool.Name] != nil {
				panic("mcp: two tools are called " + tool.Name)
			}
			all = append(all, &tool)
			byName[tool.Name] = &tool
		}
	}
}

// All returns every tool, in the order that assistants see them.
func All() []*Tool { return all }

// Changes reports whether a tool does more than look something up.
func (t *Tool) Changes() bool { return t.method != "GET" && !t.Reads }

// prepare works out what the tool takes from what its address takes.
func (t *Tool) prepare() {
	in, ok := inputs[t.Route]
	if !ok {
		panic("mcp: " + t.Name + " is for an address that inputs.json doesn't have, so run go generate ./mcp: " + t.Route)
	}

	t.method, t.path, _ = strings.Cut(t.Route, " ")
	t.guard = in.Guard

	properties := map[string]any{}
	var required []string

	for _, found := range parameter.FindAllStringSubmatch(t.path, -1) {
		name, kind := t.argument(found[1]), "integer"
		if slices.Contains(t.Texts, found[1]) {
			kind = "string"
		}
		t.parameters = append(t.parameters, found[1])
		properties[name] = Schema{"type": kind}
		required = append(required, name)
	}

	for _, part := range []Schema{in.Query, in.Body} {
		fields, _ := part["properties"].(map[string]any)
		for name, field := range fields {
			if _, taken := properties[name]; taken {
				panic("mcp: " + t.Name + " takes " + name + " twice")
			}
			properties[name] = field
		}
	}
	if fields, ok := in.Query["properties"].(map[string]any); ok {
		t.queries = slices.Collect(maps.Keys(fields))
	}

	// A record that is replaced takes everything about it. The answer to a call that
	// leaves something out says so, because only then is it clear what is missing.
	if t.method != "PUT" {
		needed, _ := in.Body["required"].([]any)
		for _, name := range needed {
			if name != "key" && t.Defaults[name.(string)] == nil && t.From == "" {
				required = append(required, name.(string))
			}
		}
	}

	for _, name := range t.Needs {
		if t.method != "PUT" && !strings.Contains(name, ".") && !slices.Contains(required, name) {
			required = append(required, name)
		}
	}

	t.input = Schema{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		t.input["required"] = required
	}

	// Slate makes up the keys that count a repeated click once.
	if key, ok := properties["key"].(map[string]any); ok && key != nil {
		delete(properties, "key")
	}
	for _, path := range t.Hide {
		holder, name := t.at(path)
		if _, ok := holder[name]; !ok {
			panic("mcp: " + t.Name + " hides " + path + ", which isn't there")
		}
		delete(holder, name)
	}
	for path, text := range t.Fields {
		holder, name := t.at(path)
		field, ok := holder[name]
		if !ok {
			panic("mcp: " + t.Name + " describes " + path + ", which isn't there")
		}
		described := cloned(field)
		described["description"] = text
		holder[name] = described
	}
	for _, path := range t.Needs {
		if holder, name := t.at(path); holder[name] == nil {
			panic("mcp: " + t.Name + " needs " + path + ", which isn't there")
		}
	}
}

func cloned(field any) Schema {
	switch field := field.(type) {
	case map[string]any:
		return maps.Clone(field)
	}

	return Schema{}
}

// at finds the schema that holds a field, by a path such as "variants[].price". It
// copies what it passes, because tools share the schemas of a form.
func (t *Tool) at(path string) (holder map[string]any, name string) {
	holder = t.input["properties"].(map[string]any)
	parts := strings.Split(path, ".")

	for _, part := range parts[:len(parts)-1] {
		part, list := strings.CutSuffix(part, "[]")
		next := cloned(holder[part])
		holder[part] = next
		if list {
			items := cloned(next["items"])
			next["items"] = items
			next = items
		}

		properties := maps.Clone(asObject(next["properties"]))
		if properties == nil {
			panic(fmt.Sprintf("mcp: %s has nothing at %s", t.Name, path))
		}
		next["properties"] = properties
		holder = properties
	}

	return holder, parts[len(parts)-1]
}

func asObject(v any) map[string]any {
	found, _ := v.(map[string]any)

	return found
}

// argument is what a part of the route is called in a call, such as order_id.
func (t *Tool) argument(parameter string) string {
	if slices.Contains(t.Texts, parameter) {
		return parameter
	}

	return parameter + "_id"
}

// allowed reports whether someone could use the tool at all, so that an assistant
// doesn't see what would only turn it away.
func (t *Tool) allowed(may *access.Access, desks []string, canChange bool) bool {
	if t.Changes() && !canChange {
		return false
	}

	all := make([]access.Permission, len(t.guard.All))
	for i, id := range t.guard.All {
		all[i] = access.Permission(id)
	}
	if !may.Can(all...) {
		return false
	}

	one := make([]access.Permission, len(t.guard.Any))
	for i, id := range t.guard.Any {
		one[i] = access.Permission(id)
	}
	if len(one) > 0 && !may.CanAny(one...) {
		return false
	}

	return !slices.ContainsFunc(t.guard.Desks, func(desk string) bool { return !slices.Contains(desks, desk) })
}

// storeField lets an assistant say which store it means, when there are several.
var storeField = Schema{"type": "integer", "description": "The store to work on, by its ID. Without it, that's the first one."}

// describe is the tool the way that assistants see it.
func (t *Tool) describe(severalStores bool) map[string]any {
	input := t.input
	if severalStores {
		input = maps.Clone(input)
		properties := maps.Clone(input["properties"].(map[string]any))
		properties["store"] = storeField
		input["properties"] = properties
	}

	hints := map[string]any{"title": t.Title, "readOnlyHint": !t.Changes(), "openWorldHint": t.Reaches}
	if t.Changes() {
		hints["destructiveHint"] = !t.Adds
		hints["idempotentHint"] = t.method == "PUT" || t.method == "DELETE"
	}

	return map[string]any{"name": t.Name, "title": t.Title, "description": t.description(), "inputSchema": input, "annotations": hints}
}

func (t *Tool) description() string {
	switch {
	case t.method == "PUT" && t.From != "":
		return t.Text + " What you leave out stays the way it is."
	case t.method == "PUT" && len(t.needed()) > 1:
		return t.Text + " This replaces everything that the tool takes, so send all of it."
	}

	return t.Text
}

// needed are the fields that a record that is replaced as a whole can't do without.
func (t *Tool) needed() []string {
	var names []string
	for name := range t.input["properties"].(map[string]any) {
		isPart := slices.ContainsFunc(t.parameters, func(p string) bool { return t.argument(p) == name })
		if !isPart && name != "key" && !slices.Contains(t.Optional, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)

	return names
}
