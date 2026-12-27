package mails

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/alerts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/wholesale"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// maxLines keeps an email readable when a lot happened at once.
const maxLines = 50

// Alert tells a member of staff about something that they want to hear of.
type Alert struct {
	Store string
	Title string
	Text  string
	Lines []AlertLine
	// More is how many lines were left out.
	More   int
	Action string
	URL    string
	// SettingsURL is where they choose their alerts.
	SettingsURL string

	from sender
	// storeID is the store that it is about, or 0 for something that stores share.
	storeID int64
}

type AlertLine struct{ Name, Value string }

func (m Alert) Build() mail.Message {
	return m.from.sign(mail.Message{Subject: m.Title, View: "mails.alert", Data: m})
}

func (m *Alert) add(name, value string) {
	if len(m.Lines) == maxLines {
		m.More++

		return
	}

	m.Lines = append(m.Lines, AlertLine{name, value})
}

func sendAlert(ctx context.Context, name string, event outbox.Event) error {
	id, err := strconv.ParseInt(name, 10, 64)
	if err != nil {
		return err
	}

	// They may have left, or changed their mind, since it happened...
	user, err := model.Find[models.User](ctx, id)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	if wants, err := alerts.Wants(ctx, user, event.Topic); err != nil || !wants {
		return err
	}

	describe := map[string]func(context.Context, models.User, outbox.Event) (*Alert, error){
		outbox.OrderPaid: aboutOrder, outbox.OrderOwed: aboutOrder, outbox.StockLow: aboutStock,
		outbox.RepairReceived: aboutRepair, outbox.RepairAnswered: aboutAnswer, outbox.ApplicationReceived: aboutApplication,
	}[event.Topic]

	message, err := describe(ctx, user, event)
	if err != nil || message == nil {
		return err
	}

	may, err := access.Of(ctx, user)
	if err != nil || message.storeID != 0 && !may.InStore(message.storeID) {
		return err
	}

	// Staff sign in at the first store's address...
	admin := store.First(ctx).URL + "/admin"
	message.URL, message.SettingsURL = admin+message.URL, admin+"/account"

	return mail.To(mail.Addr(user.Email)).Send(ctx, *message)
}

func newAlert(ctx context.Context, storeID int64) (*Alert, error) {
	shop, err := store.Find(ctx, storeID)
	if err != nil {
		return nil, err
	}

	return &Alert{Store: shop.Name, from: sender{shop}, storeID: storeID}, nil
}

// aboutOrder tells about an order once, when it is certain: when it is paid, or
// right away when the customer pays later.
func aboutOrder(ctx context.Context, user models.User, event outbox.Event) (*Alert, error) {
	var about struct {
		OrderID  int64 `json:"order_id"`
		Reminder bool  `json:"reminder"`
	}
	if err := json.Unmarshal(event.Data, &about); err != nil || about.Reminder {
		return nil, err
	}

	order, err := model.Query[models.Order]().With("items").Find(ctx, about.OrderID)
	if err != nil {
		return nil, err
	}

	// Its customer had time to pay, so staff heard about it when it was placed...
	settled := event.Topic == outbox.OrderPaid && order.DueAt != nil && order.Total > 0
	// A payment for a repair is an order too, but nothing new was ordered...
	bill := order.CartID == nil && order.PlacedByID == nil && order.SubscriptionID == nil
	mine := order.PlacedByID != nil && *order.PlacedByID == user.ID

	if order.Source != models.SourceOnline || settled || bill || mine || order.Status == models.OrderCanceled {
		return nil, nil
	}

	message, err := newAlert(ctx, order.StoreID)
	if err != nil {
		return nil, err
	}

	total := money.Format(order.Total, order.Currency)
	message.Title = fmt.Sprintf("New order %s for %s", order.Number, total)
	message.Text = order.Email + " ordered this."
	if order.ShippingAddress != nil {
		if name := strings.TrimSpace(order.ShippingAddress.V.FirstName + " " + order.ShippingAddress.V.LastName); name != "" {
			message.Text = name + " ordered this."
		}
	}
	if order.Owed() {
		message.Text += " They haven't paid yet."
	}

	for _, item := range order.Items {
		name := item.Title
		if item.VariantTitle != "" {
			name += ", " + item.VariantTitle
		}
		message.add(name, fmt.Sprintf("× %d", item.Quantity))
	}
	message.Action, message.URL = "Open the order", "/orders/"+strconv.FormatInt(order.ID, 10)

	return message, nil
}

