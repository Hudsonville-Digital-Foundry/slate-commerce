package marketing

import (
	"cmp"
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	// pictureWidth is twice what the email shows, for sharp screens.
	pictureWidth = 112
	// suggested is how many products an email suggests.
	suggested = 3
)

// Email is a step of a flow, filled in for one person.
type Email struct {
	Subject string
	Step    models.MarketingFlowStep
	// Lines are what is in someone's cart.
	Lines    []Line
	Currency string
	// Products are what the email is about, and Suggestions what else they might
	// like.
	Products    []Tile
	Suggestions []Tile
	Code        string
	URL         string
	// Why ends the sentence "You get this email because".
	Why            string
	UnsubscribeURL string
	Store          string
	PostalAddress  string

	envelope
}

func (e Email) Build() mail.Message {
	return e.address(mail.Message{Subject: e.Subject, View: "mails.marketing-flow", Data: e})
}

// Money writes an amount in the store's currency.
func (e Email) Money(amount int64) string { return money.Show(amount, e.Currency) }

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

// Tile is a product with a link.
type Tile struct {
	Title    string
	ImageURL string
	Price    string
	URL      string
}

var reasons = map[string]string{
	models.FlowAbandonedCart: "you left items in your cart at ",
	models.FlowWelcome:       "you signed up for emails from ",
	models.FlowAfterPurchase: "you ordered from ",
	models.FlowReviewRequest: "you ordered from ",
	models.FlowWinBack:       "you ordered from ",
	models.FlowBackInStock:   "you asked to hear about a product at ",
	models.FlowNewCopy:       "you asked to hear about a product at ",
	models.FlowBirthday:      "you told your birthday to ",
}

func compose(ctx context.Context, kind string, step models.MarketingFlowStep, firstName string) (Email, error) {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return Email{}, err
	}

	around, err := envelopeOf(ctx, settings)
	shop := store.From(ctx)

	step.PreviewText, step.Heading, step.Body = Greet(step.PreviewText, firstName), Greet(step.Heading, firstName), Greet(step.Body, firstName)

	return Email{
		Subject: Greet(step.Subject, firstName), Step: step, Store: shop.Name, Currency: shop.Currency, Why: reasons[kind] + shop.Name,
		PostalAddress: settings.PostalAddress, envelope: around,
	}, err
}

// composeFor starts the email for a message.
func composeFor(ctx context.Context, message models.MarketingMessage) (Email, error) {
	names, err := model.Query[models.Customer]().WhereEq("email", message.Email).Pluck[string](ctx, "first_name")
	if err != nil {
		return Email{}, err
	}

	email, err := compose(ctx, message.MarketingFlow.Kind, *message.MarketingFlowStep, strings.Join(names, ""))
	email.UnsubscribeURL = link(ctx, message) + "/unsubscribe"
	email.oneClick = oneClick(ctx, message)

	return email, err
}

// flowEmail makes the email for a step of any flow but abandoned carts.
func flowEmail(ctx context.Context, message models.MarketingMessage) (mail.Mailable, string, error) {
	flow := *message.MarketingFlow

	if flow.Audience == models.AudienceSubscribers && !asked(flow.Kind) {
		subscribed, err := Subscribed(ctx, message.Email)
		if err != nil || !subscribed {
			return nil, notAnymore, err
		}
	}

	if flow.Kind == models.FlowBackInStock {
		return stockEmail(ctx, message)
	}
	if flow.Kind == models.FlowNewCopy {
		return copyEmail(ctx, message)
	}

	order, unwanted, err := orderOf(ctx, message)
	if err != nil || unwanted != "" {
		return nil, unwanted, err
	}

	email, err := composeFor(ctx, message)
	if err != nil {
		return nil, "", err
	}

	email.URL = link(ctx, message) + "/go"
	if email.Code, err = working(ctx, message.MarketingFlowStep.DiscountCode); err != nil {
		return nil, "", err
	}

	if flow.Kind == models.FlowReviewRequest {
		ids, err := unreviewed(ctx, order)
		if err != nil || len(ids) == 0 {
			return nil, "There is nothing left for them to review.", err
		}

		if email.Products, err = tiles(ctx, ids, func(models.Product) string { return email.URL }); err != nil {
			return nil, "", err
		}
	}

	if message.MarketingFlowStep.ShowsProducts {
		email.Suggestions, err = suggest(ctx, message.Email, func(product models.Product) string {
			return link(ctx, message) + "/products/" + strconv.FormatInt(product.ID, 10)
		})
	}

	return email, "", err
}

