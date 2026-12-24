package accounts

import (
	"cmp"
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Person is how another system's list describes a customer. Any part may be
// missing.
type Person struct {
	FirstName string
	LastName  string
	Email     string
	Phone     string
}

// Match finds the customer that a list means, or adds them. It goes by email
// address, then by phone number, and by name only when there is neither. When it
// isn't clear who is meant, it returns a Problem rather than guessing.
func Match(ctx context.Context, p Person) (customer models.Customer, created bool, err error) {
	email, phone := strings.ToLower(strings.TrimSpace(p.Email)), lastDigits(p.Phone)

	if email != "" {
		customer, err = model.Query[models.Customer]().WhereEq("email", email).First(ctx)
		if !db.IsNotFound(err) {
			return customer, false, err
		}
	}

	query := model.Query[models.Customer]()

	switch {
	case phone != "" && email != "":
		// Whoever has another address is someone else at the same number...
		query = query.WhereRaw("right(regexp_replace(phone, '\\D', '', 'g'), 10) = ? and email is null", phone)
	case phone != "":
		query = query.WhereRaw("right(regexp_replace(phone, '\\D', '', 'g'), 10) = ?", phone)
	case email != "":
		query = query.WhereRaw("false")
	case fullName(p.FirstName, p.LastName) != "":
		query = query.WhereRaw("lower(trim(first_name || ' ' || last_name)) = lower(?)", fullName(p.FirstName, p.LastName))
	default:
		return customer, false, &Problem{"customer", "it doesn't say who the customer is."}
	}

	found, err := query.OrderBy("id").Limit(2).Get(ctx)
	if err != nil {
		return customer, false, err
	}

	switch len(found) {
	case 1:
		if known := fullName(found[0].FirstName, found[0].LastName); known != "" && !strings.EqualFold(known, cmp.Or(fullName(p.FirstName, p.LastName), known)) {
			return customer, false, &Problem{"customer", known + " has this phone number. Add an email address, or correct the name."}
		}

		if email != "" {
			err = model.Update(ctx, &found[0], db.Values{"email": email})
		}

		return found[0], false, err
	case 2:
		return customer, false, &Problem{"customer", "several customers have this phone number or name. Add an email address."}
	}

	customer = models.Customer{FirstName: strings.TrimSpace(p.FirstName), LastName: strings.TrimSpace(p.LastName), Phone: strings.TrimSpace(p.Phone)}
	if email != "" {
		customer.Email = &email
	}

	return customer, true, model.Create(ctx, &customer)
}

func fullName(first, last string) string { return strings.TrimSpace(first + " " + last) }

// lastDigits leaves out country codes, which people write in different ways.
func lastDigits(phone string) string {
	d := digits(phone)
	if len(d) < 7 {
		return ""
	}

	return d[max(len(d)-10, 0):]
}
