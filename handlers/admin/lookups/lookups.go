// Package lookups finds customers and products while staff fill in a form.
package lookups

import (
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type search struct {
	Search string `json:"search"`
}

// customer is what staff need to know that they have the right person.
type customer struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	StoreCredit int64  `json:"store_credit"`
}

const columns = `id, trim(first_name || ' ' || last_name) as name, coalesce(email, '') as email, phone, store_credit`

func IndexCustomers(r *web.Request) *web.Response {
	q, err := r.Query[search]()
	if err != nil {
		return web.Fail(err)
	}

	text := strings.TrimSpace(q.Search)
	found, err := db.Select[customer](r, `
		select `+columns+` from customers
		where strpos(lower(first_name || ' ' || last_name), lower(?)) > 0 or strpos(lower(email), lower(?)) > 0
			or (? <> '' and strpos(regexp_replace(phone, '\D', '', 'g'), ?) > 0)
		order by updated_at desc, id desc limit 10`, text, text, digits(text), digits(text))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": append([]customer{}, found...)})
}

func digits(s string) string {
	return strings.Map(func(c rune) rune {
		if c < '0' || c > '9' {
			return -1
		}

		return c
	}, s)
}

type customerForm struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Email     string `json:"email" transform:"lowercase"`
	Phone     string `json:"phone"`
}

func (f *customerForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.FirstName, rule.Required, rule.Max(100)),
		rule.Field(&f.LastName, rule.Max(100)),
		rule.Field(&f.Email, rule.Email, rule.Max(255)),
		rule.Field(&f.Phone, rule.Max(30)),
	)
}

// StoreCustomer adds someone who is at the counter. They don't need an email
// address.
func StoreCustomer(r *web.Request) *web.Response {
	f, err := r.Validate[customerForm]()
	if err != nil {
		return web.Fail(err)
	}

	added := models.Customer{
		FirstName: strings.TrimSpace(f.FirstName), LastName: strings.TrimSpace(f.LastName), Phone: strings.TrimSpace(f.Phone),
	}
	if email := strings.TrimSpace(f.Email); email != "" {
		added.Email = &email
	}

	err = model.Create(r, &added)
	if db.IsUniqueViolation(err) {
		return web.Invalid("email", "There is a customer with this email address already. Search for it.")
	}
	if err != nil {
		return web.Fail(err)
	}

	found, err := db.SelectOne[customer](r, "select "+columns+" from customers where id = ?", added.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.Created(found)
}

type variant struct {
	ID          int64  `json:"id"`
	ProductID   int64  `json:"product_id"`
	Title       string `json:"title"`
	Variant     string `json:"variant"`
	SKU         string `json:"sku"`
	ProductType string `json:"product_type"`
	Status      string `json:"status"`
	Price       int64  `json:"price"`
	OnHand      int64  `json:"on_hand"`
}

type offered struct {
	variant

	// Offer is what the store pays for a trading card with a market price.
	Offer *singles.Offer `json:"offer"`
}

// IndexVariants finds what the store can have on a shelf, so it leaves out
// bundles.
func IndexVariants(r *web.Request) *web.Response {
	q, err := r.Query[search]()
	if err != nil {
		return web.Fail(err)
	}

	text := strings.TrimSpace(q.Search)
	found, err := db.Select[variant](r, `
		select v.id, v.product_id, p.title, case when p.options = '[]'::jsonb then '' else v.title end as variant, v.sku, p.product_type, p.status, v.price,
			(select coalesce(sum(on_hand), 0)::bigint from inventory_levels where variant_id = v.id) as on_hand
		from variants v join products p on p.id = v.product_id
		where v.deleted_at is null and p.deleted_at is null and p.status <> 'archived' and v.id not in (select bundle_id from bundle_items)
			and (strpos(lower(p.title || ' ' || v.title), lower(?)) > 0 or lower(v.sku) = lower(?) or v.barcode = ? and v.barcode <> '')
		order by p.title, v.position limit 20`, text, text, text)
	if err != nil {
		return web.Fail(err)
	}

	data := make([]offered, len(found))
	for i, v := range found {
		offer, err := singles.OfferOf(r, v.ID)
		if err != nil {
			return web.Fail(err)
		}
		data[i] = offered{v, offer}
	}

	return web.JSON(map[string]any{"data": data})
}
