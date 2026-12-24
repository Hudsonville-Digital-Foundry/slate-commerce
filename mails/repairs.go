package mails

import (
	"context"
	"encoding/json"

	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Repair is an email about a customer's device.
type Repair struct {
	Store  string
	URL    string
	Title  string
	Text   string
	Action string
	Total  string
	Repair models.Repair

	from sender
}

func (m Repair) Build() mail.Message {
	return m.from.sign(mail.Message{Subject: m.Title, View: "mails.repair", Data: m})
}

func sendRepair(ctx context.Context, event outbox.Event) error {
	var data struct {
		ID     int64  `json:"repair_id"`
		Status string `json:"status"`
		Notify bool   `json:"notify"`
	}
	if err := json.Unmarshal(event.Data, &data); err != nil || !data.Notify {
		return err
	}

	repair, err := model.Query[models.Repair]().With("customer", "items", "payments").Find(ctx, data.ID)
	if err != nil {
		return err
	}

	// Things may have moved on while the mail server was away...
	if repair.Customer.Email == nil || repair.Status != data.Status {
		return nil
	}

	if ctx, err = store.On(ctx, repair.StoreID); err != nil {
		return err
	}

	shop := store.From(ctx)
	message := Repair{Store: shop.Name, from: sender{shop}, URL: repairs.URL(ctx, repair), Repair: repair, Action: "Follow your repair"}

	switch event.Topic {
	case outbox.RepairReceived:
		message.Title, message.Text = "We have your "+repair.Device, "We'll take a look and let you know what we find."
	case outbox.RepairEstimated:
		message.Title, message.Text = "What it costs to repair your "+repair.Device, "Check the estimate, and tell us whether we can start."
		message.Action, message.Total = "See the estimate", money.Format(repair.Total(), repair.Currency)
	case outbox.RepairReady:
		message.Title, message.Text = "Your "+repair.Device+" is ready", "You can come and pick it up."
		if left := repair.Total() - repair.Paid(); left > 0 {
			message.Total = money.Format(left, repair.Currency) + " left to pay"
		}
	}

	return mail.To(mail.Addr(*repair.Customer.Email)).Send(ctx, message)
}
