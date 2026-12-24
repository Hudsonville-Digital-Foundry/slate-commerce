package marketing

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// pictureWidth is twice what the email shows, for sharp screens.
const pictureWidth = 112

// Email is a step of a flow, filled in for one person.
type Email struct {
	Subject        string
	Step           models.MarketingFlowStep
	Lines          []Line
	Currency       string
	Code           string
	URL            string
	UnsubscribeURL string
	Store          string
	PostalAddress  string

	replyTo  string
	oneClick string
}

func (e Email) Build() mail.Message {
	message := mail.Message{Subject: e.Subject, View: "mails.marketing-cart", Data: e}

	if e.replyTo != "" {
		message.ReplyTo = []mail.Address{mail.Addr(e.replyTo)}
	}

	if e.oneClick != "" {
		message.Headers = map[string]string{
			"List-Unsubscribe":      "<" + e.oneClick + ">",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		}
	}

	return message
}

// Money writes an amount in the store's currency.
func (e Email) Money(amount int64) string { return money.Format(amount, e.Currency) }

// Line is something in the cart that an email is about.
type Line struct {
	Title        string
	VariantTitle string
	ImageURL     string
	Price        int64
	Quantity     int64
}

// Total is what a line costs before discounts.
func (l Line) Total() int64 { return l.Price * l.Quantity }

func cartEmail(ctx context.Context, message models.MarketingMessage) (email Email, unwanted string, err error) {
	if message.Cart == nil {
		return email, "The cart is gone.", nil
	}

	cart := *message.Cart

	bought, err := db.SelectOne[bool](ctx, `
		select exists (select 1 from orders where cart_id = ? and status <> 'canceled')
			or exists (select 1 from orders where email = ? and paid_at >= ?)`, cart.ID, message.Email, cart.UpdatedAt)
	if err != nil {
		return email, "", err
	}
	if bought {
		return email, "They have ordered.", nil
	}

	quote, err := checkout.Price(ctx, cart, checkout.Destination{})
	if err != nil {
		return email, "", err
	}
	for _, problem := range quote.Problems {
		if problem.Field == "cart" {
			return email, "The cart can't be ordered. " + problem.Message, nil
		}
	}

	if email, err = compose(ctx, *message.MarketingFlowStep); err != nil {
		return email, "", err
	}

	for _, line := range quote.Lines {
		email.Lines = append(email.Lines, Line{
			Title: line.Title, VariantTitle: line.VariantTitle, ImageURL: store.From(ctx).Absolute(line.ImageURL),
			Price: line.Price, Quantity: line.Quantity,
		})
	}

	email.Currency = quote.Currency
	email.URL = link(ctx, message) + "/cart"
	email.UnsubscribeURL = link(ctx, message) + "/unsubscribe"
	email.oneClick = store.From(ctx).URL + "/api/email/" + message.Token + "/unsubscribe"
	email.Code, err = offer(ctx, cart, quote, message.MarketingFlowStep.DiscountCode)

	return email, "", err
}

func compose(ctx context.Context, step models.MarketingFlowStep) (Email, error) {
	settings, err := LoadSettings(ctx)

	return Email{
		Subject: step.Subject, Step: step, Store: store.From(ctx).Name,
		PostalAddress: settings.PostalAddress, replyTo: settings.ReplyTo,
	}, err
}

func link(ctx context.Context, message models.MarketingMessage) string {
	return store.From(ctx).URL + "/email/" + message.Token
}

// offer returns a step's discount code when it works for a cart that has none.
func offer(ctx context.Context, cart models.Cart, quote checkout.Quote, code string) (string, error) {
	if code == "" || quote.DiscountCode != "" {
		return "", nil
	}

	cart.DiscountCode = code
	quote, err := checkout.Price(ctx, cart, checkout.Destination{})

	return quote.DiscountCode, err
}

// Follow records that someone came back from an email, and returns where to
// send them: their checkout with the email's discount, or the store when
// their cart is gone.
func Follow(ctx context.Context, message models.MarketingMessage) (string, error) {
	if message.ClickedAt == nil {
		if err := model.Update(ctx, &message, db.Values{"clicked_at": date.Now(ctx)}); err != nil {
			return "", err
		}
	}

	if err := model.Load(ctx, &message, "cart", "marketing_flow_step"); err != nil {
		return "", err
	}

	shop := store.From(ctx)
	if message.Cart == nil {
		return shop.SiteURL, nil
	}

	cart := *message.Cart

	if order, err := checkout.CompletedOrder(ctx, cart); err != nil {
		return "", err
	} else if order != nil {
		return checkout.OrderURL(ctx, *order), nil
	}

	if message.MarketingFlowStep != nil && message.MarketingFlowStep.DiscountCode != "" {
		quote, err := checkout.Price(ctx, cart, checkout.Destination{})
		if err != nil {
			return "", err
		}

		code, err := offer(ctx, cart, quote, message.MarketingFlowStep.DiscountCode)
		if err != nil {
			return "", err
		}

		if code != "" {
			if err := checkout.SetDiscount(ctx, cart, code); err != nil {
				return "", err
			}
		}
	}

	return shop.URL + "/checkout/" + cart.Token, nil
}

// Stop unsubscribes whoever got a message.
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

// Sample is what a step looks like with a few of the store's products in it.
func Sample(ctx context.Context, step models.MarketingFlowStep) (Email, error) {
	email, err := compose(ctx, step)
	if err != nil {
		return email, err
	}

	products, err := models.Kept[models.Product]().WhereEq("status", models.ProductActive).OrderBy("id").Limit(2).
		With("variants", "media.stored_image", "media.video.poster").Get(ctx)
	if err != nil {
		return email, err
	}

	for _, product := range products {
		if len(product.Variants) == 0 {
			continue
		}

		line := Line{Title: product.Title, Price: product.Variants[0].Price, Quantity: 1}
		if pictures := images.Of(product); len(pictures) > 0 {
			line.ImageURL = store.From(ctx).Absolute(images.AtLeast(ctx, pictures[0], pictureWidth))
		}

		email.Lines = append(email.Lines, line)
	}

	shop := store.From(ctx)
	email.Currency, email.Code = shop.Currency, step.DiscountCode
	email.URL, email.UnsubscribeURL = shop.SiteURL, shop.SiteURL

	return email, nil
}

// SendSample emails a step to a member of staff.
func SendSample(ctx context.Context, step models.MarketingFlowStep, to string) error {
	email, err := Sample(ctx, step)
	if err != nil {
		return err
	}

	email.Subject = "Test: " + email.Subject

	return mail.To(mail.Addr(to)).Send(ctx, email)
}
