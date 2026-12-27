package reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	// atOnce is how many questions the database answers at the same time, so that
	// a dashboard never keeps shoppers waiting.
	atOnce = 2
	// patience is how long the database may work on one.
	patience = 15 * time.Second
	// rest is how long an answer is good for, compared with how long it took. An
	// expensive one is asked at most a twentieth of the time.
	rest = 20
	// stale is when an answer is asked for again although nothing seems changed.
	stale = time.Minute
	// kept is how many answers are remembered.
	kept = 100
	// suggested is how many values a filter suggests.
	suggested = 20
)

// ErrSlow is for a question that took the database too long.
var ErrSlow = errors.New("reports: the question took too long")

// Answers finds answers, and remembers them until something changes.
type Answers struct {
	turns chan struct{}

	mu     sync.Mutex
	recent map[string]*remembered
}

type remembered struct {
	// asking lets one ask the database while the others wait for that answer.
	asking sync.Mutex

	found
	took time.Duration
}

type found struct {
	rows [][]any
	cut  bool
	mark string
	at   time.Time
}

func From(ctx context.Context) *Answers { return laravel.ServicesOf[*Answers](ctx) }

type Package struct{}

func (Package) Register(app *laravel.Registrar) error {
	a := laravel.Builder[Answers](app)
	a.turns, a.recent = make(chan struct{}, atOnce), map[string]*remembered{}

	return nil
}

// Scope is what someone can choose around a report.
type Scope struct {
	// StoreID is the only store to look at, or 0 for all.
	StoreID int64
	Zone    string
	// Rows is more than the usual limit for a file, or 0.
	Rows int
	// At is when the periods are looked at from, or zero for now.
	At time.Time
}

// Answer is what a question comes to.
type Answer struct {
	Columns []Column `json:"columns"`
	Rows    [][]any  `json:"rows"`
	// Before has the figures of the period before, or is nil. Its rows are next
	// to those of the same step.
	Before [][]any `json:"before"`
	// Buckets are all the steps of time, also those without any records.
	Buckets []string `json:"buckets"`
	// Cut says that there are more rows than these.
	Cut      bool      `json:"cut"`
	Currency string    `json:"currency"`
	At       time.Time `json:"at"`
	// Mark changes when something that the answer depends on does.
	Mark string `json:"mark"`
	// Source is what to compare the mark of.
	Source string `json:"source"`
	// Period says which days it is about, or is empty for all time.
	Period string `json:"-"`
}

func settingOf(ctx context.Context, viewer Viewer, scope Scope) (setting, error) {
	zone, err := time.LoadLocation(scope.Zone)
	if err != nil || scope.Zone == "Local" {
		return setting{}, &Problem{"time_zone", "Choose a time zone."}
	}

	first, now := store.First(ctx), scope.At
	if now.IsZero() {
		now = date.Now(ctx)
	}

	return setting{
		viewer: viewer, storeID: scope.StoreID, currency: first.Currency, firstStore: first.Name,
		zone: zone, now: now, rows: max(scope.Rows, maxRows),
	}, nil
}

// Ask answers a question for a viewer.
func (a *Answers) Ask(ctx context.Context, viewer Viewer, q Question, scope Scope) (Answer, error) {
	s, err := settingOf(ctx, viewer, scope)
	if err != nil {
		return Answer{}, err
	}
	if scope.Rows > 0 {
		q.Rows = scope.Rows
	}
	now := s.now

	current, before, err := q.Period.span(now, s.zone)
	if err != nil {
		return Answer{}, err
	}

	asked, err := q.compile(s, current)
	if err != nil {
		return Answer{}, err
	}

	found, err := a.find(ctx, asked)
	if err != nil {
		return Answer{}, err
	}

	answer := Answer{
		Columns: asked.columns, Rows: found.rows, Cut: found.cut, Currency: s.currency, At: found.at, Mark: found.mark, Source: q.Source,
	}
	alone := len(q.Groups) == 1
	if asked.source.Date != "" {
		answer.Period = q.Period.describe(current)
	}

	if asked.step != "" {
		answer.Buckets = bucketsOf(current, asked, found.rows, now)
		if alone {
			answer.Rows = filled(found.rows, answer.Buckets, asked.columns)
		}
	}

	if q.Compare && !before.from.IsZero() && asked.source.Date != "" && (len(q.Groups) == 0 && len(q.Columns) == 0 || alone && asked.step != "") {
		earlier, err := q.compile(s, before)
		if err != nil {
			return Answer{}, err
		}

		past, err := a.find(ctx, earlier)
		if err != nil {
			return Answer{}, err
		}

		answer.Before = past.rows
		if alone {
			answer.Before = filled(past.rows, before.buckets(asked.step, before.to), asked.columns)
		}
	}

	return answer, nil
}

