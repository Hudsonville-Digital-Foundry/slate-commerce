package lightspeed

import (
	"cmp"
	"context"
	"net/url"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

type sale struct {
	ID           string    `json:"saleID"`
	TicketNumber string    `json:"ticketNumber"`
	TimeStamp    time.Time `json:"timeStamp"`
	CreateTime   string    `json:"createTime"`
	CompleteTime string    `json:"completeTime"`
	Voided       flag      `json:"voided"`
	ShopID       string    `json:"shopID"`
	Discount     decimal   `json:"calcDiscount"`
	Tax1         decimal   `json:"calcTax1"`
	Tax2         decimal   `json:"calcTax2"`
	Total        decimal   `json:"calcTotal"`
	SaleLines    list[struct{ SaleLine list[saleLine] }]
	Customer     list[customer]
}

// customer has lists of what there is only one of, because Lightspeed sends an
// empty text when there is none.
type customer struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Company   string `json:"company"`
	Contact   list[struct {
		Emails    list[struct{ ContactEmail list[email] }]
		Phones    list[struct{ ContactPhone list[phone] }]
		Addresses list[struct{ ContactAddress list[address] }]
	}]
}

type email struct {
	Address string `json:"address"`
}

type phone struct {
	Number string `json:"number"`
}

type address struct {
	Address1    string `json:"address1"`
	Address2    string `json:"address2"`
	City        string `json:"city"`
	State       string `json:"state"`
	Zip         string `json:"zip"`
	CountryCode string `json:"countryCode"`
}

type saleLine struct {
	ID           string  `json:"saleLineID"`
	ItemID       string  `json:"itemID"`
	Quantity     number  `json:"unitQuantity"`
	Price        decimal `json:"unitPrice"`
	LineDiscount decimal `json:"calcLineDiscount"`
	SaleDiscount decimal `json:"calcTransactionDiscount"`
	Tax1         decimal `json:"calcTax1"`
	Tax2         decimal `json:"calcTax2"`
	Item         list[item]
}

const saleRelations = `["SaleLines","SaleLines.Item","Customer","Customer.Contact"]`

// ReadOrders passes on completed sales. A return is a sale of its own, with a
// negative total.
func (c *client) ReadOrders(ctx context.Context, since time.Time, yield func([]connector.Order) error) error {
	shops := map[string]string{}
	err := pages(ctx, c, "Shop", url.Values{}, func(found []shop) error {
		for _, s := range found {
			shops[s.ID] = s.Name
		}

		return nil
	})
	if err != nil {
		return err
	}

	query := url.Values{"completed": {"true"}, "sort": {"timeStamp"}, "load_relations": {saleRelations}}
	if !since.IsZero() {
		query.Set("timeStamp", ">,"+since.Add(-time.Second).UTC().Format(time.RFC3339))
	}

	return pages(ctx, c, "Sale", query, func(sales []sale) error {
		orders := make([]connector.Order, len(sales))
		for i, s := range sales {
			orders[i] = c.describeSale(s, shops[s.ShopID])
		}

		return yield(orders)
	})
}

func (c *client) describeSale(s sale, shop string) connector.Order {
	currency := c.account.Currency
	in := func(amounts ...decimal) (total int64) {
		for _, amount := range amounts {
			total += connector.ParseAmount(connector.Money(string(amount), currency))
		}

		return total
	}

	placed := s.TimeStamp
	for _, text := range []string{s.CompleteTime, s.CreateTime} {
		if at, err := time.Parse(time.RFC3339, text); err == nil {
			placed = at

			break
		}
	}

	described := connector.Order{
		ID: s.ID, Number: "#" + cmp.Or(s.TicketNumber, s.ID), Place: shop, Updated: s.TimeStamp, Placed: placed,
		Currency: currency, Discount: in(s.Discount), Tax: in(s.Tax1, s.Tax2), Total: in(s.Total),
	}

	if s.Voided {
		described.Canceled = &s.TimeStamp
	} else {
		described.Paid, described.PaidAt = true, &placed
	}

	buyer := first(s.Customer)
	contact := first(buyer.Contact)
	home := first(first(contact.Addresses).ContactAddress)

	described.Email = first(first(contact.Emails).ContactEmail).Address
	described.Address = connector.Address{
		FirstName: buyer.FirstName, LastName: buyer.LastName, Company: buyer.Company, Address1: home.Address1, Address2: home.Address2,
		City: home.City, Region: home.State, PostalCode: home.Zip, Country: home.CountryCode,
		Phone: first(first(contact.Phones).ContactPhone).Number,
	}

	for _, l := range first(s.SaleLines).SaleLine {
		product := first(l.Item)
		item := connector.OrderItem{
			ID: l.ID, Title: cmp.Or(product.Description, "Item without a product"), SKU: c.sku(product),
			Price: in(l.Price), Quantity: int64(l.Quantity), Discount: in(l.LineDiscount, l.SaleDiscount), Tax: in(l.Tax1, l.Tax2),
		}
		if l.ItemID != "0" {
			item.VariantID = l.ItemID
		}

		item.Total = item.Price*item.Quantity - item.Discount

		// What came back counts as units with a negative price...
		if item.Quantity < 0 {
			item.Quantity, item.Price = -item.Quantity, -item.Price
		}
		item.Fulfilled = item.Quantity

		described.Items = append(described.Items, item)
	}

	return described
}

func first[T any](records list[T]) (one T) {
	if len(records) > 0 {
		one = records[0]
	}

	return one
}
