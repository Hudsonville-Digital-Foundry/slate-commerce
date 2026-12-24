package orders

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/label"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	quoteLasts = time.Hour
	// A call to a provider ends well before this, so nobody else is still waiting for its answer...
	askAgainAfter = 2 * time.Minute
	// Carriers take days to decide about a refund.
	checkRefundAfter = 6 * time.Hour
	giveUpAfter      = 24 * time.Hour
)

type LabelRequest struct {
	LocationID int64
	Parcel     models.Parcel
	Quantities Quantities
}

// LabelQuote is what one parcel costs to send. Slate remembers it for an
// hour, so that what is bought is what was asked for.
type LabelQuote struct {
	ID    string      `json:"id"`
	Rates []LabelRate `json:"rates"`
	// Problems say why a provider has no rates.
	Problems []string `json:"problems"`
}

type LabelRate struct {
	Provider string `json:"provider"`
	label.Rate
}

// remembered is a quote with the parts that the browser doesn't get.
type remembered struct {
	OrderID int64
	Request LabelRequest
	Rates   []LabelRate
}

func quoteKey(id string) string { return "label-quote:" + id }

// QuoteLabel asks every label provider what a parcel costs, cheapest first.
func QuoteLabel(ctx context.Context, orderID int64, req LabelRequest) (LabelQuote, error) {
	quote := LabelQuote{ID: rand.Text(), Rates: []LabelRate{}, Problems: []string{}}

	order, err := model.Query[models.Order]().With("items").Find(ctx, orderID)
	if err != nil {
		return quote, err
	}

	sent, err := sendable(order, order.Items, req.Quantities)
	if err != nil {
		return quote, err
	}

	// What is left may change before it is bought, so this says it exactly...
	req.Quantities = Quantities{}
	for id, quantity := range sent {
		req.Quantities[strconv.FormatInt(id, 10)] = quantity
	}

	shipment, err := shipmentOf(ctx, order, req)
	if err != nil {
		return quote, err
	}

	options, err := module.From(ctx).Labels(ctx)
	if err != nil {
		return quote, err
	}

	if len(options) == 0 {
		return quote, &Problem{"order", "Switch on a module that sells shipping labels first, such as Shippo."}
	}

	for _, option := range options {
		rates, err := option.Provider.Rates(ctx, shipment)
		if refused, ok := errors.AsType[*label.Refused](err); ok {
			quote.Problems = append(quote.Problems, option.Name+": "+refused.Message)

			continue
		}
		if err != nil {
			slog.ErrorContext(ctx, "a provider gave no label rates", "module", option.ID, "error", err)
			quote.Problems = append(quote.Problems, option.Name+" didn't answer. Try again in a minute.")

			continue
		}

		for _, rate := range rates {
			quote.Rates = append(quote.Rates, LabelRate{option.ID, rate})
		}
	}

	slices.SortStableFunc(quote.Rates, func(a, b LabelRate) int { return cmp.Compare(a.Amount, b.Amount) })

	return quote, cache.Put(ctx, quoteKey(quote.ID), remembered{order.ID, req, quote.Rates}, quoteLasts)
}

func shipmentOf(ctx context.Context, order models.Order, req LabelRequest) (label.Shipment, error) {
	location, err := models.Kept[models.Location]().Find(ctx, req.LocationID)
	if err != nil && !db.IsNotFound(err) {
		return label.Shipment{}, err
	}

	if err != nil || location.Address == nil {
		return label.Shipment{}, &Problem{"location_id", "Choose a location that has an address. Add one under Settings, then Locations."}
	}

	if order.ShippingAddress == nil || order.ShippingAddress.V.Empty() {
		return label.Shipment{}, &Problem{"order", "This order has no address to send it to."}
	}

	from, to := location.Address.V, order.ShippingAddress.V
	if from.Company == "" {
		sender, err := store.Find(ctx, order.StoreID)
		if err != nil {
			return label.Shipment{}, err
		}
		from.Company = sender.Name
	}

	if crossesCustoms(from, to) {
		return label.Shipment{}, &Problem{"order", "This parcel needs a customs form, which Slate can't make yet. Buy its label with the carrier, then choose Send items."}
	}

	return label.Shipment{From: from, To: to, Parcel: req.Parcel}, nil
}

func crossesCustoms(from, to models.Address) bool {
	// Mail to US military addresses has a US address and still needs a form...
	military := strings.EqualFold(to.Country, "US") && slices.Contains([]string{"AA", "AE", "AP"}, strings.ToUpper(to.Region))

	return military || !strings.EqualFold(from.Country, to.Country)
}

