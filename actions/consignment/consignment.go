// Package consignment sells things for customers who stay the owner until
// someone buys them, and keeps track of what the store owes those customers.
package consignment

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Problem is something about a request that staff have to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Agreement is what a customer brings to sell.
type Agreement struct {
	// Key makes repeating it safe. A random one is used when it is empty.
	Key         string
	CustomerID  int64
	LocationID  int64
	WaitingDays int64
	EndsAt      time.Time
	Note        string
	Items       []Item
	// UserID is the member of staff who took it in.
	UserID *int64
}

type Item struct {
	// Key is kept when it is given, and a random one is used otherwise.
	Key         string `json:"key"`
	Title       string `json:"title"`
	ProductType string `json:"product_type"`
	Condition   string `json:"condition"`
	Quantity    int64  `json:"quantity"`
	Price       int64  `json:"price"`
	// SharePPM is the owner's part of a sale, in millionths.
	SharePPM int64 `json:"share_ppm"`
}

const (
	mostItems = 1000
	mostUnits = 100_000
	mostMoney = 100_000_000_00
	mostDays  = 365
)

func check(ctx context.Context, a Agreement) error {
	if len(a.Items) == 0 {
		return &Problem{"items", "Add what the customer brought."}
	}

	if len(a.Items) > mostItems {
		return &Problem{"items", "Split this into agreements of up to 1,000 lines."}
	}

	if known, err := model.Query[models.Customer]().WhereEq("id", a.CustomerID).Exists(ctx); err != nil {
		return err
	} else if !known {
		return &Problem{"customer_id", "Choose a customer."}
	}

	if known, err := models.Kept[models.Location]().WhereEq("id", a.LocationID).Exists(ctx); err != nil {
		return err
	} else if !known {
		return &Problem{"location_id", "Choose where the items go."}
	}

	if err := checkTerms(ctx, a.WaitingDays, a.EndsAt); err != nil {
		return err
	}

	for i, item := range a.Items {
		field := "items." + strconv.Itoa(i)

		switch {
		case strings.TrimSpace(item.Title) == "":
			return &Problem{field + ".title", "Say what this is."}
		case len(item.Title) > 255 || len(item.ProductType) > 255 || len(item.Condition) > 255 || len(item.Key) > 100:
			return &Problem{field + ".title", "Use a shorter text."}
		case item.Quantity < 1 || item.Quantity > mostUnits:
			return &Problem{field + ".quantity", "Enter how many there are."}
		case item.Price < 0 || item.Price > mostMoney:
			return &Problem{field + ".price", "Check the price."}
		case item.SharePPM < 0 || item.SharePPM > 1_000_000:
			return &Problem{field + ".share_ppm", "Enter a percentage from 0 to 100."}
		}
	}

	return nil
}

func checkTerms(ctx context.Context, waitingDays int64, endsAt time.Time) error {
	if waitingDays < 0 || waitingDays > mostDays {
		return &Problem{"waiting_days", "Enter a number of days up to 365."}
	}

	if endsAt.Before(date.Now(ctx)) {
		return &Problem{"ends_at", "Choose a day in the future."}
	}

	return nil
}

// Create takes the items into stock as products of their own, which are drafts
// until staff publish them.
func Create(ctx context.Context, a Agreement) (models.Consignment, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.Consignment, error) {
		a.Key = cmp.Or(a.Key, rand.Text())

		// Two requests with the same key wait for each other...
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended('consignment:' || ?, 0))", a.Key); err != nil {
			return models.Consignment{}, err
		}

		if again, err := model.Query[models.Consignment]().WhereEq("key", a.Key).First(ctx); !db.IsNotFound(err) {
			return again, err
		}

		if err := check(ctx, a); err != nil {
			return models.Consignment{}, err
		}

		number, err := db.SelectOne[int64](ctx, "select nextval('consignment_numbers')")
		if err != nil {
			return models.Consignment{}, err
		}

		agreement := models.Consignment{
			StoreID: store.From(ctx).ID, Key: a.Key, Number: "C" + strconv.FormatInt(number, 10), CustomerID: a.CustomerID, LocationID: a.LocationID, UserID: a.UserID,
			Currency: store.From(ctx).Currency, WaitingDays: a.WaitingDays, EndsAt: a.EndsAt, Note: strings.TrimSpace(a.Note),
		}
		if err := model.Create(ctx, &agreement); err != nil {
			return agreement, err
		}

		return agreement, takeIn(ctx, agreement, a)
	})
}

func takeIn(ctx context.Context, agreement models.Consignment, a Agreement) error {
	movements := make([]inventory.Movement, len(a.Items))

	for i, item := range a.Items {
		saved := models.ConsignmentItem{
			ConsignmentID: agreement.ID, Key: cmp.Or(item.Key, rand.Text()), Title: strings.TrimSpace(item.Title),
			ProductType: strings.TrimSpace(item.ProductType), Condition: strings.TrimSpace(item.Condition),
			Quantity: item.Quantity, Price: item.Price, SharePPM: item.SharePPM, Position: i,
		}

		if known, err := model.Query[models.ConsignmentItem]().WhereEq("key", saved.Key).Exists(ctx); err != nil {
			return err
		} else if known {
			return &Problem{"items." + strconv.Itoa(i) + ".key", "This line was recorded before."}
		}

		variantID, err := catalog.AddUsed(ctx, catalog.Used{
			Title: saved.Title, ProductType: saved.ProductType, Condition: saved.Condition, Price: saved.Price,
			Ref: fmt.Sprintf("%s-%d", agreement.Number, i+1),
		})
		if err != nil {
			return err
		}

		saved.VariantID = variantID
		if err := model.Create(ctx, &saved); err != nil {
			return err
		}

		movements[i] = inventory.Movement{
			VariantID: variantID, LocationID: agreement.LocationID, OnHand: item.Quantity, Kind: models.MovementReceived,
			Reason: "Consignment " + agreement.Number, Key: "consignment:" + saved.Key, Cause: inventory.Cause{UserID: a.UserID},
		}
	}

	return inventory.Apply(ctx, movements...)
}

