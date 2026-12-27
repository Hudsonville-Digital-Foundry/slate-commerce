package texts

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// SourceCheckout is where someone asked for texts about their order.
const SourceCheckout = "checkout"

const (
	aboutOrder  = "Text me when this order is confirmed, sent, or refunded."
	aboutRepair = "Texts about this repair: when we have the device, with the estimate, and when it's ready."
	smallPrint  = " Message and data rates may apply. Reply STOP to stop or HELP for help."

	// longestDevice keeps most texts about a repair in one part.
	longestDevice = 40
)

// Package texts people when something happens to their order or repair.
type Package struct{}

func (Package) Register(app *laravel.Registrar) error {
	registry := laravel.Builder[outbox.Registry](app)
	registry.Subscribe(outbox.Subscriber{
		Name: "order-texts", Topics: []string{outbox.OrderPaid, outbox.OrderOwed, outbox.OrderFulfilled, outbox.OrderRefunded}, Handle: tellOrder,
	})
	registry.Subscribe(outbox.Subscriber{
		Name: "repair-texts", Topics: []string{outbox.RepairReceived, outbox.RepairEstimated, outbox.RepairReady}, Handle: tellRepair,
	})

	return nil
}

// OrderWording is what a shopper agrees to when they want texts about an order.
// It is empty when the store doesn't send any.
func OrderWording(ctx context.Context) (string, error) {
	return wording(ctx, aboutOrder, func(s models.TextSettings) bool { return s.OrderUpdates })
}

// RepairWording is what staff ask a customer about texts for a repair. It is
// empty when the store doesn't send any.
func RepairWording(ctx context.Context) (string, error) {
	return wording(ctx, aboutRepair, func(s models.TextSettings) bool { return s.RepairUpdates })
}

func wording(ctx context.Context, about string, on func(models.TextSettings) bool) (string, error) {
	settings, err := LoadSettings(ctx)
	if err != nil || !on(settings) {
		return "", err
	}

	if number, err := UpdatesNumber(ctx); err != nil || number == "" {
		return "", err
	}

	return about + smallPrint, nil
}

// UpdatesNumber is what the store that ctx is about sends everything from that
// isn't marketing. It is empty for a store that can't text anyone.
func UpdatesNumber(ctx context.Context) (string, error) {
	provider, err := Service(ctx)
	if err != nil || provider == nil {
		return "", err
	}

	number, err := Number(ctx, provider)
	if err != nil || number == "" {
		return "", err
	}

	settings, err := LoadSettings(ctx)
	if settings.UpdatesNumber != "" {
		number = settings.UpdatesNumber
	}

	return number, err
}

// Agree checks the number that someone wants texts about an order or a repair
// on. Without wording, the store doesn't send them, and without a number nobody
// asked for them. It returns nil for both.
func Agree(ctx context.Context, field, phone, wording, source string) (*models.TextAgreement, error) {
	if wording == "" || strings.TrimSpace(phone) == "" {
		return nil, nil
	}

	number := ParsePhone(phone)
	if number == "" {
		return nil, &Problem{field, "Enter a mobile number, with its country if it isn't in North America."}
	}

	if err := reachable(ctx, field, number); err != nil {
		return nil, err
	}

	return &models.TextAgreement{Phone: number, Wording: wording, Source: source}, nil
}

// reachable refuses a number whose owner sent STOP. The text service doesn't
// deliver to it, so only its owner can change that.
func reachable(ctx context.Context, field, phone string) error {
	stopped, err := stoppedUpdates(ctx, phone)
	if err != nil || !stopped {
		return err
	}

	from, err := UpdatesNumber(ctx)
	if err != nil {
		return err
	}

	return &Problem{field, "This number has stopped our texts. To get them again, text START to " + from + " from that phone."}
}

func updateStops(ctx context.Context, phone string) *model.Builder[models.TextStop] {
	return model.Query[models.TextStop]().WhereEq("store_id", store.From(ctx).ID).WhereEq("phone", phone)
}

func stoppedUpdates(ctx context.Context, phone string) (bool, error) {
	return updateStops(ctx, phone).Exists(ctx)
}

func stopUpdates(ctx context.Context, phone, source string) error {
	if phone = ParsePhone(phone); phone == "" {
		return &Problem{"phone", "Enter a phone number, with its country if it isn't in North America."}
	}

	storeID, now := store.From(ctx).ID, date.Now(ctx)

	result, err := db.Exec(ctx, "insert into text_stops (store_id, phone, created_at, updated_at) values (?, ?, ?, ?) on conflict (store_id, phone) do nothing",
		storeID, phone, now, now)
	if err != nil {
		return err
	}
	if added, err := result.RowsAffected(); err != nil || added == 0 {
		return err
	}

	return model.Create(ctx, &models.TextConsent{StoreID: storeID, Phone: phone, Kind: models.ConsentUpdates, Source: source})
}