// BuyLabel pays for a label and marks what is in the parcel as sent. When the
// provider doesn't answer, the label stays LabelBuying and SettleLabels
// finishes it.
func BuyLabel(ctx context.Context, orderID int64, quoteID, provider, rateRef string, userID *int64) (models.ShippingLabel, error) {
	// Once the provider is asked, the answer counts, even when the browser is gone...
	ctx = context.WithoutCancel(ctx)

	quote, ok, err := cache.Get[remembered](ctx, quoteKey(quoteID))
	if err != nil {
		return models.ShippingLabel{}, err
	}

	i := slices.IndexFunc(quote.Rates, func(r LabelRate) bool { return r.Provider == provider && r.Ref == rateRef })
	if !ok || quote.OrderID != orderID || i < 0 {
		return models.ShippingLabel{}, &Problem{"rate", "These prices are too old. Ask for them again."}
	}
	rate := quote.Rates[i]

	started := false
	bought, err := db.TransactionValue(ctx, func(ctx context.Context) (models.ShippingLabel, error) {
		order, items, err := lock(ctx, orderID)
		if err != nil {
			return models.ShippingLabel{}, err
		}

		// A second click on the same button gets the label of the first one...
		again, err := model.Query[models.ShippingLabel]().WhereEq("order_id", order.ID).WhereEq("quote_id", quoteID).
			WhereIn("status", []string{models.LabelBuying, models.LabelBought}).First(ctx)
		if !db.IsNotFound(err) {
			return again, err
		}

		waiting, err := model.Query[models.ShippingLabel]().WhereEq("order_id", order.ID).WhereEq("status", models.LabelBuying).Exists(ctx)
		if err != nil {
			return models.ShippingLabel{}, err
		}

		if waiting {
			return models.ShippingLabel{}, &Problem{"rate", "Another label for this order is still being bought. Try again when it's done."}
		}

		if _, err := sendable(order, items, quote.Request.Quantities); err != nil {
			return models.ShippingLabel{}, err
		}

		started = true
		fresh := models.ShippingLabel{
			OrderID: order.ID, LocationID: &quote.Request.LocationID, UserID: userID, Provider: provider, RateRef: rateRef, QuoteID: quoteID,
			Status: models.LabelBuying, Carrier: rate.Carrier, Service: rate.Service, Amount: rate.Amount, Currency: rate.Currency, Test: rate.Test,
			Quantities: db.NewJSON(map[string]int64(quote.Request.Quantities)), Parcel: db.NewJSON(quote.Request.Parcel),
		}

		return fresh, model.Create(ctx, &fresh)
	})
	if err != nil || !started {
		return bought, err
	}

	return finishLabel(ctx, bought, false)
}

func finishLabel(ctx context.Context, l models.ShippingLabel, again bool) (models.ShippingLabel, error) {
	option, ok := module.From(ctx).Label(l.Provider)
	if !ok {
		return l, giveUpOn(ctx, &l, errors.New("the module that sells this label isn't installed anymore"))
	}

	answer, err := option.Provider.Buy(ctx, label.Purchase{Key: fmt.Sprintf("slate-label-%d", l.ID), RateRef: l.RateRef, Again: again})
	if refused, ok := errors.AsType[*label.Refused](err); ok {
		_, err := model.Query[models.ShippingLabel]().WhereEq("id", l.ID).WhereEq("status", models.LabelBuying).
			Update(ctx, db.Values{"status": models.LabelFailed, "error": refused.Message})

		return l, errors.Join(err, &Problem{"rate", option.Name + ": " + refused.Message})
	}
	if err != nil || answer.Status == label.Pending {
		return l, giveUpOn(ctx, &l, err)
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		order, _, err := lock(ctx, l.OrderID)
		if err != nil {
			return err
		}

		if l, err = model.Query[models.ShippingLabel]().LockForUpdate().Find(ctx, l.ID); err != nil || l.Status != models.LabelBuying {
			return err
		}

		values := db.Values{
			"status": models.LabelBought, "ref": answer.Ref, "error": "",
			"tracking_number": answer.TrackingNumber, "tracking_url": answer.TrackingURL,
		}

		parcel, err := Fulfill(ctx, l.OrderID, Shipment{
			TrackingCompany: l.Carrier, Service: l.Service, TrackingNumber: answer.TrackingNumber, TrackingURL: answer.TrackingURL,
			Quantities: l.Quantities.V,
		}, l.UserID)

		if problem, ok := errors.AsType[*Problem](err); ok {
			// The order changed while the label was being bought...
			err = flag(ctx, &order, "A shipping label was bought, but the items couldn't be marked as sent. "+problem.Message+" Void the label if you don't need it.")
		} else if err == nil {
			values["fulfillment_id"] = parcel.ID
		}
		if err != nil {
			return err
		}

		return model.Update(ctx, &l, values)
	})

	return l, err
}

