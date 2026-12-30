// Package describe reads the admin's source to find out what each of its
// addresses takes, so that nobody has to keep a second list of every form. It
// only runs while Slate is built and tested. The server has the result with it.
package describe

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

const module = "github.com/hudsonville-digital-foundry/slate-commerce"

// Schema is the part of JSON Schema that a form needs.
type Schema = map[string]any

// Input is what one address of the admin takes.
type Input struct {
	Query Schema `json:"query,omitempty"`
	Body  Schema `json:"body,omitempty"`
	Guard
}

// Guard is what someone needs to use an address: all of some permissions, one of
// some others, and the modules behind it. The address itself checks them. This is
// for leaving out what someone couldn't use anyway.
type Guard struct {
	All   []string `json:"all,omitempty"`
	Any   []string `json:"any,omitempty"`
	Desks []string `json:"desks,omitempty"`
}

type pkg struct {
	path    string
	files   []*ast.File
	types   map[string]*ast.TypeSpec
	docs    map[string]string
	funcs   map[string]*ast.FuncDecl
	values  map[string]ast.Expr
	imports map[*ast.File]map[string]string
	within  map[ast.Node]*ast.File
}

type reader struct {
	root     string
	packages map[string]*pkg
	problems []string
}

// Read returns the inputs by method and address, such as "PUT /orders/{order}".
// The root is the folder with go.mod.
func Read(root string) (map[string]Input, error) {
	rd := &reader{root: root, packages: map[string]*pkg{}}

	routes, err := rd.load(module + "/routes")
	if err != nil {
		return nil, err
	}

	found := map[string]Input{}
	for _, file := range routes.files {
		guards := rd.guards(routes, file)
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 2 {
				return true
			}

			method, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !slices.Contains([]string{"Get", "Post", "Put", "Delete"}, method.Sel.Name) {
				return true
			}

			address, isText := call.Args[0].(*ast.BasicLit)
			handler, isHandler := call.Args[1].(*ast.SelectorExpr)
			if !isText || !isHandler {
				return true
			}

			from, ok := handler.X.(*ast.Ident)
			if !ok {
				return true
			}

			path := routes.imports[file][from.Name]
			if !strings.Contains(path, "/handlers/admin/") {
				return true
			}

			uri, _ := strconv.Unquote(address.Value)

			p, loadErr := rd.load(path)
			if loadErr != nil {
				err = loadErr

				return false
			}

			in := Input{Guard: guards[call]}
			rd.follow(p, handler.Sel.Name, &in, map[string]bool{})
			found[strings.ToUpper(method.Sel.Name)+" "+uri] = in

			return true
		})
	}
	if err != nil {
		return nil, err
	}
	if len(rd.problems) > 0 {
		return nil, fmt.Errorf("these forms could not be read: %s", strings.Join(rd.problems, "; "))
	}

	return found, nil
}

// guards finds what stands in front of each address: the middleware of the variable
// that the address is added to.
func (rd *reader) guards(p *pkg, file *ast.File) map[*ast.CallExpr]Guard {
	found := map[*ast.CallExpr]Guard{}

	for _, decl := range file.Decls {
		function, ok := decl.(*ast.FuncDecl)
		if !ok || function.Body == nil {
			continue
		}

		variables := map[string]Guard{}

		var of func(ast.Expr) Guard
		of = func(e ast.Expr) Guard {
			switch e := e.(type) {
			case *ast.Ident:
				return variables[e.Name]
			case *ast.CallExpr:
				method, ok := e.Fun.(*ast.SelectorExpr)
				if !ok {
					return Guard{}
				}

				g := of(method.X)
				if method.Sel.Name == "Middleware" {
					for _, arg := range e.Args {
						g = rd.guard(p, file, arg, g)
					}
				}

				return g
			}

			return Guard{}
		}

		ast.Inspect(function.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if to, ok := n.Lhs[0].(*ast.Ident); ok {
					variables[to.Name] = of(n.Rhs[0])
				}
			case *ast.CallExpr:
				if method, ok := n.Fun.(*ast.SelectorExpr); ok {
					found[n] = of(method.X)
				}
			}

			return true
		})
	}

	return found
}