// Terms are what can change after the items are in the store.
type Terms struct {
	WaitingDays int64
	EndsAt      time.Time
	Note        string
}

func Update(ctx context.Context, agreement models.Consignment, terms Terms) error {
	// An agreement that has ended can still get another note...
	if !terms.EndsAt.Equal(agreement.EndsAt) || terms.WaitingDays != agreement.WaitingDays {
		if err := checkTerms(ctx, terms.WaitingDays, terms.EndsAt); err != nil {
			return err
		}
	}

	return model.Update(ctx, &agreement, db.Values{
		"waiting_days": terms.WaitingDays, "ends_at": terms.EndsAt, "note": strings.TrimSpace(terms.Note),
	})
}

// SetShare changes the owner's part of an item that wasn't sold yet.
func SetShare(ctx context.Context, itemID, sharePPM int64) error {
	if sharePPM < 0 || sharePPM > 1_000_000 {
		return &Problem{"share_ppm", "Enter a percentage from 0 to 100."}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		item, err := lock(ctx, itemID)
		if err != nil {
			return err
		}

		sold, err := model.Query[models.ConsignmentEntry]().WhereEq("consignment_item_id", itemID).Exists(ctx)
		if err != nil {
			return err
		}
		if sold {
			return &Problem{"share_ppm", "This was sold already, so the owner's part stays the same."}
		}

		return model.Update(ctx, &item, db.Values{"share_ppm": sharePPM})
	})
}

func lock(ctx context.Context, itemID int64) (models.ConsignmentItem, error) {
	return model.Query[models.ConsignmentItem]().LockForUpdate().Find(ctx, itemID)
}

// Change is staff taking something out of the store.
type Change struct {
	ItemID   int64
	Quantity int64
	// Price is what one was sold for, before tax.
	Price  int64
	Key    string
	UserID *int64
}

// GiveBack returns unsold items to their owner.
func GiveBack(ctx context.Context, c Change) error {
	return takeOut(ctx, c, models.MovementAdjusted, "given back", func(ctx context.Context, item *models.ConsignmentItem, _ models.Consignment) error {
		return model.Update(ctx, item, db.Values{"returned_quantity": item.ReturnedQuantity + c.Quantity})
	})
}

// Sell records a sale that no order in Slate stands for, such as one at a
// register that isn't connected.
func Sell(ctx context.Context, c Change) error {
	if c.Price < 0 || c.Price > mostMoney {
		return &Problem{"price", "Check the price."}
	}

	return takeOut(ctx, c, models.MovementSold, "sold in the store", func(ctx context.Context, item *models.ConsignmentItem, agreement models.Consignment) error {
		now := date.Now(ctx)

		err := model.Create(ctx, &models.ConsignmentEntry{
			StoreID: agreement.StoreID, CustomerID: agreement.CustomerID, ConsignmentItemID: &item.ID, UserID: c.UserID, Kind: models.ConsignmentSale, Quantity: c.Quantity,
			Amount: share(c.Price*c.Quantity, item.SharePPM), Note: item.Title, Key: "sold:" + c.Key,
			PayableAt: now.AddDate(0, 0, int(agreement.WaitingDays)), HappenedAt: now,
		})
		if err != nil {
			return err
		}

		return model.Update(ctx, item, db.Values{"sold_quantity": item.SoldQuantity + c.Quantity})
	})
}

func takeOut(ctx context.Context, c Change, kind, what string, record func(context.Context, *models.ConsignmentItem, models.Consignment) error) error {
	c.Key = cmp.Or(c.Key, rand.Text())

	return db.Transaction(ctx, func(ctx context.Context) error {
		item, err := lock(ctx, c.ItemID)
		if err != nil {
			return err
		}

		key := "consignment-out:" + c.Key
		if done, err := model.Query[models.InventoryMovement]().WhereEq("key", key).Exists(ctx); err != nil || done {
			return err
		}

		if c.Quantity < 1 || c.Quantity > item.Left() {
			return &Problem{"quantity", "There are " + strconv.FormatInt(max(item.Left(), 0), 10) + " left."}
		}

		agreement, err := model.Find[models.Consignment](ctx, item.ConsignmentID)
		if err != nil {
			return err
		}

		free, err := model.Query[models.InventoryLevel]().WhereEq("variant_id", item.VariantID).WhereEq("location_id", agreement.LocationID).
			LockForUpdate().First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if free.Available() < c.Quantity {
			return &Problem{"quantity", "Fewer are free where these came in. Some may be promised to an order, or at another location."}
		}

		err = inventory.Apply(ctx, inventory.Movement{
			VariantID: item.VariantID, LocationID: agreement.LocationID, OnHand: -c.Quantity, Kind: kind,
			Reason: "Consignment " + agreement.Number + ", " + what, Key: key, Cause: inventory.Cause{UserID: c.UserID},
		})
		if err != nil {
			return err
		}

		return record(ctx, &item, agreement)
	})
}
