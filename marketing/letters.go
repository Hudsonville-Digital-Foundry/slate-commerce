package marketing

import (
	"cmp"
	"context"
	"slices"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// envelope is what every marketing email has around its text.
type envelope struct {
	from     mail.Address
	replyTo  []mail.Address
	oneClick string
}

func envelopeOf(ctx context.Context, settings models.MarketingSettings) (envelope, error) {
	shop := store.From(ctx)
	e := envelope{from: shop.Sender, replyTo: shop.ReplyTo}

	own, err := apart(ctx, settings)
	if own {
		e.from = mail.Addr(settings.Sender, shop.Name)
	}
	if settings.ReplyTo != "" {
		e.replyTo = []mail.Address{mail.Addr(settings.ReplyTo)}
	}

	return e, err
}

func (e envelope) address(message mail.Message) mail.Message {
	message.From, message.ReplyTo = e.from, e.replyTo

	if e.oneClick != "" {
		message.Headers = map[string]string{
			"List-Unsubscribe":      "<" + e.oneClick + ">",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		}
	}

	return message
}

func link(ctx context.Context, message models.MarketingMessage) string {
	return store.From(ctx).URL + "/email/" + message.Token
}

func oneClick(ctx context.Context, message models.MarketingMessage) string {
	return store.From(ctx).URL + "/api/email/" + message.Token + "/unsubscribe"
}

func clicked(ctx context.Context, message *models.MarketingMessage) error {
	if message.ClickedAt != nil {
		return nil
	}

	return model.Update(ctx, message, db.Values{"clicked_at": date.Now(ctx)})
}

// Stop unsubscribes whoever got a message from the store that sent it.
func Stop(ctx context.Context, message models.MarketingMessage) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if message.UnsubscribedAt == nil {
			if err := model.Update(ctx, &message, db.Values{"unsubscribed_at": date.Now(ctx)}); err != nil {
				return err
			}
		}

		return Unsubscribe(ctx, message.Email, SourceEmail)
	})
}

// linksOf gives every address in a campaign one that counts who follows it.
func linksOf(ctx context.Context, message models.MarketingMessage) func(address string) string {
	addresses := addressesIn(message.MarketingCampaign.Blocks.V)

	return func(address string) string {
		return link(ctx, message) + "/links/" + strconv.Itoa(slices.Index(addresses, address))
	}
}

// FollowLink records that someone followed a link in a campaign, and returns
// where it leads. It only knows links that staff put there.
func FollowLink(ctx context.Context, message models.MarketingMessage, number int) (string, error) {
	if err := clicked(ctx, &message); err != nil {
		return "", err
	}

	if err := model.Load(ctx, &message, "marketing_campaign"); err != nil {
		return "", err
	}

	home := store.From(ctx).SiteURL
	if message.MarketingCampaign == nil {
		return home, nil
	}

	blocks := message.MarketingCampaign.Blocks.V

	addresses := addressesIn(blocks)
	if number < 0 || number >= len(addresses) {
		return home, nil
	}

	// Emails from before the designer link to a product this way...
	if number < len(blocks) && blocks[number].Kind == models.BlockProduct && blocks[number].ProductID != 0 {
		return productAddress(ctx, blocks[number].ProductID)
	}

	return cmp.Or(addresses[number], home), nil
}

// productAddress is where the storefront shows a product, or the storefront
// itself when it isn't there anymore.
func productAddress(ctx context.Context, productID int64) (string, error) {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return "", err
	}

	product, err := models.OnSale(store.From(ctx).ID).WhereEq("id", productID).First(ctx)
	if db.IsNotFound(err) {
		return store.From(ctx).SiteURL, nil
	}

	return productURL(ctx, settings, product), err
}