func (rd *reader) guard(p *pkg, file *ast.File, e ast.Expr, g Guard) Guard {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return g
	}
	policy, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return g
	}

	var values []string
	for _, arg := range call.Args {
		if value, ok := rd.text(p, file, arg); ok {
			values = append(values, value)
		}
	}

	switch policy.Sel.Name {
	case "Require":
		g.All = slices.Concat(g.All, values)
	case "RequireAny":
		g.Any = values
	case "WhileOn":
		g.Desks = slices.Concat(g.Desks, values)
	}

	return g
}

func (rd *reader) load(path string) (*pkg, error) {
	if p, ok := rd.packages[path]; ok {
		return p, nil
	}

	folder := filepath.Join(rd.root, strings.TrimPrefix(strings.TrimPrefix(path, module), "/"))
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}

	p := &pkg{
		path: path, types: map[string]*ast.TypeSpec{}, docs: map[string]string{}, funcs: map[string]*ast.FuncDecl{},
		values: map[string]ast.Expr{}, imports: map[*ast.File]map[string]string{}, within: map[ast.Node]*ast.File{},
	}
	rd.packages[path] = p

	files := token.NewFileSet()
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}

		file, err := parser.ParseFile(files, filepath.Join(folder, entry.Name()), nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}

		p.add(file)
	}

	return p, nil
}

func (p *pkg) add(file *ast.File) {
	p.files = append(p.files, file)
	p.imports[file] = map[string]string{}
	for _, spec := range file.Imports {
		path, _ := strconv.Unquote(spec.Path.Value)
		name := path[strings.LastIndex(path, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		p.imports[file][name] = path
	}

	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			name := decl.Name.Name
			if decl.Recv != nil {
				name = receiver(decl) + "." + name
			}
			p.funcs[name], p.within[decl] = decl, file
		case *ast.GenDecl:
			var last []ast.Expr
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					p.types[spec.Name.Name], p.within[spec] = spec, file
				case *ast.ValueSpec:
					if len(spec.Values) > 0 {
						last = spec.Values
					}
					for i, name := range spec.Names {
						if i < len(last) {
							p.values[name.Name] = last[i]
						}
					}
				}
			}
		}
	}
}

func receiver(decl *ast.FuncDecl) string {
	of := decl.Recv.List[0].Type
	if star, ok := of.(*ast.StarExpr); ok {
		of = star.X
	}
	if name, ok := of.(*ast.Ident); ok {
		return name.Name
	}

	return ""
}

// follow collects what a function reads from its request, also in the functions of
// handlers that it hands the request to.
func (rd *reader) follow(p *pkg, name string, in *Input, seen map[string]bool) {
	decl := p.funcs[name]
	if decl == nil || decl.Body == nil || seen[p.path+"."+name] {
		return
	}
	seen[p.path+"."+name] = true

	file := p.within[decl]

	ast.Inspect(decl.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}

		if index, ok := call.Fun.(*ast.IndexExpr); ok {
			if method, on := onRequest(index.X); on {
				switch method {
				case "Validate", "JSON", "Bind":
					in.Body = join(in.Body, rd.schema(p, file, index.Index, 0))
				case "Query":
					in.Query = join(in.Query, rd.schema(p, file, index.Index, 0))
				}
			}

			return true
		}

		if method, on := onRequest(call.Fun); on {
			switch method {
			case "QueryInto":
				if pointer, ok := call.Args[0].(*ast.UnaryExpr); ok {
					in.Query = join(in.Query, rd.schema(p, file, declared(decl, pointer.X), 0))
				}
			case "Page":
				in.Query = join(in.Query, object(map[string]any{"page": Schema{"type": "integer", "minimum": 1}}, nil))
			}

			return true
		}

		if get, ok := call.Fun.(*ast.SelectorExpr); ok && get.Sel.Name == "Get" && len(call.Args) == 1 {
			if query, ok := get.X.(*ast.CallExpr); ok {
				if of, ok := query.Fun.(*ast.SelectorExpr); ok && of.Sel.Name == "Query" {
					if key, ok := call.Args[0].(*ast.BasicLit); ok {
						name, _ := strconv.Unquote(key.Value)
						in.Query = join(in.Query, object(map[string]any{name: Schema{"type": "string"}}, nil))
					}
				}
			}
		}

		if !slices.ContainsFunc(call.Args, isRequest) {
			return true
		}

		switch called := call.Fun.(type) {
		case *ast.Ident:
			rd.follow(p, called.Name, in, seen)
		case *ast.SelectorExpr:
			if from, ok := called.X.(*ast.Ident); ok {
				if path := p.imports[file][from.Name]; strings.HasPrefix(path, module+"/handlers/") {
					if other, err := rd.load(path); err == nil {
						rd.follow(other, called.Sel.Name, in, seen)
					}
				}
			}
		}

		return true
	})
}

