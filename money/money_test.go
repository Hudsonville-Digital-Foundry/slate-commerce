package money

import (
	"testing"
)

func TestParseAndDecimal(t *testing.T) {
	for _, c := range []struct {
		text, currency string
		want           int64
		written        string
	}{
		{"12.50", "USD", 1250, "12.50"},
		{"1,250.5", "USD", 125050, "1250.50"},
		{"0.05", "USD", 5, "0.05"},
		{".5", "USD", 50, "0.50"},
		{"0", "USD", 0, "0.00"},
		{"1500", "JPY", 1500, "1500"},
		{"1.234", "KWD", 1234, "1.234"},
		{"3.000", "USD", 300, "3.00"},
	} {
		got, err := Parse(c.text, c.currency)
		if err != nil || got != c.want {
			t.Errorf("Parse(%q, %s) = %d, %v; want %d", c.text, c.currency, got, err, c.want)
		}

		if written := Decimal(got, c.currency); written != c.written {
			t.Errorf("Decimal(%d, %s) = %q; want %q", got, c.currency, written, c.written)
		}
	}
}

func TestParseRefusesWhatIsNotAnAmount(t *testing.T) {
	for _, text := range []string{"", ".", "abc", "1.234", "1.-5", "1.2.3"} {
		if got, err := Parse(text, "USD"); err == nil {
			t.Errorf("Parse(%q) = %d; want an error", text, got)
		}
	}
}

func TestShareAddsUpExactly(t *testing.T) {
	for _, c := range []struct {
		amount  int64
		weights []int64
	}{
		{100, []int64{1, 1, 1}}, {1, []int64{5, 5, 5}}, {999, []int64{1250, 1, 4999}}, {0, []int64{1, 2}}, {7, []int64{0, 3, 0}},
	} {
		var sum int64
		for i, part := range Share(c.amount, c.weights) {
			sum += part

			if part < 0 || c.weights[i] == 0 && part != 0 {
				t.Errorf("Share(%d, %v) gave %d to weight %d", c.amount, c.weights, part, c.weights[i])
			}
		}

		if sum != c.amount {
			t.Errorf("Share(%d, %v) adds up to %d", c.amount, c.weights, sum)
		}
	}
}

func TestShowWritesAPriceTag(t *testing.T) {
	for want, amount := range map[string]struct {
		amount   int64
		currency string
	}{
		"$9.00": {900, "USD"}, "$1,234,567.89": {123456789, "USD"}, "-$5.00": {-500, "USD"}, "€0.05": {5, "EUR"},
		"¥1,200": {1200, "JPY"}, "CA$100.00": {10000, "CAD"}, "SEK\u00a012.50": {1250, "SEK"},
	} {
		if got := Show(amount.amount, amount.currency); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
