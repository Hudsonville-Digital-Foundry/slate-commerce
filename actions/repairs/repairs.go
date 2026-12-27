// Package repairs keeps track of customers' devices that the store works on.
package repairs

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/tax"
)

// Problem is something about a repair that has to be corrected.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Ticket is what staff write down about a repair.
type Ticket struct {
	// Key makes repeating a new repair safe. A random one is used when it is empty.
	Key          string
	CustomerID   int64
	LocationID   int64
	TechnicianID *int64
	Device       string
	Serial       string
	Belongings   string
	Problem      string
	Note         string
	// Findings is what was wrong and what helped.
	Findings string
	// Guides are the ids of the guides that helped.
	Guides  []int64
	DueAt   *time.Time
	Deposit int64
	Items   []Item
	// Notify tells the customer that the store has the device, by email and by
	// text if they want that.
	Notify bool
	// TextPhone is the number for texts about it, or empty. Texts is set when the
	// customer has just agreed to them.
	TextPhone string
	Texts     *models.TextAgreement
	// UserID is the member of staff who wrote it down.
	UserID *int64
}

type Item struct {
	Kind string `json:"kind"`
	// VariantID is the part in stock that this uses, or nil for one that isn't kept.
	VariantID *int64 `json:"variant_id"`
	Title     string `json:"title"`
	Quantity  int64  `json:"quantity"`
	Price     int64  `json:"price"`
	Taxable   bool   `json:"taxable"`
}

const (
	mostItems = 200
	mostUnits = 10_000
	mostMoney = 100_000_000_00
)

// names say what a status means, in the history.
var names = map[string]string{
	models.RepairReceived:  "Received",
	models.RepairEstimated: "Waiting for the customer to approve the estimate",
	models.RepairWorking:   "Being repaired",
	models.RepairWaiting:   "Waiting for parts",
	models.RepairReady:     "Ready to pick up",
	models.RepairPickedUp:  "Picked up",
	models.RepairCanceled:  "Canceled",
}

func check(ctx context.Context, t Ticket) error {
	if known, err := model.Query[models.Customer]().WhereEq("id", t.CustomerID).Exists(ctx); err != nil {
		return err
	} else if !known {
		return &Problem{"customer_id", "Choose a customer."}
	}

	if known, err := models.Kept[models.Location]().WhereEq("id", t.LocationID).Exists(ctx); err != nil {
		return err
	} else if !known {
		return &Problem{"location_id", "Choose where the repair is done."}
	}

	if t.TechnicianID != nil {
		if known, err := model.Query[models.User]().WhereEq("id", *t.TechnicianID).Exists(ctx); err != nil {
			return err
		} else if !known {
			return &Problem{"technician_id", "Choose someone who works here."}
		}
	}

	switch {
	case strings.TrimSpace(t.Device) == "":
		return &Problem{"device", "Say what has to be repaired."}
	case t.Deposit < 0 || t.Deposit > mostMoney:
		return &Problem{"deposit", "Check the deposit."}
	case len(t.Items) > mostItems:
		return &Problem{"items", "A repair can have up to 200 lines."}
	}

	for i, item := range t.Items {
		field := "items." + strconv.Itoa(i)

		switch {
		case item.Kind != models.RepairLabor && item.Kind != models.RepairPart:
			return &Problem{field + ".kind", "Choose labor or a part."}
		case strings.TrimSpace(item.Title) == "" || len(item.Title) > 255:
			return &Problem{field + ".title", "Say what this is, in up to 255 characters."}
		case item.Quantity < 1 || item.Quantity > mostUnits:
			return &Problem{field + ".quantity", "Enter how many there are."}
		case item.Price < 0 || item.Price > mostMoney:
			return &Problem{field + ".price", "Check the price."}
		case item.VariantID != nil && item.Kind != models.RepairPart:
			return &Problem{field + ".kind", "Only a part can come from stock."}
		}

		if item.VariantID != nil {
			// A part that was deleted since stays on the repairs that have it...
			if known, err := model.Query[models.Variant]().WhereEq("id", *item.VariantID).Exists(ctx); err != nil {
				return err
			} else if !known {
				return &Problem{field + ".title", "Choose this part again."}
			}

			if bundle, err := inventory.IsBundle(ctx, *item.VariantID); err != nil {
				return err
			} else if bundle {
				return &Problem{field + ".title", "This is a bundle, which has no stock of its own. Choose what's in it instead."}
			}
		}
	}

	return nil
}

