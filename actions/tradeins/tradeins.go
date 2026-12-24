// Package tradeins buys things from customers, for money or for store credit.
package tradeins

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Problem is something about an offer that staff have to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Offer is what the store wants to pay for what a customer brought.
type Offer struct {
	// Key makes repeating a new offer safe. A random one is used when it is empty.
	Key        string
	CustomerID int64
	LocationID int64
	Note       string
	Items      []Item
	// UserID is the member of staff who made it.
	UserID *int64
}

type Item struct {
	// Key is kept when it is given, and a random one is used otherwise.
	Key string `json:"key"`
	// VariantID is nil for something that the store doesn't sell yet.
	VariantID   *int64 `json:"variant_id"`
	Title       string `json:"title"`
	ProductType string `json:"product_type"`
	Condition   string `json:"condition"`
	Quantity    int64  `json:"quantity"`
	Price       int64  `json:"price"`
	Cash        int64  `json:"cash"`
	Credit      int64  `json:"credit"`
}

const (
	mostItems = 1000
	mostUnits = 100_000
	// Larger amounts are typing mistakes, and could overflow when added up.
	mostMoney = 100_000_000_00
)

func check(ctx context.Context, offer Offer) error {
	if len(offer.Items) == 0 {
		return &Problem{"items", "Add what the customer brought."}
	}

	if len(offer.Items) > mostItems {
		return &Problem{"items", "Split this into offers of up to 1,000 lines."}
	}

	if known, err := model.Query[models.Customer]().WhereEq("id", offer.CustomerID).Exists(ctx); err != nil {
		return err
	} else if !known {
		return &Problem{"customer_id", "Choose a customer."}
	}

	if known, err := models.Kept[models.Location]().WhereEq("id", offer.LocationID).Exists(ctx); err != nil {
		return err
	} else if !known {
		return &Problem{"location_id", "Choose where the items go."}
	}

	var chosen []int64
	for i, item := range offer.Items {
		field := "items." + strconv.Itoa(i)

		switch {
		case item.VariantID == nil && strings.TrimSpace(item.Title) == "":
			return &Problem{field + ".title", "Say what this is."}
		case len(item.Title) > 255 || len(item.ProductType) > 255 || len(item.Condition) > 255 || len(item.Key) > 100:
			return &Problem{field + ".title", "Use a shorter text."}
		case item.Quantity < 1 || item.Quantity > mostUnits:
			return &Problem{field + ".quantity", "Enter how many there are."}
		case min(item.Price, item.Cash, item.Credit) < 0 || max(item.Price, item.Cash, item.Credit) > mostMoney:
			return &Problem{field + ".price", "Check the amounts."}
		}

		if item.VariantID != nil && !slices.Contains(chosen, *item.VariantID) {
			chosen = append(chosen, *item.VariantID)
		}
	}

	known, err := models.Kept[models.Variant]().WhereIn("id", chosen).Count(ctx)
	if err == nil && int(known) != len(chosen) {
		return &Problem{"items", "One of these products was deleted. Remove it and add it again."}
	}

	return err
}

// Create saves an offer that the customer hasn't answered yet.
func Create(ctx context.Context, offer Offer) (models.TradeIn, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.TradeIn, error) { return create(ctx, offer) })
}

func create(ctx context.Context, offer Offer) (models.TradeIn, error) {
	offer.Key = cmp.Or(offer.Key, rand.Text())

	// Two requests with the same key wait for each other...
	if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended('trade-in:' || ?, 0))", offer.Key); err != nil {
		return models.TradeIn{}, err
	}

	if again, err := model.Query[models.TradeIn]().WhereEq("key", offer.Key).First(ctx); !db.IsNotFound(err) {
		return again, err
	}

	if err := check(ctx, offer); err != nil {
		return models.TradeIn{}, err
	}

	number, err := db.SelectOne[int64](ctx, "select nextval('trade_in_numbers')")
	if err != nil {
		return models.TradeIn{}, err
	}

	tradeIn := models.TradeIn{
		Key: offer.Key, Number: "T" + strconv.FormatInt(number, 10), CustomerID: offer.CustomerID, LocationID: offer.LocationID,
		UserID: offer.UserID, Status: models.TradeInOffered, Currency: store.From(ctx).Currency, Note: strings.TrimSpace(offer.Note),
	}
	if err := model.Create(ctx, &tradeIn); err != nil {
		return tradeIn, err
	}

	return tradeIn, saveItems(ctx, tradeIn.ID, offer.Items)
}

func saveItems(ctx context.Context, tradeInID int64, items []Item) error {
	for i, item := range items {
		err := model.Create(ctx, &models.TradeInItem{
			TradeInID: tradeInID, Key: cmp.Or(item.Key, rand.Text()), VariantID: item.VariantID, Title: strings.TrimSpace(item.Title),
			ProductType: strings.TrimSpace(item.ProductType), Condition: strings.TrimSpace(item.Condition), Quantity: item.Quantity,
			Price: item.Price, Cash: item.Cash, Credit: item.Credit, Position: i,
		})
		if db.IsUniqueViolation(err) {
			return &Problem{"items." + strconv.Itoa(i) + ".key", "This line was recorded before."}
		}
		if err != nil {
			return err
		}
	}

	return nil
}

func lock(ctx context.Context, id int64) (models.TradeIn, error) {
	tradeIn, err := model.Query[models.TradeIn]().LockForUpdate().Find(ctx, id)
	if err == nil && tradeIn.Status != models.TradeInOffered {
		return tradeIn, &Problem{"offer", "This offer was already " + tradeIn.Status + "."}
	}

	return tradeIn, err
}