func isRequest(e ast.Expr) bool {
	name, ok := e.(*ast.Ident)

	return ok && name.Name == "r"
}

func onRequest(e ast.Expr) (method string, ok bool) {
	selector, isSelector := e.(*ast.SelectorExpr)
	if !isSelector || !isRequest(selector.X) {
		return "", false
	}

	return selector.Sel.Name, true
}

// declared finds the type of a variable in a function.
func declared(decl *ast.FuncDecl, variable ast.Expr) ast.Expr {
	name, ok := variable.(*ast.Ident)
	if !ok {
		return nil
	}

	var found ast.Expr
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if to, ok := n.Lhs[0].(*ast.Ident); ok && to.Name == name.Name && found == nil {
				if literal, ok := n.Rhs[0].(*ast.CompositeLit); ok {
					found = literal.Type
				}
			}
		case *ast.ValueSpec:
			if n.Names[0].Name == name.Name && n.Type != nil {
				found = n.Type
			}
		}

		return found == nil
	})

	return found
}

func object(properties map[string]any, required []string) Schema {
	s := Schema{"type": "object", "properties": properties}
	if len(required) > 0 {
		slices.Sort(required)
		s["required"] = required
	}

	return s
}

func join(a, b Schema) Schema {
	if a == nil {
		return b
	}

	properties := maps.Clone(a["properties"].(map[string]any))
	more, _ := b["properties"].(map[string]any)
	maps.Copy(properties, more)

	first, _ := a["required"].([]string)
	second, _ := b["required"].([]string)

	return object(properties, slices.Concat(first, second))
}

// deepest keeps types that hold themselves from going on forever.
const deepest = 7

func (rd *reader) schema(p *pkg, file *ast.File, of ast.Expr, depth int) Schema {
	if depth > deepest {
		return Schema{}
	}

	switch of := of.(type) {
	case *ast.StarExpr:
		return nullable(rd.schema(p, file, of.X, depth))
	case *ast.ArrayType:
		return Schema{"type": "array", "items": rd.schema(p, file, of.Elt, depth+1)}
	case *ast.MapType:
		return Schema{"type": "object", "additionalProperties": rd.schema(p, file, of.Value, depth+1)}
	case *ast.StructType:
		return rd.structure(p, file, of, depth)
	case *ast.InterfaceType:
		return Schema{}
	case *ast.IndexExpr:
		// Wrappers such as db.JSON[T] hold one T...
		return rd.schema(p, file, of.Index, depth)
	case *ast.Ident:
		if basic := simple(of.Name); basic != nil {
			return basic
		}

		return rd.named(p, of.Name, depth)
	case *ast.SelectorExpr:
		from, _ := of.X.(*ast.Ident)
		path := p.imports[file][from.Name]

		switch {
		case path == "time" && of.Sel.Name == "Time":
			return Schema{"type": "string", "format": "date-time"}
		case path == "go.laravel.com/date":
			return Schema{"type": "string", "format": "date"}
		case path == "go.laravel.com/web" && of.Sel.Name == "Upload":
			return Schema{"type": "string", "format": "binary"}
		case strings.HasSuffix(path, "jsontext"):
			return Schema{}
		case strings.HasPrefix(path, module+"/"):
			other, err := rd.load(path)
			if err != nil {
				rd.problems = append(rd.problems, err.Error())

				return Schema{}
			}

			return rd.named(other, of.Sel.Name, depth)
		}

		rd.problems = append(rd.problems, "unknown type "+path+"."+of.Sel.Name+" in "+p.path)
	default:
		rd.problems = append(rd.problems, fmt.Sprintf("unknown type %T in %s", of, p.path))
	}

	return Schema{}
}

func simple(name string) Schema {
	switch name {
	case "string":
		return Schema{"type": "string"}
	case "bool":
		return Schema{"type": "boolean"}
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
		return Schema{"type": "integer"}
	case "float32", "float64":
		return Schema{"type": "number"}
	case "any":
		return Schema{}
	}

	return nil
}

func nullable(s Schema) Schema {
	if kind, ok := s["type"].(string); ok {
		s = maps.Clone(s)
		s["type"] = []string{kind, "null"}
	}

	return s
}

