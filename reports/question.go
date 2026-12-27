package reports

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
)

const (
	maxFigures = 6
	maxMade    = 3
	maxGroups  = 2
	maxColumns = 15
	maxFilters = 10
	maxValues  = 50

	usualRows = 10
	maxRows   = 1000
	// maxBuckets is enough for each day of ten years.
	maxBuckets = 4000
)

// Question is what a report asks. It either has figures, which may be grouped,
// or columns, which list the records themselves.
type Question struct {
	Source  string `json:"source"`
	Figures []Ask  `json:"figures"`
	// Made are figures worked out from two of the others.
	Made    []Made   `json:"made,omitempty"`
	Groups  []Group  `json:"groups"`
	Columns []string `json:"columns"`
	Filters []Filter `json:"filters"`
	Period  Period   `json:"period"`
	// Compare adds the same figures for the period before.
	Compare bool `json:"compare"`
	// Sort is the usual order without it.
	Sort *Sort `json:"sort"`
	// Rows is how many to show at most.
	Rows int `json:"rows"`
}

// Ask is a ready-made figure, or a field and how to add it up.
type Ask struct {
	ID string `json:"id"`
	// By is empty for a ready-made figure.
	By string `json:"by"`
}

// Made is a figure that staff made themselves. Left and Right are places in
// the list of figures, counted from 0.
type Made struct {
	Name     string `json:"name"`
	Left     int    `json:"left"`
	Operator string `json:"operator"`
	Right    int    `json:"right"`
}

type Group struct {
	Field string `json:"field"`
	// Step is how much time each group covers, for a field that is a time.
	Step string `json:"step"`
}

type Filter struct {
	Field    string   `json:"field"`
	Operator string   `json:"operator"`
	Values   []string `json:"values"`
}

// Sort names a column of the answer, counted from 0.
type Sort struct {
	Column     int  `json:"column"`
	Descending bool `json:"descending"`
}

// Problem is something about a report that staff can fix.
type Problem struct{ Field, Message string }

func (p *Problem) Error() string { return p.Message }

// Hidden says that a report needs something that its viewer may not see.
type Hidden struct{ What string }

func (h *Hidden) Error() string { return "You don't have access to " + h.What + "." }

// Column describes a value in each row of an answer.
type Column struct {
	Name    string   `json:"name"`
	Kind    Kind     `json:"kind"`
	Options []Option `json:"options,omitempty"`
	// Step is set for a group of time.
	Step string `json:"step,omitempty"`
	// Group says that the column is what the rows are grouped by.
	Group bool `json:"group"`
	// Adds says that the values of several rows can be added up.
	Adds bool `json:"adds"`
}

// setting is everything around a question that its answer depends on.
type setting struct {
	viewer   Viewer
	storeID  int64
	currency string
	// firstStore is the name of the store that isn't in the database.
	firstStore string
	zone       *time.Location
	now        time.Time
	// rows is the most that anyone may get.
	rows int
}

// query is a question that is ready to run.
type query struct {
	source  Source
	columns []Column
	sql     string
	args    []any
	rows    int
	span    span
	// steps is the step of the first group when it is time that goes on, and
	// the rows are in its order.
	step string
}

var steps = map[string]string{
	"hour": "YYYY-MM-DD\"T\"HH24:00", "day": "YYYY-MM-DD", "week": "YYYY-MM-DD", "month": "YYYY-MM-DD", "quarter": "YYYY-MM-DD", "year": "YYYY-MM-DD",
	// These come back every week or day.
	"weekday": "ID", "hour_of_day": "HH24",
}

func goesOn(step string) bool { return step != "" && step != "weekday" && step != "hour_of_day" }

var aggregates = map[string]struct{ name, sql string }{
	"sum":      {"Total of ", "sum(%s)"},
	"average":  {"Average ", "avg(%s)"},
	"lowest":   {"Lowest ", "min(%s)"},
	"highest":  {"Highest ", "max(%s)"},
	"distinct": {"Different ", "count(distinct %s)"},
}

// builder collects the parts of a query.
type builder struct {
	setting

	source Source
	joins  []string
	fill   *strings.Replacer
}

