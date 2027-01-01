# Writing a module

A module is a Go package that adds a payment service, a sales channel, shipping rates, shipping labels, tax, a catalog or market prices of trading cards, a social network, or another feature. It is compiled into Slate and then switched on and configured in the admin, where Slate draws its settings form.

This one offers local delivery for a set price:

```go
// Package localdelivery offers delivery to nearby postal codes.
package localdelivery

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/shipping"
)

const id = "local_delivery"

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          id,
		Name:        "Local delivery",
		Description: "Offers delivery to nearby postal codes.",
		Settings: []module.Setting{
			{Key: "postal_codes", Label: "Postal codes", Kind: module.Text, Required: true, Help: "Separate them with spaces."},
			{Key: "price", Label: "Price in cents", Kind: module.Text, Default: "500"},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Shipping(rates{})

	return nil
}

// Check runs before settings are saved.
func (Module) Check(_ context.Context, settings module.Settings) error {
	if price, err := strconv.ParseInt(settings["price"], 10, 64); err != nil || price < 0 {
		return &module.Problem{Key: "price", Message: "Enter a whole number, such as 500."}
	}

	return nil
}

type rates struct{}

func (rates) Rates(ctx context.Context, parcel shipping.Parcel) ([]shipping.Rate, error) {
	settings, err := module.Load(ctx, id)
	if err != nil {
		return nil, err
	}

	if !slices.Contains(strings.Fields(settings["postal_codes"]), parcel.Address.PostalCode) {
		return nil, nil
	}

	price, err := strconv.ParseInt(settings["price"], 10, 64)

	return []shipping.Rate{{ID: "local", Name: "Local delivery", Amount: price}}, err
}
```

A parcel also has its `Items`, each with a quantity and a weight in grams.

Does the other service need an address of yours, such as a webhook or a callback URL? Give the setting that goes with it an `Address`, such as `&module.Address{Label: "Webhook URL", URL: "/api/webhooks/payments/acme"}`. Slate puts the store's address in front, and shows it under the field with a button to copy it. An address that doesn't go with a setting, such as a feed, goes in the `Addresses` of your module's `Info`.

Add it to the list in `bootstrap/app.go` and build Slate again:

```go
module.Install(
	// ...
	localdelivery.New(),
),
```

The package can live in `modules/` or in a Go module of its own.

The **Modules** page has a tab for each kind of shop. A module goes under **Core** unless its `Info` lists other `Industries`, such as `[]module.Industry{module.Games, module.Secondhand}`. The tabs are in `module/industry.go`.

## What a module can add

| Method | Adds |
| :-- | :-- |
| `Payment` | A way to pay. See `payment.Provider`. |
| `Shipping` | Delivery options at checkout. See `shipping.Provider`. |
| `Labels` | Shipping labels to buy from an order in the admin. See `label.Provider`. |
| `Tax` | A tax calculation that replaces the fixed rates. See `tax.Provider`, and `modules/stripe/tax.go` for one that also reports sales. |
| `Subscribe` | A handler for [events](webhooks.md#events), such as a paid order or changed stock. |
| `Every` | Work that repeats, such as fetching sales from another system. |
| `Connector` | A system to keep products and stock [in sync](sync.md) with, and to copy orders from. See [Writing a connector](connectors.md). |
| `Network` | A social network to post on. See [below](#social-networks). |
| `Texts` | A service that sends text messages. See [below](#text-services). |
| `API` | Routes under `/api`, such as for another system's webhooks. |
| `Web`, `Views` | Pages for browsers, with sessions and CSRF protection. |

A module can also keep links between Slate's records and another system's (`Link`, `Links`), remember how far a sync got (`Remember`, `State`), and list a problem that staff should look at (`Issue`, `Settle`). Modules can't add their own screens to the admin yet.

Send requests with the framework's `httpclient`. In a [restored store that is still paused](updating.md#switching-a-restored-store-on), Slate stops those requests and doesn't run `Every` or `Subscribe`, so a module needs nothing of its own for that.

## Social networks

A module that registers a `network.Network` can be connected under **Marketing**, **Social media**, once for each account. Slate keeps the calendar, checks the length of a text, prepares the images, and tries again after errors. The module only posts.

- `Traits` and `Length` say what fits.
- `Open` returns a `network.Client` that checks an account and publishes a post.
- Add `network.Authorizer` if owners have to sign in at the network.

Slate calls `Publish` again when an answer never came, so a module has to remember in `Post.Progress` what it did, and find out whether the post is there already. `modules/bluesky` is the smallest example, and `modules/meta` has three networks where owners sign in.

## Text services

A module that registers a `texting.Provider` sends the store's [text messages](texts.md). Slate keeps who agreed, writes the texts, and decides when they go out.

- `Number` is the number that people text to in the first store. The other stores have their own, which staff enter under **Text messages**, and `Owns` says whether one belongs to the account.
- Send each text from its `From`, and pass on the number that someone texted as `To` of a reply. That's how Slate knows which store it's about.
- `Send` hands over one text. Return `texting.Refused` when the service clearly said no, and `texting.ErrBusy` when the text surely wasn't sent and may be later. After any other error, Slate doesn't send the text again.
- `Receive` checks that a webhook comes from the service, and returns what someone replied or that a text didn't arrive. The service calls `/api/webhooks/texts/` followed by the module's ID.

`modules/twilio` is the example.

## Rules that keep money and stock right

- **Expect repeats.** An event is delivered at least once, so handling it twice must be harmless. `Event.ID` stays the same.
- **Pass on the keys you are given.** `payment.Request.Key` and `payment.Refund.Key` stay the same when Slate tries again. Send them as the provider's idempotency key.
- **Say when you don't know.** Wrap `payment.ErrRefused`, or return `label.Refused`, only when the provider clearly said no. After any other error, Slate assumes the money may have moved and asks again.
- **Don't trust a webhook's contents.** Verify its signature and return the payment's reference. Slate then looks the payment up.
- **Never change a module's ID.** It is stored with orders.

`modules/testpayments` is a small payment module to read first. `modules/square` is a complete sales channel.
