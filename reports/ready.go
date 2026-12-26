package reports

import (
	"context"
	"slices"

	"go.laravel.com/db"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Ready is a dashboard that Slate can make for someone. It's theirs to change
// from then on.
type Ready struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Help  string `json:"help"`
	tiles []readyTile
}

type readyTile struct {
	name, chart string
	width       int
	question    Question
}

func figures(ids ...string) (asks []Ask) {
	for _, id := range ids {
		asks = append(asks, Ask{ID: id})
	}

	return asks
}

func by(field string) []Group          { return []Group{{Field: field}} }
func every(step, field string) []Group { return []Group{{Field: field, Step: step}} }

var (
	month = Period{ID: "last_30_days"}
	today = Period{ID: "today"}
	open  = Filter{Field: "status", Operator: "is", Values: []string{"active"}}
)

// ReadyMade lists the dashboards to start with.
var ReadyMade = []Ready{
	{ID: "sales", Name: "How sales are going", Help: "Today and the last 30 days, what sells best, and where it sells.", tiles: []readyTile{
		{"Sales today", ChartNumber, 1, Question{Source: "orders", Figures: figures("sales"), Period: today, Compare: true}},
		{"Paid orders today", ChartNumber, 1, Question{Source: "orders", Figures: figures("orders"), Period: today, Compare: true}},
		{"Average order, last 30 days", ChartNumber, 1, Question{Source: "orders", Figures: figures("average"), Period: month, Compare: true}},
		{"Orders to send", ChartNumber, 1, Question{Source: "orders", Figures: figures("to_send"), Period: Period{ID: "all"}}},
		{"Sales by day", ChartLine, 4, Question{Source: "orders", Figures: figures("sales", "orders"), Groups: every("day", "placed_at"), Period: month, Compare: true}},
		{"Best sellers", ChartBars, 2, Question{Source: "items", Figures: figures("units", "sales"), Groups: by("product"), Period: month}},
		{"Where it was sold", ChartBars, 2, Question{Source: "orders", Figures: figures("sales", "orders"), Groups: by("channel"), Period: month}},
		{"Busiest days of the week", ChartBars, 2, Question{Source: "orders", Figures: figures("placed"), Groups: every("weekday", "placed_at"), Period: Period{ID: "last_90_days"}}},
		{"Sales by product type", ChartBars, 2, Question{Source: "items", Figures: figures("sales", "units"), Groups: by("type"), Period: month}},
	}},
	{ID: "profit", Name: "What you're making", Help: "Your profit and margin, what earns the most, and which products still need a cost.", tiles: []readyTile{
		{"Profit, last 30 days", ChartNumber, 1, Question{Source: "items", Figures: figures("profit"), Period: month, Compare: true}},
		{"Margin, last 30 days", ChartNumber, 1, Question{Source: "items", Figures: figures("margin"), Period: month, Compare: true}},
		{"Sales with a known cost", ChartNumber, 1, Question{Source: "items", Figures: figures("costed"), Period: month}},
		{"Stock at what it cost you", ChartNumber, 1, Question{Source: "products", Figures: figures("cost"), Filters: []Filter{open}}},
		{"Profit by week", ChartLine, 4, Question{Source: "items", Figures: figures("profit", "cost"), Groups: every("week", "placed_at"), Period: Period{ID: "last_12_months"}}},
		{"What earns the most", ChartBars, 2, Question{Source: "items", Figures: figures("profit", "units"), Groups: by("product"), Period: month}},
		{"Profit by product type", ChartTable, 2, Question{Source: "items", Figures: figures("profit", "margin", "costed"), Groups: by("type"), Period: month}},
		{"In stock without a cost", ChartTable, 4, Question{
			Source: "products", Columns: []string{"product", "variant", "sku", "price", "available"}, Sort: &Sort{Column: 4, Descending: true}, Rows: 25,
			Filters: []Filter{open, {"cost", "empty", nil}, {"available", "at_least", []string{"1"}}},
		}},
	}},
	{ID: "stock", Name: "What's on the shelf", Help: "What your stock would sell for, what's running out, and what isn't moving.", tiles: []readyTile{
		{"Units available", ChartNumber, 1, Question{Source: "products", Figures: figures("available"), Filters: []Filter{open}}},
		{"Stock at its selling price", ChartNumber, 1, Question{Source: "products", Figures: figures("value"), Filters: []Filter{open}}},
		{"Sold out", ChartNumber, 1, Question{Source: "products", Figures: figures("sold_out"), Filters: []Filter{open}}},
		{"Products", ChartNumber, 1, Question{Source: "products", Figures: figures("products"), Filters: []Filter{open}}},
		{"Almost gone", ChartTable, 2, Question{
			Source: "products", Columns: []string{"product", "variant", "sku", "available"}, Sort: &Sort{Column: 3}, Rows: 25,
			Filters: []Filter{open, {"available", "at_least", []string{"1"}}, {"available", "at_most", []string{"3"}}},
		}},
		{"In stock, but not sold for 180 days", ChartTable, 2, Question{
			Source: "products", Columns: []string{"product", "variant", "available", "last_sold"}, Sort: &Sort{Column: 2, Descending: true}, Rows: 25,
			Filters: []Filter{open, {"available", "at_least", []string{"1"}}, {"last_sold", "before_days", []string{"180"}}},
		}},
		{"Stock by product type", ChartBars, 2, Question{Source: "products", Figures: figures("value", "available"), Groups: by("type"), Filters: []Filter{open}}},
		{"Stock in and out", ChartTable, 2, Question{Source: "stock_changes", Figures: figures("added", "removed"), Groups: by("kind"), Period: month}},
	}},
	{ID: "customers", Name: "Who's buying", Help: "New customers, the ones who come back, and the ones you may want to write to.", tiles: []readyTile{
		{"New customers", ChartNumber, 1, Question{Source: "customers", Figures: figures("customers"), Period: month, Compare: true}},
		{"Customers who ordered", ChartNumber, 1, Question{Source: "orders", Figures: figures("customers"), Period: month, Compare: true}},
		{"Average spent by a customer", ChartNumber, 1, Question{Source: "customers", Figures: figures("average_spent"), Period: Period{ID: "all"}}},
		{"Store credit they have", ChartNumber, 1, Question{Source: "customers", Figures: figures("store_credit"), Period: Period{ID: "all"}}},
		{"New customers by week", ChartLine, 4, Question{Source: "customers", Figures: figures("customers"), Groups: every("week", "created_at"), Period: Period{ID: "last_12_months"}}},
		{"Best customers", ChartTable, 2, Question{Source: "customers", Columns: []string{"name", "email", "orders", "spent"}, Sort: &Sort{Column: 3, Descending: true}, Rows: 10, Period: Period{ID: "all"}}},
		{"First order or not", ChartBars, 2, Question{Source: "orders", Figures: figures("orders", "sales"), Groups: by("returning"), Period: month}},
	}},
}