// allowUpdates is for someone who sent START. They still only get texts about
// orders and repairs that they asked for.
func allowUpdates(ctx context.Context, phone string) error {
	removed, err := updateStops(ctx, phone).Delete(ctx)
	if err != nil || removed == 0 {
		return err
	}

	return model.Create(ctx, &models.TextConsent{StoreID: store.From(ctx).ID, Phone: phone, Kind: models.ConsentUpdates, Granted: true, Source: SourceText})
}

// tell plans a text about an event, once.
func tell(ctx context.Context, event outbox.Event, phone, kind, body string) error {
	number, err := UpdatesNumber(ctx)
	if err != nil || number == "" {
		return err
	}

	return plan(ctx, models.TextMessage{
		Key: fmt.Sprintf("%s:%d", kind, event.ID), Phone: phone, Kind: kind, Updates: true, ExpiresAt: date.Now(ctx).Add(latest),
		Body: store.From(ctx).Name + ": " + body + " Reply STOP to stop.",
	})
}

func tellOrder(ctx context.Context, event outbox.Event) error {
	var data struct {
		OrderID  int64  `json:"order_id"`
		Amount   int64  `json:"amount"`
		Currency string `json:"currency"`
		Reminder bool   `json:"reminder"`
		AsCredit bool   `json:"as_credit"`
	}
	if err := json.Unmarshal(event.Data, &data); err != nil {
		return err
	}

	order, err := model.Find[models.Order](ctx, data.OrderID)
	if err != nil || order.TextPhone == "" {
		return err
	}

	if ctx, err = store.On(ctx, order.StoreID); err != nil {
		return err
	}

	if wording, err := OrderWording(ctx); err != nil || wording == "" {
		return err
	}

	body := ""
	switch event.Topic {
	case outbox.OrderOwed:
		// Reminders about money go by email...
		if data.Reminder {
			return nil
		}
		body = "we have your order " + order.Number + "."
	case outbox.OrderPaid:
		body = "order " + order.Number + " is confirmed."
		if order.DueAt != nil {
			body = "we have your payment for order " + order.Number + "."
		}
	case outbox.OrderFulfilled:
		body = "order " + order.Number + " is on its way."
		if order.FulfillmentStatus == models.PartiallyFulfilled {
			body = "part of order " + order.Number + " is on its way."
		}
	case outbox.OrderRefunded:
		body = "we refunded " + money.Format(data.Amount, data.Currency) + " for order " + order.Number + "."
		if data.AsCredit {
			body = "you have " + money.Format(data.Amount, data.Currency) + " in store credit for order " + order.Number + "."
		}
	}

	return tell(ctx, event, order.TextPhone, models.TextOrder, body+" "+checkout.OrderURL(ctx, order))
}

func tellRepair(ctx context.Context, event outbox.Event) error {
	var data struct {
		ID     int64  `json:"repair_id"`
		Status string `json:"status"`
		Notify bool   `json:"notify"`
	}
	if err := json.Unmarshal(event.Data, &data); err != nil || !data.Notify {
		return err
	}

	repair, err := model.Query[models.Repair]().With("items", "payments").Find(ctx, data.ID)
	if err != nil {
		return err
	}

	// Things may have moved on while this waited...
	if repair.TextPhone == "" || repair.Status != data.Status {
		return nil
	}

	if ctx, err = store.On(ctx, repair.StoreID); err != nil {
		return err
	}

	if wording, err := RepairWording(ctx); err != nil || wording == "" {
		return err
	}

	device := repair.Device
	if letters := []rune(device); len(letters) > longestDevice {
		device = strings.TrimSpace(string(letters[:longestDevice-3])) + "..."
	}

	body := ""
	switch event.Topic {
	case outbox.RepairReceived:
		body = "we have your " + device + ". See how it's going:"
	case outbox.RepairEstimated:
		body = "repairing your " + device + " costs " + money.Format(repair.Total(), repair.Currency) + ". Tell us whether we can start:"
	case outbox.RepairReady:
		body = "your " + device + " is ready to pick up."
		if left := repair.Total() - repair.Paid(); left > 0 {
			body += " There's " + money.Format(left, repair.Currency) + " left to pay."
		}
	}

	return tell(ctx, event, repair.TextPhone, models.TextRepair, body+" "+repairs.URL(ctx, repair))
}
