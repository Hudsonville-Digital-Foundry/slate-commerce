// Package money converts between amounts in a currency's smallest unit, which
// is how Slate stores every price, and the decimal amounts people read.
package money

import (
	"fmt"
	"strconv"
	"strings"
)

var decimals = map[string]int{
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0, "PYG": 0,
	"RWF": 0, "UGX": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
	"BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3,
}

// Decimals is how many digits follow the decimal point in a currency.
func Decimals(currency string) int {
	if n, ok := decimals[currency]; ok {
		return n
	}

	return 2
}

// Decimal writes an amount without a currency, such as 1250 as "12.50".
func Decimal(amount int64, currency string) string {
	places := Decimals(currency)
	sign := ""

	if amount < 0 {
		sign, amount = "-", -amount
	}

	digits := fmt.Sprintf("%0*d", places+1, amount)
	if places == 0 {
		return sign + digits
	}

	return sign + digits[:len(digits)-places] + "." + digits[len(digits)-places:]
}

// Format writes an amount with its currency, such as "12.50 USD".
func Format(amount int64, currency string) string {
	return Decimal(amount, currency) + " " + currency
}

// The currencies that people know by a sign. The dollars of other countries have
// a letter in front, because they aren't worth the same.
var signs = map[string]string{
	"USD": "$", "EUR": "€", "GBP": "£", "JPY": "¥", "CAD": "CA$", "AUD": "A$", "NZD": "NZ$", "MXN": "MX$", "BRL": "R$", "HKD": "HK$",
	"TWD": "NT$", "INR": "₹", "KRW": "₩", "CNY": "CN¥", "ILS": "₪", "VND": "₫", "PHP": "₱",
}

// Show writes an amount the way it is on a price tag, such as "$1,250.00". The
// checkout does the same in the browser.
func Show(amount int64, currency string) string {
	sign := ""
	if amount < 0 {
		sign, amount = "-", -amount
	}

	whole, fraction, _ := strings.Cut(Decimal(amount, currency), ".")
	for at := len(whole) - 3; at > 0; at -= 3 {
		whole = whole[:at] + "," + whole[at:]
	}
	if fraction != "" {
		whole += "." + fraction
	}

	if symbol, ok := signs[currency]; ok {
		return sign + symbol + whole
	}

	// A space that doesn't break keeps the two on one line...
	return sign + currency + "\u00a0" + whole
}

// Parse reads a decimal amount such as "1,250.5". It refuses more decimal
// places than the currency has, rather than rounding someone's price.
func Parse(text, currency string) (int64, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(text), ",", "")
	whole, fraction, _ := strings.Cut(cleaned, ".")
	fraction = strings.TrimRight(fraction, "0")
	places := Decimals(currency)

	if whole == "" && fraction == "" && !strings.Contains(cleaned, "0") || len(fraction) > places {
		return 0, fmt.Errorf("%q is not an amount in %s", text, currency)
	}

	amount, err := strconv.ParseInt(whole+fraction+strings.Repeat("0", places-len(fraction)), 10, 64)
	if err != nil || strings.ContainsAny(fraction, "+-") {
		return 0, fmt.Errorf("%q is not an amount in %s", text, currency)
	}

	return amount, nil
}

// Share splits an amount in proportion to weights. The parts always add up to
// the amount exactly.
func Share(amount int64, weights []int64) []int64 {
	parts := make([]int64, len(weights))

	var total int64
	for _, weight := range weights {
		total += weight
	}

	if total == 0 {
		return parts
	}

	// Rounding the running total, not each part, leaves no cents over...
	var seen, given int64
	for i, weight := range weights {
		seen += weight
		parts[i] = MulDiv(amount, seen, total) - given
		given += parts[i]
	}

	return parts
}