// ReadyFor lists the ready-made dashboards that someone may see all of.
func ReadyFor(ctx context.Context, viewer Viewer) []Ready {
	return slices.DeleteFunc(slices.Clone(ReadyMade), func(ready Ready) bool {
		return slices.ContainsFunc(ready.tiles, func(tile readyTile) bool { return tile.question.check(ctx, viewer, "UTC") != nil })
	})
}

// MakeReady gives someone a ready-made dashboard with its reports.
func MakeReady(ctx context.Context, viewer Viewer, id, zone string) (models.Dashboard, error) {
	var dashboard models.Dashboard

	at := slices.IndexFunc(ReadyMade, func(ready Ready) bool { return ready.ID == id })
	if at < 0 {
		return dashboard, &Problem{"ready", "Choose a dashboard to start with."}
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		board := Board{Name: ReadyMade[at].Name}

		for _, tile := range ReadyMade[at].tiles {
			var report models.Report
			if err := Save(ctx, viewer, &report, Draft{Name: tile.name, Chart: tile.chart, TimeZone: zone, Question: tile.question}); err != nil {
				return err
			}

			board.Tiles = append(board.Tiles, Tile{report.ID, tile.width})
		}

		return SaveDashboard(ctx, viewer, &dashboard, board)
	})

	return dashboard, err
}
