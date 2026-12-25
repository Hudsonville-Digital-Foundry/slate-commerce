// Package importer moves a store to Slate: from the CSV files that Shopify's
// admin exports, with the column names it uses now and the older ones, or from
// WooCommerce's API. Importing again updates what was made the first time.
package importer

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	Products    = "products"
	Collections = "collections"
	Inventory   = "inventory"
	Customers   = "customers"
	Orders      = "orders"
	Redirects   = "redirects"
	Credit      = "store_credit"
	Singles     = "singles"
	Posts       = "posts"
	Pages       = "pages"
	Points      = "points"

	maxProblems = 200
)

var Kinds = []string{Products, Collections, Inventory, Customers, Orders, Redirects, Credit, Singles, Points, Posts, Pages}

// ErrFile means that the file as a whole can't be read.
var ErrFile = errors.New("this file can't be imported")

type row struct {
	line   int
	values map[string]string
}

// get returns the first of the columns that the file has.
func (r row) get(columns ...string) string {
	value, _ := r.find(columns...)

	return value
}

func (r row) find(columns ...string) (string, bool) {
	for _, column := range columns {
		if value, ok := r.values[column]; ok {
			return value, true
		}
	}

	return "", false
}

type job struct {
	models.Import
}

func (j *job) problem(r row, format string, args ...any) {
	if len(j.Problems.V) < maxProblems {
		j.Problems.V = append(j.Problems.V, fmt.Sprintf("Row %d: ", r.line)+fmt.Sprintf(format, args...))
	}
}

func (j *job) count(created bool) {
	if created {
		j.Created++
	} else {
		j.Updated++
	}
}

// externalID is what an order is called in the store that it came from. Two
// stores can both have an order 1001, so all but the first store's say whose
// it is.
func externalID(ctx context.Context, id string) string {
	if s := store.From(ctx); s.ID != models.FirstStore {
		return fmt.Sprintf("store:%d:%s", s.ID, id)
	}

	return id
}

// Run imports a file into the store that ctx is about. Rows that can't be
// imported are skipped and explained in the result, and never stop the rest.
func Run(ctx context.Context, kind, filename string, file io.Reader) (models.Import, error) {
	rows, err := read(file)
	if err != nil {
		return models.Import{}, err
	}

	j, err := begin(ctx, kind, filename)
	if err != nil {
		return j.Import, err
	}

	switch kind {
	case Products:
		err = j.products(ctx, rows)
	case Collections:
		err = j.collections(ctx, rows)
	case Inventory:
		err = j.inventory(ctx, rows)
	case Customers:
		err = j.customers(ctx, rows)
	case Orders:
		err = j.orders(ctx, rows)
	case Redirects:
		err = j.redirects(ctx, rows)
	case Credit:
		err = j.storeCredit(ctx, rows)
	case Singles:
		err = j.singles(ctx, rows)
	case Posts:
		err = j.articles(ctx, rows, models.ArticlePost)
	case Pages:
		err = j.articles(ctx, rows, models.ArticlePage)
	case Points:
		err = j.points(ctx, rows)
	default:
		err = fmt.Errorf("%w: choose one of %s", ErrFile, strings.Join(Kinds, ", "))
	}

	return j.finish(ctx, err)
}

// begin makes the import's record. It comes first, because its ID makes each
// import's stock changes unique.
func begin(ctx context.Context, kind, filename string) (*job, error) {
	j := &job{models.Import{StoreID: store.From(ctx).ID, Kind: kind, Filename: filename, Status: models.ImportFinished, Problems: db.NewJSON([]string{}), Parts: db.NewJSON([]string{})}}

	return j, model.Create(ctx, &j.Import)
}

func (j *job) finish(ctx context.Context, err error) (models.Import, error) {
	return j.Import, errors.Join(err, model.Save(context.WithoutCancel(ctx), &j.Import))
}

func read(file io.Reader) ([]row, error) {
	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("%w: it has no header row", ErrFile)
	}

	for i, name := range header {
		header[i] = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, "\ufeff")))
		// Matrixify adds the type, as in "Metafield: event.date [date_time]"...
		if strings.HasPrefix(header[i], "metafield: ") {
			header[i], _, _ = strings.Cut(header[i], " [")
		}
	}

	var rows []row
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return rows, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrFile, err)
		}

		line, _ := reader.FieldPos(0)
		r := row{line: line, values: make(map[string]string, len(header))}

		for i, value := range record {
			// Orders have two Phone columns, and the first is the one that counts...
			if i < len(header) {
				if _, seen := r.values[header[i]]; !seen {
					r.values[header[i]] = strings.TrimSpace(value)
				}
			}
		}

		rows = append(rows, r)
	}
}

func require(rows []row, columns ...string) error {
	if len(rows) == 0 {
		return fmt.Errorf("%w: it has no rows", ErrFile)
	}

	if _, ok := rows[0].find(columns...); !ok {
		return fmt.Errorf("%w: it has no %q column, so check that you chose the right kind of file", ErrFile, columns[0])
	}

	return nil
}

// groups splits rows into runs that belong together, keeping their order.
func groups(rows []row, key func(r row) string) [][]row {
	var ordered []string
	byKey := map[string][]row{}

	for _, r := range rows {
		k := key(r)
		if k == "" {
			continue
		}

		if _, seen := byKey[k]; !seen {
			ordered = append(ordered, k)
		}
		byKey[k] = append(byKey[k], r)
	}

	result := make([][]row, len(ordered))
	for i, k := range ordered {
		result[i] = byKey[k]
	}

	return result
}

func list(text string) []string {
	items := []string{}
	for item := range strings.SplitSeq(text, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}

	return items
}

func yes(text string) bool {
	return strings.EqualFold(text, "true") || strings.EqualFold(text, "yes")
}