// Create takes a device in.
func Create(ctx context.Context, t Ticket) (models.Repair, error) {
	included, err := store.PricesIncludeTax(ctx)
	if err != nil {
		return models.Repair{}, err
	}

	taxes, err := taxesOn(ctx, t, included)
	if err != nil {
		return models.Repair{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Repair, error) {
		t.Key = cmp.Or(t.Key, rand.Text())

		// Two requests with the same key wait for each other...
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended('repair:' || ?, 0))", t.Key); err != nil {
			return models.Repair{}, err
		}

		if again, err := model.Query[models.Repair]().WhereEq("key", t.Key).First(ctx); !db.IsNotFound(err) {
			return again, err
		}

		if err := check(ctx, t); err != nil {
			return models.Repair{}, err
		}

		number, err := db.SelectOne[int64](ctx, "select nextval('repair_numbers')")
		if err != nil {
			return models.Repair{}, err
		}

		repair := models.Repair{
			StoreID: store.From(ctx).ID, Key: t.Key, Number: "R" + strconv.FormatInt(number, 10), Token: rand.Text(), CustomerID: t.CustomerID, UserID: t.UserID,
			LocationID: t.LocationID, Status: models.RepairReceived, Currency: store.From(ctx).Currency, Device: strings.TrimSpace(t.Device),
		}
		if err := model.Create(ctx, &repair); err != nil {
			return repair, err
		}

		if err := fill(ctx, &repair, t, taxes); err != nil {
			return repair, err
		}

		if err := log(ctx, repair.ID, t.UserID, names[repair.Status]); err != nil {
			return repair, err
		}

		return repair, publish(ctx, outbox.RepairReceived, repair, t.Notify)
	})
}

// Update changes a repair that isn't over.
func Update(ctx context.Context, id int64, t Ticket) error {
	repair, err := model.Find[models.Repair](ctx, id)
	if err != nil {
		return err
	}

	// The customer may have agreed to these prices, so what they mean stays...
	taxes, err := taxesOn(ctx, t, repair.TaxesIncluded)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		repair, err := lock(ctx, id)
		if err != nil {
			return err
		}

		if repair.Over() {
			return &Problem{"repair", "This repair is over. Change its status first."}
		}

		if err := check(ctx, t); err != nil {
			return err
		}

		if err := fill(ctx, &repair, t, taxes); err != nil {
			return err
		}

		return moveStock(ctx, id, t.UserID)
	})
}

func lock(ctx context.Context, id int64) (models.Repair, error) {
	return model.Query[models.Repair]().LockForUpdate().Find(ctx, id)
}

func fill(ctx context.Context, repair *models.Repair, t Ticket, taxes checkout.Taxes) error {
	if _, err := model.Query[models.RepairItem]().WhereEq("repair_id", repair.ID).Delete(ctx); err != nil {
		return err
	}

	var total int64
	for i, item := range t.Items {
		var due []tax.Tax
		if !taxes.Pending {
			due = taxes.Lines[i]
		}

		encoded, err := json.Marshal(append([]tax.Tax{}, due...))
		if err != nil {
			return err
		}

		total += tax.Sum(due)
		err = model.Create(ctx, &models.RepairItem{
			RepairID: repair.ID, Kind: item.Kind, VariantID: item.VariantID, Title: strings.TrimSpace(item.Title), Quantity: item.Quantity, Price: item.Price,
			Taxable: item.Taxable, Tax: tax.Sum(due), Taxes: db.NewJSON(json.RawMessage(encoded)), Position: i,
		})
		if err != nil {
			return err
		}
	}

	if _, err := db.Exec(ctx, "delete from repair_guide_uses where repair_id = ?", repair.ID); err != nil {
		return err
	}

	// A guide that was deleted a moment ago is left out...
	_, err := db.Exec(ctx, "insert into repair_guide_uses (repair_guide_id, repair_id) select id, ? from repair_guides where id = any(?)", repair.ID, t.Guides)
	if err != nil {
		return err
	}

	if t.Texts != nil {
		if err := model.Create(ctx, t.Texts.Consent(repair.StoreID)); err != nil {
			return err
		}
	}

	return model.Update(ctx, repair, db.Values{
		"text_phone": t.TextPhone, "customer_id": t.CustomerID, "location_id": t.LocationID, "technician_id": t.TechnicianID, "device": strings.TrimSpace(t.Device),
		"serial": strings.TrimSpace(t.Serial), "belongings": strings.TrimSpace(t.Belongings), "problem": strings.TrimSpace(t.Problem),
		"note": strings.TrimSpace(t.Note), "findings": strings.TrimSpace(t.Findings), "due_at": t.DueAt, "deposit": t.Deposit, "tax_total": total, "tax_pending": taxes.Pending,
		"tax_provider": taxes.Provider, "tax_reference": taxes.Reference, "tax_estimated": taxes.Estimated, "taxes_included": taxes.Included,
	})
}