var (
	currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
	zoneName     = regexp.MustCompile(`^[A-Za-z0-9_+/-]+$`)
)

// compile checks a question and turns it into SQL. Everything that a person
// typed becomes an argument, and the rest comes from Sources.
func (q Question) compile(s setting, at span) (query, error) {
	src, ok := source(q.Source)
	if !ok {
		return query{}, &Problem{"source", "Choose what the report is about."}
	}
	if !s.viewer.may(src.needs, src.also) {
		return query{}, &Hidden{strings.ToLower(src.Name)}
	}
	if !currencyCode.MatchString(s.currency) || !zoneName.MatchString(s.zone.String()) {
		return query{}, fmt.Errorf("reports: unusable currency %q or time zone %q", s.currency, s.zone)
	}

	b := newBuilder(s, src)
	made := query{source: src, span: at, rows: min(cmp.Or(q.Rows, usualRows), s.rows)}

	var selected []string
	var order string
	var err error
	if len(q.Columns) > 0 {
		selected, order, err = b.list(q, &made)
	} else {
		selected, order, err = b.total(q, &made)
	}
	if err != nil {
		return query{}, err
	}

	where, args, err := b.where(q, at)
	if err != nil {
		return query{}, err
	}

	if q.Sort != nil {
		if q.Sort.Column < 0 || q.Sort.Column >= len(selected) {
			return query{}, &Problem{"sort", "Choose a column to sort by."}
		}

		order = strconv.Itoa(q.Sort.Column+1) + direction(q.Sort.Descending)
		if made.step != "" && (q.Sort.Column != 0 || q.Sort.Descending) {
			made.step = ""
		}
	}

	for i := range selected {
		selected[i] += " as c" + strconv.Itoa(i)
	}

	sql := "select " + strings.Join(selected, ", ") + " from " + b.from() + where

	groups := 0
	for _, column := range made.columns {
		if column.Group {
			groups++
		}
	}
	for i := range groups {
		sql += []string{" group by 1", ", 2"}[i]
	}

	// One more than asked for tells whether there are others...
	made.sql, made.args = sql+" order by "+order+" limit "+strconv.Itoa(made.rows+1), args

	return made, nil
}

func direction(descending bool) string {
	if descending {
		return " desc nulls last"
	}

	return " asc nulls last"
}

// stores is a condition for the stores that the answer may be about.
func (s setting) stores(column string) string {
	allowed := s.viewer.Stores
	if s.storeID != 0 {
		if allowed != nil && !slices.Contains(allowed, s.storeID) {
			return "false"
		}
		allowed = []int64{s.storeID}
	}

	if allowed == nil {
		return "true"
	}

	ids := []string{"0"}
	for _, id := range allowed {
		ids = append(ids, strconv.FormatInt(id, 10))
	}

	return column + " in (" + strings.Join(ids, ", ") + ")"
}

func newBuilder(s setting, src Source) *builder {
	return &builder{setting: s, source: src, fill: strings.NewReplacer(
		"{currency}", "'"+s.currency+"'",
		"{first_store}", "'"+strings.ReplaceAll(s.firstStore, "'", "''")+"'",
		"{stores}", s.stores("o.store_id"),
	)}
}

// from is the source with everything that was joined.
func (b *builder) from() string {
	sql := b.source.from
	for _, name := range b.joins {
		sql += " " + b.fill.Replace(b.source.joins[name])
	}

	return sql
}

func (b *builder) join(name string) {
	if b.source.joins[name] != "" && !slices.Contains(b.joins, name) {
		b.joins = append(b.joins, name)
	}
}

// find returns a field with its SQL, if the viewer may see it.
func (b *builder) find(id, problem string) (Field, error) {
	f, ok := b.source.field(id)
	if !ok {
		return f, &Problem{problem, "Choose a field."}
	}
	if !b.viewer.may(f.needs, f.also) {
		return f, &Hidden{"this: " + strings.ToLower(f.Name)}
	}

	b.join(f.join)
	f.sql = b.fill.Replace(f.sql)

	switch {
	case f.Kind == Money && b.source.currency != "":
		// Amounts in another currency can't be added up or compared...
		f.sql = "case when " + b.source.currency + " = '" + b.currency + "' then " + f.sql + " end"
	case f.Kind == Text:
		f.sql = "nullif(" + f.sql + ", '')"
	case f.Kind != List:
		f.sql = "(" + f.sql + ")"
	}

	return f, nil
}

