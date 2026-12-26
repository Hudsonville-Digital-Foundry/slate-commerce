package reports

import (
	"encoding/csv"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/money"
)

// FileRows is how many rows a file has at most.
const FileRows = 100_000

// WriteCSV writes an answer for a spreadsheet.
func (a Answer) WriteCSV(to io.Writer) error {
	out := csv.NewWriter(to)

	header := make([]string, len(a.Columns))
	for i, column := range a.Columns {
		header[i] = column.Name
		if column.Kind == Money {
			header[i] += " (" + a.Currency + ")"
		}
	}
	if err := out.Write(header); err != nil {
		return err
	}

	for _, row := range a.Rows {
		cells := make([]string, len(row))
		for i, value := range row {
			cells[i] = a.cell(a.Columns[i], value)
		}
		if err := out.Write(cells); err != nil {
			return err
		}
	}

	out.Flush()

	return out.Error()
}

var weekdays = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}

func (a Answer) cell(column Column, value any) string {
	switch value := value.(type) {
	case float64:
		if column.Kind == Money {
			return money.Decimal(int64(value), a.Currency)
		}

		return strconv.FormatFloat(value, 'f', -1, 64)
	case int:
		return a.cell(column, float64(value))
	case bool:
		if value {
			return "Yes"
		}

		return "No"
	case string:
		if at := slices.IndexFunc(column.Options, func(o Option) bool { return o.Value == value }); at >= 0 {
			return column.Options[at].Name
		}
		if day, err := strconv.Atoi(value); err == nil && column.Step == "weekday" && day >= 1 && day <= 7 {
			return weekdays[day-1]
		}
		if column.Kind == Time {
			return strings.Replace(value, "T", " ", 1)
		}

		return safe(value)
	}

	return ""
}

// safe keeps a spreadsheet from running text as a formula.
func safe(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}

	return text
}