func aboutStock(ctx context.Context, _ models.User, event outbox.Event) (*Alert, error) {
	var about alerts.StockEvent
	if err := json.Unmarshal(event.Data, &about); err != nil {
		return nil, err
	}

	low, err := alerts.Low(ctx, about.VariantIDs)
	if err != nil || len(low) == 0 {
		return nil, err
	}

	message, err := newAlert(ctx, models.FirstStore)
	if err != nil {
		return nil, err
	}

	message.storeID = 0
	message.Title, message.Text = fmt.Sprintf("%d items are almost gone", len(low)), "You may want to order more of these."
	if len(low) == 1 {
		message.Title, message.Text = low[0].Product+" is almost gone", "You may want to order more."
	}

	for _, variant := range low {
		name := variant.Product
		if variant.Title != "" {
			name += ", " + variant.Title
		}
		if variant.SKU != "" {
			name += " (" + variant.SKU + ")"
		}

		left := fmt.Sprintf("%d left", max(variant.Left, 0))
		if variant.Left <= 0 {
			left = "Sold out"
		}
		message.add(name, left)
	}
	message.Action, message.URL = "Open your inventory", "/inventory"

	return message, nil
}

func aboutRepair(ctx context.Context, user models.User, event outbox.Event) (*Alert, error) {
	var about struct {
		ID int64 `json:"repair_id"`
	}
	if err := json.Unmarshal(event.Data, &about); err != nil {
		return nil, err
	}

	repair, message, err := repairAlert(ctx, about.ID)
	if err != nil || repair.UserID != nil && *repair.UserID == user.ID {
		return nil, err
	}

	message.Title, message.Text = "New repair "+repair.Number+": "+repair.Device, repair.Problem

	return message, nil
}

func aboutAnswer(ctx context.Context, _ models.User, event outbox.Event) (*Alert, error) {
	var about repairs.AnswerEvent
	if err := json.Unmarshal(event.Data, &about); err != nil {
		return nil, err
	}

	repair, message, err := repairAlert(ctx, about.RepairID)
	if err != nil {
		return nil, err
	}

	total := money.Format(about.Total, repair.Currency)
	message.Title, message.Text = "Repair "+repair.Number+" was approved", "The customer agreed to "+total+" for their "+repair.Device+", so you can start."
	if !about.Approved {
		message.Title, message.Text = "Repair "+repair.Number+" was declined", "The customer said no to "+total+" for their "+repair.Device+"."
	}

	return message, nil
}

func repairAlert(ctx context.Context, id int64) (models.Repair, *Alert, error) {
	repair, err := model.Find[models.Repair](ctx, id)
	if err != nil {
		return repair, nil, err
	}

	message, err := newAlert(ctx, repair.StoreID)
	if err != nil {
		return repair, nil, err
	}
	message.Action, message.URL = "Open the repair", "/repairs/"+strconv.FormatInt(id, 10)

	return repair, message, nil
}

func aboutApplication(ctx context.Context, user models.User, event outbox.Event) (*Alert, error) {
	var about wholesale.ApplicationEvent
	if err := json.Unmarshal(event.Data, &about); err != nil {
		return nil, err
	}

	application, err := model.Find[models.CompanyApplication](ctx, about.ApplicationID)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if ctx, err = store.On(ctx, application.StoreID); err != nil {
		return nil, err
	}

	// The address in the wholesale settings gets an email of its own...
	settings, err := wholesale.LoadSettings(ctx)
	if err != nil || strings.EqualFold(settings.NotifyEmail, user.Email) {
		return nil, err
	}

	message, err := newAlert(ctx, application.StoreID)
	if err != nil {
		return nil, err
	}

	message.Title, message.Text = application.Name+" wants to buy wholesale", application.Message
	message.Action, message.URL = "Read and decide", "/wholesale/applications/"+strconv.FormatInt(application.ID, 10)

	return message, nil
}
