package models

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// CustomerLabel is what to call a customer c in SQL. It is Customer.Label, and
// null when there is no customer.
const CustomerLabel = `case when lower(trim(c.first_name || ' ' || c.last_name)) in ('', 'customer')
	then coalesce(nullif(c.email, ''), 'Customer #' || c.id) else trim(c.first_name || ' ' || c.last_name) end`

// Label is what to call the customer. A number tells apart those who gave
// neither a name nor an email address, and some tills name them all "Customer".
func (c Customer) Label() string {
	name := strings.TrimSpace(c.FirstName + " " + c.LastName)
	if strings.EqualFold(name, "customer") {
		name = ""
	}

	email := ""
	if c.Email != nil {
		email = *c.Email
	}

	return cmp.Or(name, email, fmt.Sprintf("Customer #%d", c.ID))
}

var customerNumber = regexp.MustCompile(`(?i)^\s*(?:customer\s*)?#?\s*(\d+)\s*$`)

// CustomerNumber reads the number that staff search for, such as "Customer #12",
// "#12" or "12". It is 0 for anything else.
func CustomerNumber(search string) int64 {
	found := customerNumber.FindStringSubmatch(search)
	if found == nil {
		return 0
	}

	number, err := strconv.ParseInt(found[1], 10, 64)
	if err != nil {
		return 0
	}

	return number
}

var notDigits = regexp.MustCompile(`\D`)

// PhoneDigits are the digits of a phone number that staff search for, or empty
// when the text has letters and so can't be one.
func PhoneDigits(search string) string {
	if strings.ContainsFunc(search, func(r rune) bool { return r >= 'A' }) {
		return ""
	}

	return notDigits.ReplaceAllString(search, "")
}