// orderOf returns the order that a message is about, if it is about one, or
// says why there is nothing to write anymore.
func orderOf(ctx context.Context, message models.MarketingMessage) (order models.Order, unwanted string, err error) {
	kind := message.MarketingFlow.Kind
	if kind == models.FlowWelcome || kind == models.FlowBirthday {
		return order, "", nil
	}

	order, err = model.Query[models.Order]().WhereEq("id", message.AboutID).First(ctx)
	if db.IsNotFound(err) {
		return order, "The order is gone.", nil
	}
	if err != nil {
		return order, "", err
	}

	if order.Status == models.OrderCanceled || kind != models.FlowWinBack && order.PaymentStatus == models.PaymentRefunded {
		return order, "The order was canceled or refunded.", nil
	}

	if kind == models.FlowWinBack {
		again, err := db.SelectOne[bool](ctx, `
			select exists (select 1 from orders where store_id = ? and customer_id = ? and status <> 'canceled' and paid_at > ?)`, order.StoreID, order.CustomerID, order.PaidAt)
		if err != nil || again {
			return order, "They have ordered.", err
		}
	}

	return order, "", nil
}

// unreviewed lists the products of an order that its customer can still review.
func unreviewed(ctx context.Context, order models.Order) ([]int64, error) {
	return db.Select[int64](ctx, `
		select p.id from products p where p.status = 'active' and p.deleted_at is null and `+models.SoldInSQL("p.id")+`
			and exists (select 1 from order_items i where i.order_id = ? and i.product_id = p.id and i.fulfilled_quantity > 0)
			and not exists (select 1 from reviews r where r.product_id = p.id and r.customer_id = ?)
		order by p.title, p.id`, order.StoreID, order.StoreID, order.ID, order.CustomerID)
}

// suggest returns what sold best in the last three months, apart from what
// someone has bought. New products follow when that isn't enough.
func suggest(ctx context.Context, email string, address func(models.Product) string) ([]Tile, error) {
	ids, err := popular(ctx, email, suggested)
	if err != nil {
		return nil, err
	}

	return tiles(ctx, ids, address)
}

func popular(ctx context.Context, email string, limit int) ([]int64, error) {
	storeID := store.From(ctx).ID

	return db.Select[int64](ctx, `
		select p.id from products p left join (
			select i.product_id, sum(i.quantity) as units from order_items i join orders o on o.id = i.order_id
			where o.store_id = ? and o.paid_at > ? and o.status <> 'canceled' group by i.product_id
		) s on s.product_id = p.id
		where p.status = 'active' and p.deleted_at is null and `+models.SoldInSQL("p.id")+`
		and exists (select 1 from variants v where v.product_id = p.id and v.deleted_at is null and `+inventory.BuyableSQL+`)
		and not exists (
			select 1 from order_items i join orders o on o.id = i.order_id
			where i.product_id = p.id and o.email = ? and o.paid_at is not null
		)
		order by coalesce(s.units, 0) desc, p.id desc limit ?`, storeID, date.Now(ctx).AddDate(0, -3, 0), storeID, storeID, email, limit)
}

// newest returns what was added last, those with a picture first.
func newest(ctx context.Context, limit int) ([]int64, error) {
	storeID := store.From(ctx).ID

	return db.Select[int64](ctx, `
		select p.id from products p where p.status = 'active' and p.deleted_at is null and `+models.SoldInSQL("p.id")+`
		and exists (select 1 from variants v where v.product_id = p.id and v.deleted_at is null and `+inventory.BuyableSQL+`)
		order by exists (select 1 from product_media m where m.product_id = p.id) desc, p.id desc limit ?`, storeID, storeID, limit)
}

// tiles describes products in the order of their IDs.
func tiles(ctx context.Context, ids []int64, address func(models.Product) string) ([]Tile, error) {
	return tilesOf(ctx, ids, pictureWidth, address)
}

// tilesOf is tiles with pictures of another width.
func tilesOf(ctx context.Context, ids []int64, width int, address func(models.Product) string) ([]Tile, error) {
	products, err := productsByID(ctx, ids)
	if err != nil {
		return nil, err
	}

	terms, err := termsFor(ctx, products)
	shown := []Tile{}

	for _, id := range ids {
		if product, ok := products[id]; ok {
			shown = append(shown, Tile{
				Title: product.Title, ImageURL: pictureOf(ctx, product, width), Price: priceOf(product, terms, store.From(ctx).Currency), URL: address(product),
			})
		}
	}

	return shown, err
}

func pictureOf(ctx context.Context, product models.Product, width int) string {
	pictures := images.Of(product)
	if len(pictures) == 0 {
		return ""
	}

	return images.ForMail(ctx, pictures[0], width)
}

