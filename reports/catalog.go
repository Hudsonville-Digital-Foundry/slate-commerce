// Package reports answers the questions that staff put together themselves
// about what Slate keeps, for their reports and dashboards.
//
// A question names sources, fields and figures from the lists in this package,
// and never holds SQL. What someone gets to see depends on their permissions at
// the moment they look, whoever made the report.
package reports

import (
	"context"
	"slices"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

// Kind says how to compare a value and how to show it.
type Kind string

const (
	Text   Kind = "text"
	Choice Kind = "choice"
	YesNo  Kind = "yes_no"
	Number Kind = "number"
	Money  Kind = "money"
	// Percent is a share, where 100 is all of it.
	Percent Kind = "percent"
	Time    Kind = "time"
	// List holds several texts, such as tags. It can be shown and filtered, but
	// not grouped by, because one record would count more than once.
	List Kind = "list"
)

// Option is a value that a field can have.
type Option struct {
	Value string `json:"value"`
	Name  string `json:"name"`
}

// Field is something that every record of a source has.
type Field struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
	// Options are all the values of a Choice.
	Options []Option `json:"options,omitempty"`

	// sql is an expression, or for a List a query of one column.
	sql string
	// join is the part of the source's joins that sql needs, or empty.
	join string
	// needs is what someone must be allowed besides what the source needs.
	needs access.Permission
	// also is a second permission that it takes.
	also access.Permission
	// totals is what someone must be allowed to add it up.
	totals access.Permission
}

// Figure is a ready-made total of a source.
type Figure struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
	// Adds says that the figures of two groups add up to that of both.
	Adds bool `json:"adds"`

	sql   string
	join  string
	needs access.Permission
	also  access.Permission
}

// Source is a kind of record that a question can be about.
type Source struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Help string `json:"help"`
	// Group is the heading that it is listed under.
	Group string `json:"group"`
	// Date is the field that a period is about, or empty when a source is only
	// about now.
	Date    string   `json:"date"`
	Fields  []Field  `json:"fields"`
	Figures []Figure `json:"figures"`
	// ByStore says that its records belong to one store each.
	ByStore bool `json:"by_store"`

	needs access.Permission
	// also is a second permission that it takes.
	also access.Permission
	// desk is the pages that have to be in the admin for it to be offered, or empty.
	desk string
	// from is the table with an alias, and joins what it can be joined with.
	from  string
	joins map[string]string
	// where leaves out records that don't count, or is empty.
	where string
	// store and currency are columns, or empty.
	store    string
	currency string
	// tables are the ones to watch for changes.
	tables []string
}

func (s Source) field(id string) (Field, bool) {
	at := slices.IndexFunc(s.Fields, func(f Field) bool { return f.ID == id })
	if at < 0 {
		return Field{}, false
	}

	return s.Fields[at], true
}

func (s Source) figure(id string) (Figure, bool) {
	at := slices.IndexFunc(s.Figures, func(f Figure) bool { return f.ID == id })
	if at < 0 {
		return Figure{}, false
	}

	return s.Figures[at], true
}

func source(id string) (Source, bool) {
	at := slices.IndexFunc(Sources, func(s Source) bool { return s.ID == id })
	if at < 0 {
		return Source{}, false
	}

	return Sources[at], true
}

// Offered lists what someone can build a report from. What a module keeps isn't
// offered while it is off, except to a report that is about it already.
func Offered(ctx context.Context, viewer Viewer, current string) ([]Source, error) {
	desks, err := module.From(ctx).Desks(ctx)
	if err != nil {
		return nil, err
	}

	offered := []Source{}

	for _, s := range Sources {
		if !viewer.may(s.needs, s.also) {
			continue
		}
		if s.desk != "" && s.ID != current && !slices.Contains(desks, s.desk) {
			continue
		}

		s.ByStore = s.store != ""
		s.Fields = slices.DeleteFunc(slices.Clone(s.Fields), func(f Field) bool { return !viewer.may(f.needs, f.also) })
		s.Figures = slices.DeleteFunc(slices.Clone(s.Figures), func(f Figure) bool { return !viewer.may(f.needs, f.also) })
		offered = append(offered, s)
	}

	return offered, nil
}