// list selects the records themselves, newest first.
func (b *builder) list(q Question, made *query) (selected []string, order string, err error) {
	if len(q.Columns) > maxColumns {
		return nil, "", &Problem{"columns", "A list can have up to 15 columns."}
	}

	order = "1"
	for i, id := range q.Columns {
		f, err := b.find(id, "columns")
		if err != nil {
			return nil, "", err
		}

		sql := f.sql
		switch f.Kind {
		case Time:
			// Times are written so that sorting the text sorts the moments...
			sql = "to_char(" + b.local(sql) + ", 'YYYY-MM-DD\"T\"HH24:MI')"
		case List:
			sql = "(select string_agg(e.v, ', ' order by e.v) from (" + sql + ") e(v))"
		}

		if id == b.source.Date {
			order = strconv.Itoa(i+1) + " desc nulls last"
		}

		selected = append(selected, sql)
		made.columns = append(made.columns, Column{Name: f.Name, Kind: f.Kind, Options: f.Options})
	}

	return selected, order, nil
}

// total selects figures, for each group if there are any.
func (b *builder) total(q Question, made *query) (selected []string, order string, err error) {
	if len(q.Figures) == 0 || len(q.Figures) > maxFigures {
		return nil, "", &Problem{"figures", "Choose between 1 and 6 figures."}
	}
	if len(q.Groups) > maxGroups {
		return nil, "", &Problem{"groups", "A report can be grouped by up to 2 things."}
	}

	for i, g := range q.Groups {
		f, err := b.find(g.Field, "groups")
		if err != nil {
			return nil, "", err
		}

		column := Column{Name: f.Name, Kind: f.Kind, Options: f.Options, Group: true}

		switch f.Kind {
		case Time:
			format, ok := steps[g.Step]
			if !ok {
				return nil, "", &Problem{"groups", "Choose how much time each group covers."}
			}

			moment := b.local(f.sql)
			if goesOn(g.Step) {
				moment = "date_trunc('" + g.Step + "', " + moment + ")"
				if i == 0 {
					made.step = g.Step
				}
			}
			f.sql, column.Step = "to_char("+moment+", '"+format+"')", g.Step
		case Text, Choice, YesNo:
		default:
			return nil, "", &Problem{"groups", f.Name + " can't be used to group by."}
		}

		selected = append(selected, f.sql)
		made.columns = append(made.columns, column)
	}

	exact, columns := []string{}, []Column{}
	for _, ask := range q.Figures {
		sql, column, err := b.figure(ask)
		if err != nil {
			return nil, "", err
		}
		exact, columns = append(exact, sql), append(columns, column)
	}

	if len(q.Made) > maxMade {
		return nil, "", &Problem{"made", "You can make up to 3 figures of your own."}
	}
	for _, m := range q.Made {
		sql, column, err := m.build(exact[:len(q.Figures)], columns)
		if err != nil {
			return nil, "", err
		}
		exact, columns = append(exact, sql), append(columns, column)
	}

	for i, column := range columns {
		selected = append(selected, rounded(exact[i], column.Kind))
		made.columns = append(made.columns, column)
	}

	switch {
	case len(q.Groups) == 0:
		made.rows, order = 1, "1"
	case made.columns[0].Step != "":
		// Time goes on without gaps, so its rows aren't up to the reader...
		made.rows, order = maxBuckets, "1"
		if len(q.Groups) == 2 {
			order += ", " + strconv.Itoa(len(q.Groups)+1) + " desc nulls last"
		}
	default:
		order = strconv.Itoa(len(q.Groups)+1) + " desc nulls last, 1"
	}

	return selected, order, nil
}