func (rd *reader) named(p *pkg, name string, depth int) Schema {
	spec := p.types[name]
	if spec == nil {
		rd.problems = append(rd.problems, "no type "+name+" in "+p.path)

		return Schema{}
	}

	// Types that read their own JSON can hold anything. Whoever describes the tool
	// says what...
	if p.funcs[name+".UnmarshalJSON"] != nil || p.funcs[name+".UnmarshalJSONFrom"] != nil {
		return Schema{}
	}

	s := rd.schema(p, p.within[spec], spec.Type, depth)
	if rules := p.funcs[name+".Rules"]; rules != nil && s["type"] == "object" {
		rd.rules(p, rules, s)
	}

	if s["type"] == "string" && s["format"] == nil {
		if values := p.constants(name); len(values) > 0 {
			s["enum"] = values
		}
	}

	return s
}

// constants are the values that a package names for a type of its own.
func (p *pkg) constants(of string) []string {
	var values []string
	for _, file := range p.files {
		for _, decl := range file.Decls {
			group, ok := decl.(*ast.GenDecl)
			if !ok || group.Tok != token.CONST {
				continue
			}

			for _, spec := range group.Specs {
				value := spec.(*ast.ValueSpec)
				kind, _ := value.Type.(*ast.Ident)
				if kind == nil || kind.Name != of {
					continue
				}
				for _, e := range value.Values {
					if text, ok := e.(*ast.BasicLit); ok && text.Kind == token.STRING {
						v, _ := strconv.Unquote(text.Value)
						values = append(values, v)
					}
				}
			}
		}
	}

	return values
}

func (rd *reader) structure(p *pkg, file *ast.File, of *ast.StructType, depth int) Schema {
	properties := map[string]any{}

	for _, field := range of.Fields.List {
		tag := ""
		if field.Tag != nil {
			text, _ := strconv.Unquote(field.Tag.Value)
			tag = reflect.StructTag(text).Get("json")
		}
		name, _, _ := strings.Cut(tag, ",")

		if len(field.Names) == 0 && name == "" {
			inner, _ := rd.schema(p, file, field.Type, depth)["properties"].(map[string]any)
			maps.Copy(properties, inner)

			continue
		}
		if name == "-" || name == "" || !field.Names[0].IsExported() {
			continue
		}

		s := rd.schema(p, file, field.Type, depth+1)
		if note := strings.Join(strings.Fields(field.Doc.Text()+" "+field.Comment.Text()), " "); note != "" {
			s = maps.Clone(s)
			s["description"] = plain(note, field.Names[0].Name, name)
		}
		properties[name] = s
	}

	return object(properties, nil)
}

// plain puts a comment in the words of JSON.
func plain(note, field, name string) string {
	note = strings.NewReplacer("Nil ", "Null ", " nil", " null").Replace(note)
	if rest, ok := strings.CutPrefix(note, field+" "); ok {
		return name + " " + rest
	}

	return note
}

// rules adds what a form checks: which fields it needs, and how long or large they
// may be.
func (rd *reader) rules(p *pkg, decl *ast.FuncDecl, s Schema) {
	file := p.within[decl]
	names := rd.fieldNames(p, receiver(decl))

	var required []string
	properties := s["properties"].(map[string]any)

	ast.Inspect(decl.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || !isRule(call.Fun, "Field") || len(call.Args) < 2 {
			return true
		}

		pointer, _ := call.Args[0].(*ast.UnaryExpr)
		if pointer == nil {
			return true
		}
		selector, _ := pointer.X.(*ast.SelectorExpr)
		if selector == nil {
			return true
		}
		if _, direct := selector.X.(*ast.Ident); !direct {
			return true
		}

		name := names[selector.Sel.Name]
		property, _ := properties[name].(Schema)
		if property == nil {
			return true
		}
		property = maps.Clone(property)

		for _, rule := range call.Args[1:] {
			if rd.rule(p, file, rule, property) {
				required = append(required, name)
			}
		}
		properties[name] = property

		return true
	})

	if len(required) > 0 {
		slices.Sort(required)
		s["required"] = slices.Compact(required)
	}
}

func isRule(e ast.Expr, name string) bool {
	selector, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	from, ok := selector.X.(*ast.Ident)

	return ok && from.Name == "rule" && selector.Sel.Name == name
}