// bucketsOf names the steps that an answer is about. Those of all time start
// at the first record.
func bucketsOf(at span, asked query, rows [][]any, now time.Time) []string {
	if !at.from.IsZero() && asked.source.Date != "" {
		return at.buckets(asked.step, now)
	}

	names := []string{}
	for _, row := range rows {
		if name, ok := row[0].(string); ok && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return names
	}

	from, err := parseBucket(names[0])
	until, wrong := parseBucket(names[len(names)-1])
	if err != nil || wrong != nil {
		return names
	}

	return span{from, until.Add(time.Nanosecond)}.buckets(asked.step, now)
}

func parseBucket(name string) (time.Time, error) {
	if len(name) > len(time.DateOnly) {
		return time.Parse("2006-01-02T15:04", name)
	}

	return time.Parse(time.DateOnly, name)
}

// filled gives every step a row. Where nothing happened, what adds up is 0 and
// the rest is unknown.
func filled(rows [][]any, buckets []string, columns []Column) [][]any {
	byName := map[string][]any{}
	for _, row := range rows {
		if name, ok := row[0].(string); ok {
			byName[name] = row
		}
	}

	all := make([][]any, len(buckets))
	for i, name := range buckets {
		row, ok := byName[name]
		if !ok {
			row = make([]any, len(columns))
			row[0] = name
			for j, column := range columns {
				if column.Adds {
					row[j] = 0
				}
			}
		}
		all[i] = row
	}

	return all
}

// find runs a query, or remembers what it came to.
func (a *Answers) find(ctx context.Context, q query) (found, error) {
	marks, err := Marks(ctx)
	if err != nil {
		return found{}, err
	}
	mark := marks[q.source.ID]

	// A whole file would take up too much memory to remember...
	if q.rows > maxBuckets {
		return a.wait(ctx, q, mark)
	}

	r := a.recall(q.sql + fmt.Sprint(q.args...))

	r.asking.Lock()
	defer r.asking.Unlock()

	age := date.Now(ctx).Sub(r.at)
	if r.rows != nil && (age < r.took*rest || r.mark == mark && age < stale) {
		return r.found, nil
	}

	started := time.Now()
	fresh, err := a.wait(ctx, q, mark)
	if err != nil {
		return found{}, err
	}
	r.found, r.took = fresh, time.Since(started)

	return fresh, nil
}

// wait runs a query when it is its turn.
func (a *Answers) wait(ctx context.Context, q query, mark string) (found, error) {
	select {
	case a.turns <- struct{}{}:
		defer func() { <-a.turns }()
	case <-ctx.Done():
		return found{}, ctx.Err()
	}

	started := time.Now()

	rows, err := run(ctx, q)
	if err != nil {
		if time.Since(started) >= patience && ctx.Err() == nil {
			return found{}, ErrSlow
		}

		return found{}, err
	}

	return found{rows: rows[:min(len(rows), q.rows)], cut: len(rows) > q.rows, mark: mark, at: date.Now(ctx)}, nil
}