// giveUpOn keeps a label waiting for an answer, until that takes too long.
func giveUpOn(ctx context.Context, l *models.ShippingLabel, reason error) error {
	if reason != nil {
		slog.WarnContext(ctx, "it isn't known yet whether a label was bought", "label", l.ID, "error", reason)
	}

	if date.Now(ctx).Sub(l.CreatedAt) < giveUpAfter {
		return nil
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		order, _, err := lock(ctx, l.OrderID)
		if err != nil {
			return err
		}

		if err := model.Update(ctx, l, db.Values{"status": models.LabelFailed, "error": "The provider never said whether it was bought."}); err != nil {
			return err
		}

		return flag(ctx, &order, "Slate couldn't find out whether a shipping label was bought. Look in your account with the provider before you buy another one.")
	})
}

// flag asks staff to look at an order. The order has to be locked.
func flag(ctx context.Context, order *models.Order, reason string) error {
	if order.Attention != "" && !strings.Contains(order.Attention, reason) {
		reason = order.Attention + " " + reason
	}

	return model.Update(ctx, order, db.Values{"attention": reason})
}

// LabelFile is where to print a label from.
func LabelFile(ctx context.Context, l models.ShippingLabel) (string, error) {
	option, ok := module.From(ctx).Label(l.Provider)
	if l.Status != models.LabelBought || !ok {
		return "", &Problem{"label", "This label can't be printed."}
	}

	found, err := option.Provider.Lookup(ctx, l.Ref)
	if refused, ok := errors.AsType[*label.Refused](err); ok {
		return "", &Problem{"label", option.Name + ": " + refused.Message}
	}
	if err != nil {
		slog.ErrorContext(ctx, "a label's file could not be found", "label", l.ID, "error", err)

		return "", &Problem{"label", option.Name + " didn't answer. Try again in a minute."}
	}

	if found.FileURL == "" {
		return "", &Problem{"label", option.Name + " doesn't have this label's file anymore."}
	}

	return found.FileURL, nil
}

// VoidLabel gives an unused label back, and its items have to be sent again.
// When the provider doesn't answer, SettleLabels keeps asking.
func VoidLabel(ctx context.Context, orderID, labelID int64, userID *int64) (models.ShippingLabel, error) {
	ctx = context.WithoutCancel(ctx)

	l, err := db.TransactionValue(ctx, func(ctx context.Context) (models.ShippingLabel, error) {
		_, items, err := lock(ctx, orderID)
		if err != nil {
			return models.ShippingLabel{}, err
		}

		l, err := model.Query[models.ShippingLabel]().WhereEq("order_id", orderID).LockForUpdate().Find(ctx, labelID)
		if err != nil {
			return l, err
		}

		if l.Status != models.LabelBought || l.Refund != "" {
			return l, &Problem{"label", "This label can't be voided."}
		}

		for _, item := range items {
			if l.FulfillmentID != nil && item.FulfilledQuantity-Quantities(l.Quantities.V).of(item) < item.ReturnedQuantity {
				return l, &Problem{"label", "Some of what was in this parcel came back already, so the label was used."}
			}
		}

		return l, model.Update(ctx, &l, db.Values{"refund": models.LabelRefundRequested, "error": ""})
	})
	if err != nil {
		return l, err
	}

	return finishVoid(ctx, l, userID)
}

