// Package bambuddy sends what an order needs to the print queue of Bambuddy.
package bambuddy

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/prints"
	"github.com/hudsonville-digital-foundry/slate-commerce/bambuddy"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

// Earlier versions can't tell whether an order is in the queue already.
var oldest = []int{1, 2, 5, 7}

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          prints.ModuleID,
		Name:        "Bambuddy",
		Description: "Adds what people order to the print queue of your Bambu Lab printers. Choose the print files under Prints.",
		Industries:  []module.Industry{module.Printing},
		Settings: []module.Setting{
			{Key: "address", Label: "Address of Bambuddy", Kind: module.Text, Required: true, Help: "Such as http://192.168.1.20:8000. This server has to be able to reach it."},
			{Key: "key", Label: "API key", Kind: module.Secret, Required: true, Help: "From Settings, API Keys in Bambuddy. It only needs Read Status and Manage Queue."},
			{Key: "start", Label: "Start prints by themselves", Kind: module.Toggle, Default: "false", Help: "When this is off, prints wait in Bambuddy's queue until you start them there."},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Desk()
	app.Subscribe(handle, outbox.OrderPaid, outbox.OrderOwed, outbox.OrderRefunded, outbox.OrderCanceled)
	app.Every(20*time.Second, "prints", work)

	return nil
}

func handle(ctx context.Context, event outbox.Event) error {
	var order struct {
		ID int64 `json:"order_id"`
	}
	if err := json.Unmarshal(event.Data, &order); err != nil {
		return err
	}

	if event.Topic == outbox.OrderPaid || event.Topic == outbox.OrderOwed {
		return prints.Plan(ctx, order.ID)
	}

	return prints.Drop(ctx, order.ID)
}

// work stops before another process may start it.
func work(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	return prints.Work(ctx)
}

// Check asks Bambuddy for its version, and whether the key may do what Slate
// needs.
func (Module) Check(ctx context.Context, settings module.Settings) error {
	address, err := url.Parse(settings["address"])
	if err != nil || address.Host == "" || address.Scheme != "http" && address.Scheme != "https" {
		return &module.Problem{Key: "address", Message: "Enter the whole address, such as http://192.168.1.20:8000."}
	}

	client := prints.ClientOf(settings)

	version, err := client.Version(ctx)
	if _, refused := errors.AsType[*bambuddy.Error](err); refused {
		err = bambuddy.ErrStranger
	}
	if err != nil {
		return &module.Problem{Key: "address", Message: prints.Explain(err)}
	}
	if outdated(version) {
		return &module.Problem{Key: "address", Message: "This is Bambuddy " + version + ". Update it to 1.2.5.7 or later first."}
	}

	if err := client.CheckAccess(ctx); err != nil {
		return &module.Problem{Key: "key", Message: prints.Explain(err)}
	}

	return nil
}

func outdated(version string) bool {
	parts := strings.Split(version, ".")

	for i, least := range oldest {
		number := 0
		if i < len(parts) {
			// A test version ends in something like 7b2...
			digits := strings.TrimLeft(parts[i], "0123456789")
			number, _ = strconv.Atoi(strings.TrimSuffix(parts[i], digits))
		}

		if number != least {
			return number < least
		}
	}

	return false
}