// recall returns what is remembered under a key, and forgets the rest when
// there is too much.
func (a *Answers) recall(key string) *remembered {
	a.mu.Lock()
	defer a.mu.Unlock()

	if len(a.recent) >= kept {
		clear(a.recent)
	}

	r, ok := a.recent[key]
	if !ok {
		r = &remembered{}
		a.recent[key] = r
	}

	return r
}

// errDone ends a transaction that only read.
var errDone = errors.New("reports: done")

// run asks the database, which can't change anything meanwhile and leaves
// most of itself to the store.
func run(ctx context.Context, q query) (rows [][]any, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		_, err := db.Exec(ctx, `select set_config('statement_timeout', ?, true), set_config('transaction_read_only', 'on', true),
			set_config('max_parallel_workers_per_gather', '0', true), set_config('jit', 'off', true)`, fmt.Sprint(patience.Milliseconds()))
		if err != nil {
			return err
		}

		names := make([]string, len(q.columns))
		for i := range names {
			names[i] = fmt.Sprintf("c%d", i)
		}

		found, err := db.Select[string](ctx, "select json_build_array("+strings.Join(names, ", ")+")::text from ("+q.sql+") found", q.args...)
		if err != nil {
			return err
		}

		rows = make([][]any, len(found))
		for i, text := range found {
			if err := json.Unmarshal([]byte(text), &rows[i]); err != nil {
				return err
			}
		}

		return errDone
	})
	if !errors.Is(err, errDone) {
		return nil, err
	}

	return rows, nil
}

// Marks returns a text for every source that is different once any of its
// tables changed. PostgreSQL counts the changes by itself, so asking costs next
// to nothing, however large the tables are.
func Marks(ctx context.Context) (map[string]string, error) {
	tables := map[string]bool{}
	for _, s := range Sources {
		for _, table := range s.tables {
			tables[table] = true
		}
	}

	counted, err := db.Select[struct {
		Name    string
		Changes int64
	}](ctx, `select relname as name, n_tup_ins + n_tup_upd + n_tup_del as changes from pg_stat_user_tables
		where schemaname = current_schema() and relname in (?)`, db.In(slices.Sorted(maps.Keys(tables))))
	if err != nil {
		return nil, err
	}

	changes := map[string]int64{}
	for _, table := range counted {
		changes[table.Name] = table.Changes
	}

	marks := map[string]string{}
	for _, s := range Sources {
		parts := make([]string, len(s.tables))
		for i, table := range s.tables {
			parts[i] = fmt.Sprint(changes[table])
		}
		marks[s.ID] = strings.Join(parts, ".")
	}

	return marks, nil
}

// Suggestions are values that a field has, for someone who is typing a filter.
func (a *Answers) Suggestions(ctx context.Context, viewer Viewer, sourceID, fieldID, search string) ([]string, error) {
	names := []string{}

	src, ok := source(sourceID)
	if !ok || !viewer.may(src.needs, src.also) {
		return names, nil
	}

	s, err := settingOf(ctx, viewer, Scope{})
	if err != nil {
		return nil, err
	}
	b := newBuilder(s, src)

	f, err := b.find(fieldID, "field")
	if err != nil || f.Kind != Text && f.Kind != List {
		return names, nil
	}

	where, args, err := b.where(Question{}, span{})
	if err != nil {
		return nil, err
	}

	value, from := f.sql, b.from()
	if f.Kind == List {
		value, from = "e.v", from+" cross join lateral ("+f.sql+") e(v)"
	}

	args = append(args, search)
	found, err := a.find(ctx, query{
		source: src, columns: make([]Column, 1), args: args, rows: suggested,
		sql: "select distinct v as c0 from (select " + value + " as v from " + from + where + ") every where strpos(lower(v), lower(?)) > 0 order by 1 limit " + fmt.Sprint(suggested),
	})
	if err != nil {
		return nil, err
	}

	for _, row := range found.rows {
		if name, ok := row[0].(string); ok {
			names = append(names, name)
		}
	}

	return names, nil
}