// Update changes an offer that the customer hasn't answered yet.
func Update(ctx context.Context, id int64, offer Offer) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		tradeIn, err := lock(ctx, id)
		if err != nil {
			return err
		}

		if err := check(ctx, offer); err != nil {
			return err
		}

		if _, err := model.Query[models.TradeInItem]().WhereEq("trade_in_id", id).Delete(ctx); err != nil {
			return err
		}

		if err := saveItems(ctx, id, offer.Items); err != nil {
			return err
		}

		return model.Update(ctx, &tradeIn, db.Values{
			"customer_id": offer.CustomerID, "location_id": offer.LocationID, "note": strings.TrimSpace(offer.Note),
		})
	})
}

func Decline(ctx context.Context, id int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		tradeIn, err := lock(ctx, id)
		if err != nil {
			return err
		}

		return model.Update(ctx, &tradeIn, db.Values{"status": models.TradeInDeclined, "decided_at": date.Now(ctx)})
	})
}

// Accept pays the customer and puts what they brought into stock.
func Accept(ctx context.Context, id int64, payout string, userID *int64) (models.TradeIn, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.TradeIn, error) {
		tradeIn, err := lock(ctx, id)
		if err != nil {
			return tradeIn, err
		}

		err = accept(ctx, &tradeIn, payout, date.Now(ctx), userID)

		return tradeIn, err
	})
}

// Record saves an offer that a customer accepted earlier, such as at a register
// without a connection. It takes the amounts as they are. Repeating it with the
// same Offer.Key does nothing.
func Record(ctx context.Context, offer Offer, payout string, acceptedAt time.Time) (models.TradeIn, error) {
	if offer.Key == "" {
		return models.TradeIn{}, &Problem{"key", "Give the trade-in a key."}
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.TradeIn, error) {
		tradeIn, err := create(ctx, offer)
		if err != nil || tradeIn.Status != models.TradeInOffered {
			return tradeIn, err
		}

		err = accept(ctx, &tradeIn, payout, acceptedAt, offer.UserID)

		return tradeIn, err
	})
}

func accept(ctx context.Context, tradeIn *models.TradeIn, payout string, at time.Time, userID *int64) error {
	if !slices.Contains([]string{models.PayoutCash, models.PayoutCredit, models.PayoutCheck}, payout) {
		return &Problem{"payout", "Choose how to pay the customer."}
	}

	items, err := model.Query[models.TradeInItem]().WhereEq("trade_in_id", tradeIn.ID).OrderBy("position").Get(ctx)
	if err != nil {
		return err
	}

	var total int64
	movements := make([]inventory.Movement, len(items))

	for i := range items {
		item := &items[i]
		total += item.Paid(payout) * item.Quantity

		variantID, err := variantOf(ctx, *tradeIn, item)
		if err != nil {
			return err
		}

		movements[i] = inventory.Movement{
			VariantID: variantID, LocationID: tradeIn.LocationID, OnHand: item.Quantity, Kind: models.MovementReceived,
			Reason: "Trade-in " + tradeIn.Number, Key: "trade-in:" + item.Key, Cause: inventory.Cause{UserID: userID},
		}
	}

	if err := inventory.Apply(ctx, movements...); err != nil {
		return err
	}

	if payout == models.PayoutCredit && total > 0 {
		err := credit.Add(ctx, credit.Entry{
			CustomerID: tradeIn.CustomerID, Amount: total, Kind: models.CreditTradeIn, Note: "Trade-in " + tradeIn.Number,
			Key: "trade-in:" + tradeIn.Key, UserID: userID, HappenedAt: at,
		})
		if err != nil {
			return err
		}
	}

	return model.Update(ctx, tradeIn, db.Values{"status": models.TradeInAccepted, "payout": payout, "total": total, "decided_at": at})
}

// variantOf finds what an item goes into stock as. Something new becomes a
// draft product, so that staff can add pictures before it is for sale.
func variantOf(ctx context.Context, tradeIn models.TradeIn, item *models.TradeInItem) (int64, error) {
	if item.VariantID != nil {
		known, err := models.Kept[models.Variant]().WhereEq("id", *item.VariantID).Exists(ctx)
		if err == nil && !known {
			return 0, &Problem{"items." + strconv.Itoa(item.Position) + ".title", item.Title + " was deleted. Remove it and add it again."}
		}

		return *item.VariantID, err
	}

	product := catalog.Product{
		Title: item.Title, ProductType: item.ProductType, Status: models.ProductDraft,
		// Used things often share a title...
		Handle: fmt.Sprintf("%s %s %d", item.Title, tradeIn.Number, item.Position+1),
	}
	variant := catalog.Variant{Price: item.Price, TrackInventory: true, RequiresShipping: true, Taxable: true}

	if item.Condition != "" {
		product.Options, variant.OptionValues = []string{models.ConditionOption}, []string{item.Condition}
	}
	product.Variants = []catalog.Variant{variant}

	saved, err := catalog.Save(ctx, product)
	if err != nil {
		return 0, err
	}

	variantID, err := models.Kept[models.Variant]().WhereEq("product_id", saved.ID).Value[int64](ctx, "id")
	if err != nil {
		return 0, err
	}

	return variantID, model.Update(ctx, item, db.Values{"variant_id": variantID})
}