func (b *builder) figure(ask Ask) (string, Column, error) {
	if ask.By == "" {
		f, ok := b.source.figure(ask.ID)
		if !ok {
			return "", Column{}, &Problem{"figures", "Choose a figure."}
		}
		if !b.viewer.may(f.needs, f.also) {
			return "", Column{}, &Hidden{"this: " + strings.ToLower(f.Name)}
		}

		b.join(f.join)

		return b.fill.Replace(f.sql), Column{Name: f.Name, Kind: f.Kind, Adds: f.Adds}, nil
	}

	f, err := b.find(ask.ID, "figures")
	if err != nil {
		return "", Column{}, err
	}
	if !b.viewer.may(f.totals) {
		return "", Column{}, &Hidden{"totals of this: " + strings.ToLower(f.Name)}
	}

	by, ok := aggregates[ask.By]
	numeric := f.Kind == Number || f.Kind == Money || f.Kind == Percent
	if !ok || f.Kind == List || ask.By != "distinct" && !numeric {
		return "", Column{}, &Problem{"figures", "Choose how to add up " + strings.ToLower(f.Name) + "."}
	}

	column := Column{Name: by.name + lowerFirst(f.Name), Kind: f.Kind, Adds: ask.By == "sum"}
	if ask.By == "distinct" {
		column.Kind = Number
	}

	return fmt.Sprintf(by.sql, f.sql), column, nil
}

// build works out a figure from two exact ones, before anything is rounded.
func (m Made) build(exact []string, columns []Column) (string, Column, error) {
	if m.Left < 0 || m.Left >= len(exact) || m.Right < 0 || m.Right >= len(exact) {
		return "", Column{}, &Problem{"made", "Choose two figures to work with."}
	}

	name := strings.TrimSpace(m.Name)
	if name == "" || len([]rune(name)) > 60 {
		return "", Column{}, &Problem{"made", "Give your own figure a name of up to 60 letters."}
	}

	a, b := columns[m.Left], columns[m.Right]
	left, right := "("+exact[m.Left]+")::numeric", "("+exact[m.Right]+")::numeric"
	column := Column{Name: name, Kind: a.Kind}

	if m.Operator != "times" && m.Operator != "each" && a.Kind != b.Kind {
		return "", Column{}, &Problem{"made", name + " needs two figures of the same kind, such as two amounts of money."}
	}

	switch m.Operator {
	case "plus":
		column.Adds = a.Adds && b.Adds
		return left + " + " + right, column, nil
	case "minus":
		column.Adds = a.Adds && b.Adds
		return left + " - " + right, column, nil
	case "share":
		column.Kind = Percent
		return "100 * " + left + " / nullif(" + right + ", 0)", column, nil
	case "times", "each":
		if b.Kind != Number && (m.Operator != "each" || a.Kind != b.Kind) {
			return "", Column{}, &Problem{"made", name + " can only use a number there, such as a count of orders."}
		}
		if m.Operator == "times" {
			return left + " * " + right, column, nil
		}
		if a.Kind == b.Kind {
			column.Kind = Number
		}
		return left + " / nullif(" + right + ", 0)", column, nil
	}

	return "", Column{}, &Problem{"made", "Choose what to do with the two figures."}
}

func lowerFirst(name string) string {
	if len(name) > 1 && name[1] >= 'A' && name[1] <= 'Z' {
		return name
	}

	return strings.ToLower(name[:1]) + name[1:]
}

func rounded(sql string, kind Kind) string {
	if kind == Money {
		return "round(" + sql + ")::bigint"
	}

	return "round((" + sql + ")::numeric, 2)::float8"
}

func (b *builder) local(sql string) string {
	return "((" + sql + ") at time zone '" + b.zone.String() + "')"
}

func (b *builder) where(q Question, at span) (string, []any, error) {
	conditions, args := []string{}, []any{}
	add := func(sql string, values ...any) {
		conditions, args = append(conditions, "("+sql+")"), append(args, values...)
	}

	if b.source.where != "" {
		add(b.fill.Replace(b.source.where))
	}
	if b.source.store != "" {
		add(b.stores(b.source.store))
	}

	if b.source.Date != "" && !at.from.IsZero() {
		f, err := b.find(b.source.Date, "period")
		if err != nil {
			return "", nil, err
		}

		add(f.sql+" >= ? and "+f.sql+" < ?", at.from, at.to)
	}

	if len(q.Filters) > maxFilters {
		return "", nil, &Problem{"filters", "A report can have up to 10 filters."}
	}

	for _, filter := range q.Filters {
		sql, values, err := b.filter(filter)
		if err != nil {
			return "", nil, err
		}

		add(sql, values...)
	}

	if len(conditions) == 0 {
		return "", nil, nil
	}

	return " where " + strings.Join(conditions, " and "), args, nil
}

