package mails

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/alerts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/wholesale"
	"github.com/hudsonville-digital-foundry/slate-commerce/backups"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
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
		outbox.SyncStopped: aboutSync, outbox.SyncResumed: aboutSync,
		outbox.BackupFailed: aboutBackup,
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

	// The email looks like the store that it is about...
	return mail.To(mail.Addr(user.Email)).Send(store.With(ctx, message.from.store), *message)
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

	total := money.Show(order.Total, order.Currency)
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

	total := money.Show(about.Total, repair.Currency)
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

func aboutSync(ctx context.Context, user models.User, event outbox.Event) (*Alert, error) {
	var about syncing.Outage
	if err := json.Unmarshal(event.Data, &about); err != nil {
		return nil, err
	}

	connection, err := model.Find[models.SyncConnection](ctx, about.ConnectionID)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	message, err := newAlert(ctx, connection.StoreID)
	if err != nil {
		return nil, err
	}

	may, err := access.Of(ctx, user)
	if err != nil {
		return nil, err
	}

	message.Action, message.URL = "Open your syncs", "/sync"
	if may.Can(access.SetUpSync) {
		message.Action, message.URL = "Open the connection", "/sync/connections/"+strconv.FormatInt(connection.ID, 10)
	}

	switch {
	case event.Topic == outbox.SyncResumed:
		message.Title = connection.Name + " is syncing again"
		message.Text = "It had stopped for about " + roughly(about.Lasted()) + ". Slate is catching up now, so give the counts a few minutes."
	case about.SignIn:
		message.Title = connection.Name + " stopped syncing"
		message.Text = "The sign-in has expired, so someone has to sign in again under Sync. Until then, stock and prices may be out of date, and you could sell something online that's already gone."
	default:
		message.Title = connection.Name + " stopped syncing"
		message.Text = "It hasn't worked for " + roughly(about.Lasted()) + ". Slate keeps trying by itself. Until it's back, stock and prices may be out of date, and you could sell something online that's already gone.\n\nThis is what went wrong: " + about.Reason
	}

	return message, nil
}

func aboutBackup(ctx context.Context, _ models.User, event outbox.Event) (*Alert, error) {
	var about backups.Failure
	if err := json.Unmarshal(event.Data, &about); err != nil {
		return nil, err
	}

	message, err := newAlert(ctx, models.FirstStore)
	if err != nil {
		return nil, err
	}

	message.storeID = 0
	message.Title = "Your backups need a look"
	message.Text = about.Reason + "\n\nYour store works as usual, but if the server broke now, you could lose what happened since your last good backup."
	message.Action, message.URL = "Open your backups", "/backups"

	return message, nil
}

func roughly(d time.Duration) string {
	for _, unit := range []struct {
		length time.Duration
		name   string
	}{{24 * time.Hour, "day"}, {time.Hour, "hour"}} {
		if d >= 2*unit.length {
			return fmt.Sprintf("%d %ss", int(d/unit.length), unit.name)
		}
	}

	return fmt.Sprintf("%d minutes", max(int(d.Minutes()), 2))
}