// working returns a discount code if it works now.
func working(ctx context.Context, code string) (string, error) {
	return workingAt(ctx, code, date.Now(ctx))
}

func workingAt(ctx context.Context, code string, at time.Time) (string, error) {
	if code == "" {
		return "", nil
	}

	found, err := model.Query[models.DiscountCode]().WhereEq("code", code).With("discount").First(ctx)
	if db.IsNotFound(err) {
		return "", nil
	}
	if err != nil || found.Discount.StoreID != store.From(ctx).ID || !found.Discount.Runs(at) || found.Discount.UsedUp() || found.Discount.CustomerID != nil {
		return "", err
	}

	return code, nil
}

// Follow records that someone came back from an email, and returns where its
// button leads.
func Follow(ctx context.Context, message models.MarketingMessage) (string, error) {
	if err := clicked(ctx, &message); err != nil {
		return "", err
	}

	if err := model.Load(ctx, &message, "cart", "marketing_flow", "marketing_flow_step"); err != nil {
		return "", err
	}

	home := store.From(ctx).SiteURL

	switch {
	case message.MarketingFlow == nil:
		return home, nil
	case message.MarketingFlow.Kind == models.FlowAbandonedCart:
		return followCart(ctx, message)
	case message.MarketingFlow.Kind == models.FlowBackInStock:
		return followAlert(ctx, message)
	case message.MarketingFlow.Kind == models.FlowNewCopy:
		return followCopyAlert(ctx, message)
	case message.MarketingFlow.Kind == models.FlowReviewRequest:
		order, err := model.Query[models.Order]().WhereEq("id", message.AboutID).First(ctx)
		if db.IsNotFound(err) {
			return home, nil
		}

		return checkout.OrderURL(ctx, order) + "#reviews", err
	}

	return home, nil
}

// FollowProduct records that someone followed a product in an email, and
// returns where it is.
func FollowProduct(ctx context.Context, message models.MarketingMessage, productID int64) (string, error) {
	if err := clicked(ctx, &message); err != nil {
		return "", err
	}

	return productAddress(ctx, productID)
}

// Sample is what a step looks like with a few of the store's products in it.
func Sample(ctx context.Context, kind string, step models.MarketingFlowStep, firstName string) (Email, error) {
	email, err := compose(ctx, kind, step, firstName)
	if err != nil {
		return email, err
	}

	shop := store.From(ctx)
	email.Code, email.URL, email.UnsubscribeURL = step.DiscountCode, shop.SiteURL, shop.SiteURL
	home := func(models.Product) string { return shop.SiteURL }

	if kind != models.FlowAbandonedCart && step.ShowsProducts {
		if email.Suggestions, err = suggest(ctx, "", home); err != nil {
			return email, err
		}
	}

	ids, err := models.OnSale(shop.ID).OrderBy("id").Limit(2).Pluck[int64](ctx, "id")
	if err != nil {
		return email, err
	}

	switch kind {
	case models.FlowAbandonedCart:
		products, err := productsByID(ctx, ids)
		if err != nil {
			return email, err
		}

		terms, err := termsFor(ctx, products)
		if err != nil {
			return email, err
		}

		for _, id := range ids {
			if product, ok := products[id]; ok {
				email.Lines = append(email.Lines, Line{
					Title: product.Title, Price: terms.Price(product.Variants[0], 1), Quantity: 1, ImageURL: pictureOf(ctx, product, pictureWidth),
				})
			}
		}
	case models.FlowReviewRequest:
		email.Products, err = tiles(ctx, ids, home)
	case models.FlowBackInStock, models.FlowNewCopy:
		if email.Products, err = tiles(ctx, ids[:min(1, len(ids))], home); len(email.Products) > 0 {
			email.name(email.Products[0].Title)
		}
	}

	return email, err
}

// SendSample emails a step to a member of staff.
func SendSample(ctx context.Context, kind string, step models.MarketingFlowStep, to models.User) error {
	firstName, _, _ := strings.Cut(to.Name, " ")

	email, err := Sample(ctx, kind, step, firstName)
	if err != nil {
		return err
	}

	email.Subject = "Test: " + email.Subject

	mailer, err := mailTo(ctx, to.Email)
	if err != nil {
		return err
	}

	return mailer.Send(ctx, email)
}

// name fills in {product}.
func (e *Email) name(product string) {
	for _, text := range []*string{&e.Subject, &e.Step.PreviewText, &e.Step.Heading, &e.Step.Body} {
		*text = strings.ReplaceAll(*text, "{product}", cmp.Or(product, "It"))
	}
}