func finishVoid(ctx context.Context, l models.ShippingLabel, userID *int64) (models.ShippingLabel, error) {
	option, ok := module.From(ctx).Label(l.Provider)
	if !ok {
		return l, &Problem{"label", "The module that sold this label isn't installed anymore."}
	}

	answer, err := option.Provider.Void(ctx, l.Ref)
	refused, isRefused := errors.AsType[*label.Refused](err)

	switch {
	case err == nil && answer.Status == label.Kept:
		refused, isRefused = &label.Refused{Message: "The carrier says that this label was used."}, true
	case err == nil && answer.Status != label.Voiding && answer.Status != label.Voided:
		err = fmt.Errorf("the label is still %s", answer.Status)
	}

	if isRefused {
		err := model.Update(ctx, &l, db.Values{"refund": "", "error": refused.Message})

		return l, errors.Join(err, &Problem{"label", option.Name + ": " + refused.Message})
	}
	if err != nil {
		// It stays requested...
		slog.WarnContext(ctx, "it isn't known yet whether a label was voided", "label", l.ID, "error", err)

		return l, nil
	}

	refund := models.LabelRefundPending
	if answer.Status == label.Voided {
		refund = models.LabelRefunded
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		order, items, err := lock(ctx, l.OrderID)
		if err != nil {
			return err
		}

		if l, err = model.Query[models.ShippingLabel]().LockForUpdate().Find(ctx, l.ID); err != nil || l.Status != models.LabelBought {
			return err
		}

		if err := model.Update(ctx, &l, db.Values{"status": models.LabelVoided, "refund": refund, "error": ""}); err != nil || l.FulfillmentID == nil {
			return err
		}

		parcel, err := model.Query[models.Fulfillment]().With("items").Find(ctx, *l.FulfillmentID)
		if err != nil {
			return err
		}

		err = db.Transaction(ctx, func(ctx context.Context) error { return unship(ctx, &order, items, parcel, userID) })
		if problem, ok := errors.AsType[*Problem](err); ok {
			return flag(ctx, &order, "A shipping label was voided, but its items still count as sent. "+problem.Message)
		}

		return err
	})

	return l, err
}

// SettleLabels asks again about labels whose outcome wasn't known, and
// whether carriers returned the money of voided ones.
func SettleLabels(ctx context.Context) error {
	now := date.Now(ctx)

	due, err := model.Query[models.ShippingLabel]().
		WhereRaw("((status = ? or status = ? and refund = ?) and updated_at < ? or status = ? and refund = ? and updated_at < ?)",
			models.LabelBuying, models.LabelBought, models.LabelRefundRequested, now.Add(-askAgainAfter),
			models.LabelVoided, models.LabelRefundPending, now.Add(-checkRefundAfter)).
		OrderBy("updated_at").Limit(20).Get(ctx)

	failures := []error{err}
	for _, l := range due {
		// Another server may have taken it in the meantime...
		taken, err := model.Query[models.ShippingLabel]().WhereEq("id", l.ID).WhereEq("updated_at", l.UpdatedAt).WhereEq("status", l.Status).
			WhereEq("refund", l.Refund).Update(ctx, db.Values{"updated_at": now})
		if err != nil || taken == 0 {
			failures = append(failures, err)

			continue
		}

		switch {
		case l.Status == models.LabelBuying:
			_, err = finishLabel(ctx, l, true)
		case l.Status == models.LabelBought:
			_, err = finishVoid(ctx, l, l.UserID)
		default:
			err = checkRefund(ctx, l)
		}

		// A refusal is on the label for staff to read...
		if _, refused := errors.AsType[*Problem](err); !refused {
			failures = append(failures, err)
		}
	}

	return errors.Join(failures...)
}

func checkRefund(ctx context.Context, l models.ShippingLabel) error {
	option, ok := module.From(ctx).Label(l.Provider)
	if !ok {
		return nil
	}

	found, err := option.Provider.Lookup(ctx, l.Ref)
	if err != nil {
		return fmt.Errorf("label %d: %w", l.ID, err)
	}

	switch found.Status {
	case label.Voided:
		return model.Update(ctx, &l, db.Values{"refund": models.LabelRefunded})
	case label.Kept:
		return db.Transaction(ctx, func(ctx context.Context) error {
			order, _, err := lock(ctx, l.OrderID)
			if err != nil {
				return err
			}

			if err := model.Update(ctx, &l, db.Values{"refund": models.LabelRefundRejected}); err != nil {
				return err
			}

			return flag(ctx, &order, option.Name+" won't return the money for a voided label, usually because the carrier scanned it. Check whether that parcel was sent.")
		})
	}

	return nil
}

// LabelBacklog counts the labels that wait for an answer, for the system
// monitor.
func LabelBacklog(ctx context.Context) (monitor.Counts, error) {
	return db.SelectOne[monitor.Counts](ctx, `
		select count(*) as waiting, 0 as running, 0 as failed, min(created_at) as oldest
		from shipping_labels where status = 'buying' or status = 'bought' and refund = 'requested'`)
}