// taxesOn works out the tax where the store is, because that is where customers
// pick up their device. It asks a tax service, so it runs outside transactions.
func taxesOn(ctx context.Context, t Ticket, included bool) (checkout.Taxes, error) {
	none := checkout.Taxes{Lines: make([][]tax.Tax, len(t.Items)), Included: included}

	if !slices.ContainsFunc(t.Items, func(i Item) bool { return i.Taxable && i.Price > 0 }) {
		return none, nil
	}

	terms, err := pricing.For(ctx, &t.CustomerID, nil)
	if err != nil || terms.TaxExempt() {
		return none, err
	}

	location, err := models.Kept[models.Location]().Find(ctx, t.LocationID)
	if db.IsNotFound(err) {
		return none, nil
	}
	if err != nil {
		return none, err
	}

	if location.Address == nil || location.Address.V.Country == "" {
		return checkout.Taxes{Pending: true, Included: included}, nil
	}

	sale := tax.Sale{Address: location.Address.V, Currency: store.From(ctx).Currency, Included: included}
	for i, item := range t.Items {
		sale.Lines = append(sale.Lines, tax.Line{ID: int64(i + 1), Amount: item.Price * item.Quantity, Quantity: item.Quantity, Taxable: item.Taxable})
	}

	return checkout.TaxOn(ctx, sale)
}

func log(ctx context.Context, repairID int64, userID *int64, body string) error {
	return model.Create(ctx, &models.RepairEvent{RepairID: repairID, UserID: userID, Body: body})
}

func publish(ctx context.Context, topic string, repair models.Repair, notify bool) error {
	return outbox.Publish(ctx, topic, map[string]any{
		"repair_id": repair.ID, "number": repair.Number, "status": repair.Status, "notify": notify,
	})
}

// AddNote writes something in the history, such as a phone call.
func AddNote(ctx context.Context, id int64, body string, userID *int64) error {
	return log(ctx, id, userID, strings.TrimSpace(body))
}

// SetStatus moves a repair along. With notify, the customer hears about an
// estimate, or that they can pick their device up.
func SetStatus(ctx context.Context, id int64, status string, notify bool, userID *int64) error {
	name, known := names[status]
	if !known {
		return &Problem{"status", "Choose a status."}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		repair, err := lock(ctx, id)
		if err != nil {
			return err
		}

		if status == models.RepairEstimated {
			if known, err := model.Query[models.RepairItem]().WhereEq("repair_id", id).Exists(ctx); err != nil {
				return err
			} else if !known {
				return &Problem{"status", "Add what the repair costs first."}
			}
		}

		// Sending the same estimate again is fine, and so is telling someone twice
		// that their device is ready...
		if err := model.Update(ctx, &repair, db.Values{"status": status}); err != nil {
			return err
		}

		if err := moveStock(ctx, id, userID); err != nil {
			return err
		}

		if err := log(ctx, id, userID, name); err != nil {
			return err
		}

		switch status {
		case models.RepairEstimated:
			return publish(ctx, outbox.RepairEstimated, repair, notify)
		case models.RepairReady:
			return publish(ctx, outbox.RepairReady, repair, notify)
		}

		return nil
	})
}

// AnswerEvent is what the email about an answer needs to know.
type AnswerEvent struct {
	RepairID int64 `json:"repair_id"`
	Approved bool  `json:"approved"`
	Total    int64 `json:"total"`
}

// Answer records what the customer says to an estimate. The total is the one
// they saw, so that nobody agrees to another one.
func Answer(ctx context.Context, id int64, approved bool, total int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		repair, err := lock(ctx, id)
		if err != nil {
			return err
		}

		if err := model.Load(ctx, &repair, "items"); err != nil {
			return err
		}

		switch {
		case repair.Status != models.RepairEstimated:
			return &Problem{"answer", "This estimate was answered already. Reload the page to see where your repair stands."}
		case repair.Total() != total:
			return &Problem{"answer", "The estimate has changed. Reload the page and check it again."}
		case !approved:
			if err := model.Update(ctx, &repair, db.Values{"status": models.RepairReceived}); err != nil {
				return err
			}

			if err := log(ctx, id, nil, "The customer declined the estimate of "+money.Format(total, repair.Currency)); err != nil {
				return err
			}

			return outbox.Publish(ctx, outbox.RepairAnswered, AnswerEvent{id, false, total})
		}

		err = model.Update(ctx, &repair, db.Values{"status": models.RepairWorking, "approved_total": total, "approved_at": date.Now(ctx)})
		if err != nil {
			return err
		}

		if err := moveStock(ctx, id, nil); err != nil {
			return err
		}

		if err := log(ctx, id, nil, "The customer approved "+money.Format(total, repair.Currency)); err != nil {
			return err
		}

		return outbox.Publish(ctx, outbox.RepairAnswered, AnswerEvent{id, true, total})
	})
}

// URL is the page where a customer follows a repair, at the store of ctx.
func URL(ctx context.Context, repair models.Repair) string {
	return store.From(ctx).URL + "/repairs/" + repair.Token
}
