package reports

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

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

// Text writes a value the way people read it.
func (a Answer) Text(column Column, value any) string {
	switch value := value.(type) {
	case nil:
		if column.Group {
			return "Not filled in"
		}

		return "–"
	case int:
		return a.Text(column, float64(value))
	case float64:
		if column.Kind == Money {
			return grouped(money.Decimal(int64(math.Round(value)), a.Currency)) + " " + a.Currency
		}

		text := grouped(strconv.FormatFloat(math.Round(value*100)/100, 'f', -1, 64))
		if column.Kind == Percent {
			text += "%"
		}

		return text
	case string:
		if value == "" {
			return a.Text(column, nil)
		}
		if column.Step == "hour_of_day" {
			if hour, err := time.Parse("15", fmt.Sprintf("%02s", value)); err == nil {
				return hour.Format("3 PM")
			}
		}
		if column.Kind == Time && column.Step != "weekday" {
			return readable(column.Step, value)
		}
	}

	text := a.cell(column, value)
	if text == "'"+fmt.Sprint(value) {
		return text[1:]
	}

	return text
}

func readable(step, value string) string {
	at, err := time.Parse(time.DateOnly, value)
	if err != nil {
		if at, err = time.Parse("2006-01-02T15:04", value[:min(len(value), 16)]); err != nil {
			return value
		}

		return at.Format("Jan 2, 2006, 3:04 PM")
	}

	switch step {
	case "week":
		return "Week of " + at.Format("Jan 2, 2006")
	case "month":
		return at.Format("January 2006")
	case "quarter":
		return fmt.Sprintf("Q%d %d", (int(at.Month())+2)/3, at.Year())
	case "year":
		return at.Format("2006")
	}

	return at.Format("Mon, Jan 2, 2006")
}

// grouped puts commas in a number, such as 1,250.50.
func grouped(number string) string {
	whole, rest, cut := strings.Cut(number, ".")
	sign := ""
	if strings.HasPrefix(whole, "-") {
		sign, whole = "-", whole[1:]
	}

	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if cut {
		whole += "." + rest
	}

	return sign + whole
}