func (b *builder) filter(filter Filter) (string, []any, error) {
	f, err := b.find(filter.Field, "filters")
	if err != nil {
		return "", nil, err
	}

	name := strings.ToLower(f.Name)

	switch filter.Operator {
	case "empty", "not_empty":
		sql := f.sql + " is null"
		if f.Kind == List {
			sql = "not exists (" + f.sql + ")"
		}
		if filter.Operator == "not_empty" {
			sql = "not (" + sql + ")"
		}

		return sql, nil, nil
	}

	values := []string{}
	for _, value := range filter.Values {
		if value = strings.TrimSpace(value); value != "" {
			values = append(values, value)
		}
	}
	if len(values) == 0 {
		return "", nil, &Problem{"filters", "Fill in what " + name + " should be."}
	}
	if len(values) > maxValues {
		return "", nil, &Problem{"filters", "A filter can have up to 50 values."}
	}

	unknown := &Problem{"filters", "Choose how to compare " + name + "."}

	switch f.Kind {
	case Text, Choice, List:
		return words(f, filter.Operator, values, unknown)

	case YesNo:
		if filter.Operator != "is" || values[0] != "yes" && values[0] != "no" {
			return "", nil, unknown
		}

		return f.sql + " = ?", []any{values[0] == "yes"}, nil

	case Number, Money, Percent:
		number, err := strconv.ParseFloat(values[0], 64)
		if err != nil || number > 1e15 || number < -1e15 || number != number {
			return "", nil, &Problem{"filters", "Enter a number for " + name + "."}
		}

		compare, ok := map[string]string{"is": " = ", "at_least": " >= ", "at_most": " <= "}[filter.Operator]
		if !ok {
			return "", nil, unknown
		}

		return f.sql + compare + "?::float8", []any{number}, nil

	case Time:
		days, err := strconv.Atoi(values[0])
		if err != nil || days < 1 || days > 3650 {
			return "", nil, &Problem{"filters", "Enter a number of days from 1 to 3650 for " + name + "."}
		}

		today := startOfDay(b.now.In(b.zone))

		switch filter.Operator {
		case "last_days":
			return f.sql + " >= ? and " + f.sql + " < ?", []any{today.AddDate(0, 0, 1-days), today.AddDate(0, 0, 1)}, nil
		case "before_days":
			return f.sql + " < ?", []any{today.AddDate(0, 0, 1-days)}, nil
		case "next_days":
			return f.sql + " >= ? and " + f.sql + " < ?", []any{today, today.AddDate(0, 0, days)}, nil
		}
	}

	return "", nil, unknown
}

// words compares texts without caring about capitals.
func words(f Field, operator string, values []string, unknown error) (string, []any, error) {
	if operator != "is" && operator != "is_not" && operator != "contains" && operator != "not_contains" {
		return "", nil, unknown
	}

	var sql string
	var args []any

	if exact := operator == "is" || operator == "is_not"; exact {
		for i := range values {
			values[i] = strings.ToLower(values[i])
		}
		sql, args = "lower(%s) in (?)", []any{db.In(values)}
	} else {
		var either []string
		for _, value := range values {
			either, args = append(either, "strpos(lower(%[1]s), lower(?)) > 0"), append(args, value)
		}
		sql = "(" + strings.Join(either, " or ") + ")"
	}

	if f.Kind == List {
		sql = "exists (select 1 from (" + f.sql + ") e(v) where " + fmt.Sprintf(sql, "e.v") + ")"
	} else {
		sql = fmt.Sprintf(sql, "coalesce("+f.sql+", '')")
	}

	if operator == "is_not" || operator == "not_contains" {
		sql = "not " + sql
	}

	return sql, args, nil
}
