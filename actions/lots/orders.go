package lots

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Order is how a lot is sold to a customer who gets an order for it.
type Order struct {
	CustomerID int64
	// Price is for all cards together, before delivery and tax.
	Price         int64
	ShippingTotal int64
	Address       models.Address
	PONumber      string
	Note          string
	UserID        int64
}

// Quote works out what the order for a lot would come to.
func Quote(ctx context.Context, lot models.Lot, order Order) (checkout.Quote, error) {
	ctx, err := store.On(ctx, lot.StoreID)
	if err != nil {
		return checkout.Quote{}, err
	}

	entry, _, err := entryFor(ctx, lot, order)
	if err != nil {
		return checkout.Quote{}, err
	}

	quote, err := checkout.PriceEntry(ctx, entry)
	// The cards look sold out because this lot holds them...
	quote.Problems = slices.DeleteFunc(quote.Problems, func(p checkout.Problem) bool { return strings.HasPrefix(p.Field, "lines.") })

	return quote, err
}

// SellAsOrder places an order for the cards of a lot. The order holds them from
// then on, until they are sent.
func SellAsOrder(ctx context.Context, lotID int64, order Order) (models.Order, error) {
	var placed models.Order

	err := change(ctx, lotID, func(ctx context.Context, lot models.Lot) error {
		ctx, err := store.On(ctx, lot.StoreID)
		if err != nil {
			return err
		}

		entry, titles, err := entryFor(ctx, lot, order)
		if err != nil {
			return err
		}

		cards, err := cardsOf(ctx, lotID)
		if err != nil {
			return err
		}

		if err := checkLocations(ctx, cards); err != nil {
			return err
		}

		if err := inventory.Apply(ctx, moves(cards, lot, models.MovementReleased, 0, -1, &order.UserID)...); err != nil {
			return err
		}

		if placed, err = checkout.Enter(ctx, entry); err != nil {
			return aboutCard(err, titles)
		}

		if err := keepWorth(ctx, lotID); err != nil {
			return err
		}

		customer, err := model.Query[models.Customer]().With("company").Find(ctx, order.CustomerID)
		if err != nil {
			return err
		}

		buyer := strings.TrimSpace(customer.FirstName + " " + customer.LastName)
		if customer.Company != nil {
			buyer = customer.Company.Name
		}

		return model.Update(ctx, &lot, db.Values{
			"status": models.LotSold, "sold_at": date.Now(ctx), "price": order.Price, "buyer": buyer, "order_id": placed.ID,
		})
	})

	return placed, err
}

// checkLocations refuses cards that an order can't take, because they are where
// the store doesn't sell online from.
func checkLocations(ctx context.Context, cards []models.LotCard) error {
	ids := []int64{}
	for _, c := range cards {
		if c.Quantity > 0 {
			ids = append(ids, c.LocationID)
		}
	}

	away, err := model.Query[models.Location]().WhereIn("id", ids).WhereEq("sells_online", false).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	return &Problem{"lines", "Some of these cards are at " + away.Name + ", which doesn't sell online. Orders can only take cards from locations that do."}
}

// aboutCard names the card that a refused line is about.
func aboutCard(err error, titles []string) error {
	problem, ok := errors.AsType[*checkout.Problem](err)
	if !ok || !strings.HasPrefix(problem.Field, "lines.") {
		return err
	}

	number, _, _ := strings.Cut(strings.TrimPrefix(problem.Field, "lines."), ".")
	if i, err := strconv.Atoi(number); err == nil && i < len(titles) {
		return &Problem{"lines", titles[i] + ": " + problem.Message}
	}

	return &Problem{"lines", problem.Message}
}

// priced is how many copies of a card an order has, and what one is worth.
type priced struct {
	VariantID int64
	Title     string
	Quantity  int64
	Worth     int64
}

// entryFor also returns the card of each line.
func entryFor(ctx context.Context, lot models.Lot, order Order) (checkout.Entry, []string, error) {
	entry := checkout.Entry{
		CustomerID: order.CustomerID, Address: order.Address, ShippingTotal: order.ShippingTotal, PONumber: order.PONumber,
		Note: order.Note, UserID: order.UserID,
	}

	if order.Price < 0 {
		return entry, nil, &Problem{"price", "A price can't be negative."}
	}

	cards, err := db.Select[priced](ctx, `
		select c.variant_id, p.title, sum(c.quantity)::bigint as quantity, `+worth+` as worth
		from lot_cards c join variants v on v.id = c.variant_id join products p on p.id = v.product_id
			left join card_variants cv on cv.variant_id = v.id
		where c.lot_id = ? and c.quantity > 0
		group by c.variant_id, p.title, v.price, cv.market_price order by p.title, c.variant_id`, lot.ID)
	if err != nil {
		return entry, nil, err
	}
	if len(cards) == 0 {
		return entry, nil, &Problem{"lines", "Put cards in the lot before you sell it."}
	}

	var titles []string
	entry.Lines, titles = linesOf(cards, order.Price)

	return entry, titles, nil
}

// linesOf spreads the price of a lot over its cards by what they are worth. The
// lines add up to it exactly, so one card may be on two lines, a cent apart.
func linesOf(cards []priced, price int64) ([]checkout.EntryLine, []string) {
	var total int64
	for _, c := range cards {
		total += c.Worth * c.Quantity
	}

	units, left := make([]int64, len(cards)), price
	for i, c := range cards {
		if total > 0 {
			units[i] = price * c.Worth / total
		}
		left -= units[i] * c.Quantity
	}

	// Without any value, all cards cost the same...
	if total == 0 {
		var copies int64
		for _, c := range cards {
			copies += c.Quantity
		}
		for i := range units {
			units[i] = price / copies
		}
		left = price % copies
	}

	lines, titles := []checkout.EntryLine{}, []string{}
	add := func(c priced, quantity, unit int64) {
		if quantity > 0 {
			lines = append(lines, checkout.EntryLine{VariantID: c.VariantID, Quantity: quantity, UnitPrice: &unit})
			titles = append(titles, c.Title)
		}
	}

	for i, c := range cards {
		dearer := min(left, c.Quantity)
		left -= dearer
		add(c, dearer, units[i]+1)
		add(c, c.Quantity-dearer, units[i])
	}

	return lines, titles
}

// undoOrder puts the cards of a canceled order back in their lot, and returns
// how many aren't there anymore.
func undoOrder(ctx context.Context, lot models.Lot, userID *int64) (int64, error) {
	order, err := model.Find[models.Order](ctx, *lot.OrderID)
	if err != nil {
		return 0, err
	}
	if order.Status != models.OrderCanceled {
		return 0, &Problem{"lot", "Cancel order " + order.Number + " first. Then you can put its cards back in the lot."}
	}

	cards, err := cardsOf(ctx, lot.ID)
	if err != nil {
		return 0, err
	}

	if _, err := model.Query[models.LotCard]().WhereEq("lot_id", lot.ID).Update(ctx, db.Values{"quantity": 0}); err != nil {
		return 0, err
	}

	short, err := put(ctx, lot, wantedOf(cards), userID)
	missing := int64(0)
	for _, s := range short {
		missing += s.Missing
	}
	if err != nil {
		return 0, err
	}

	_, err = model.Query[models.LotCard]().WhereEq("lot_id", lot.ID).WhereEq("quantity", 0).WhereEq("bought", 0).Delete(ctx)

	return missing, err
}