// rule adds one rule to a field, and reports whether it says that the field has to
// be there.
func (rd *reader) rule(p *pkg, file *ast.File, e ast.Expr, property Schema) (required bool) {
	// rule.Required.Message("...") is still rule.Required.
	for {
		call, ok := e.(*ast.CallExpr)
		if !ok {
			break
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "Message" {
			break
		}
		e = selector.X
	}

	if isRule(e, "Required") {
		return true
	}

	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}

	size := map[string][2]string{"string": {"minLength", "maxLength"}, "integer": {"minimum", "maximum"}, "number": {"minimum", "maximum"}, "array": {"minItems", "maxItems"}}[kind(property)]

	number := func(at int, key string) {
		if key == "" || at >= len(call.Args) {
			return
		}
		if n, ok := rd.number(p, file, call.Args[at]); ok {
			property[key] = n
		}
	}

	switch {
	case isRule(call.Fun, "Min"):
		number(0, size[0])
	case isRule(call.Fun, "Max"):
		number(0, size[1])
	case isRule(call.Fun, "Between"):
		number(0, size[0])
		number(1, size[1])
	case isRule(call.Fun, "In"):
		var values []string
		for _, arg := range call.Args {
			value, ok := rd.text(p, file, arg)
			if !ok {
				return false
			}
			values = append(values, value)
		}
		property["enum"] = values
	}

	return false
}

func kind(s Schema) string {
	switch of := s["type"].(type) {
	case string:
		return of
	case []string:
		return of[0]
	}

	return ""
}

func (rd *reader) constant(p *pkg, file *ast.File, e ast.Expr) (*pkg, ast.Expr) {
	switch e := e.(type) {
	case *ast.Ident:
		if value := p.values[e.Name]; value != nil {
			return rd.constant(p, file, value)
		}
	case *ast.SelectorExpr:
		from, _ := e.X.(*ast.Ident)
		if from == nil {
			return p, e
		}
		if path := p.imports[file][from.Name]; strings.HasPrefix(path, module+"/") {
			if other, err := rd.load(path); err == nil && other.values[e.Sel.Name] != nil {
				return rd.constant(other, nil, other.values[e.Sel.Name])
			}
		}
	}

	return p, e
}

func (rd *reader) text(p *pkg, file *ast.File, e ast.Expr) (string, bool) {
	_, e = rd.constant(p, file, e)
	literal, ok := e.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(literal.Value)

	return value, err == nil
}

func (rd *reader) number(p *pkg, file *ast.File, e ast.Expr) (int64, bool) {
	if call, ok := e.(*ast.CallExpr); ok && len(call.Args) == 1 {
		return rd.number(p, file, call.Args[0])
	}

	_, e = rd.constant(p, file, e)

	switch e := e.(type) {
	case *ast.BasicLit:
		n, err := strconv.ParseInt(strings.ReplaceAll(e.Value, "_", ""), 10, 64)

		return n, err == nil
	case *ast.UnaryExpr:
		n, ok := rd.number(p, file, e.X)

		return -n, ok && e.Op == token.SUB
	case *ast.BinaryExpr:
		x, okX := rd.number(p, file, e.X)
		y, okY := rd.number(p, file, e.Y)

		return x * y, okX && okY && e.Op == token.MUL
	}

	return 0, false
}

// fieldNames finds what callers name the fields of a type.
func (rd *reader) fieldNames(p *pkg, of string) map[string]string {
	names := map[string]string{}
	spec := p.types[of]
	if spec == nil {
		return names
	}
	structure, ok := spec.Type.(*ast.StructType)
	if !ok {
		return names
	}

	for _, field := range structure.Fields.List {
		if field.Tag == nil || len(field.Names) == 0 {
			continue
		}
		text, _ := strconv.Unquote(field.Tag.Value)
		names[field.Names[0].Name], _, _ = strings.Cut(reflect.StructTag(text).Get("json"), ",")
	}

	return names
}

// Encode returns the inputs as JSON with one address on each line, so that a change
// is easy to read.
func Encode(root string) ([]byte, error) {
	inputs, err := Read(root)
	if err != nil {
		return nil, err
	}

	lines := make([]string, 0, len(inputs))
	for _, address := range slices.Sorted(maps.Keys(inputs)) {
		name, err := json.Marshal(address)
		if err != nil {
			return nil, err
		}
		input, err := json.Marshal(inputs[address])
		if err != nil {
			return nil, err
		}
		lines = append(lines, "\t"+string(name)+": "+string(input))
	}

	return []byte("{\n" + strings.Join(lines, ",\n") + "\n}\n"), nil
}
