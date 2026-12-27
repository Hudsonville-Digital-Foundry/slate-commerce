package marketing

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	// maxAlerts is how many variants one address can wait for.
	maxAlerts = 50
	// Nobody still wants to hear about a product after this.
	stale = 365 * 24 * time.Hour
)

// AskForStock remembers that someone wants one email when a variant is back.
// The caller can't tell whether they get no marketing emails.
func AskForStock(ctx context.Context, email string, variantID int64) error {
	if _, active, err := running(ctx, models.FlowBackInStock); err != nil {
		return err
	} else if !active {
		return &Problem{"email", "This store doesn't send these emails now."}
	}

	variant, sells, err := variantForSale(ctx, variantID)
	switch {
	case err != nil:
		return err
	case variant == nil:
		return &Problem{"variant_id", "This product isn't for sale."}
	case sells:
		return &Problem{"variant_id", "This is in stock now."}
	}

	email = normalize(email)

	waiting, err := model.Query[models.StockAlert]().WhereEq("store_id", store.From(ctx).ID).WhereEq("email", email).WhereNull("notified_at").Count(ctx)
	if err != nil {
		return err
	}
	if waiting >= maxAlerts {
		return &Problem{"email", "This address waits for too many products already."}
	}

	return waitFor(ctx, email, variantID)
}

func waitFor(ctx context.Context, email string, variantID int64) error {
	now := date.Now(ctx)
	_, err := db.Exec(ctx, `
		insert into stock_alerts (store_id, email, variant_id, created_at, updated_at) values (?, ?, ?, ?, ?)
		on conflict (store_id, variant_id, email) where notified_at is null do nothing`, store.From(ctx).ID, email, variantID, now, now)

	return err
}

// variantForSale returns a variant of an active product, or nil, and whether
// it can be bought now.
func variantForSale(ctx context.Context, variantID int64) (*models.Variant, bool, error) {
	variant, err := models.Kept[models.Variant]().WhereEq("id", variantID).With("product.media.stored_image", "product.media.video.poster", "photos.stored_image").First(ctx)
	if db.IsNotFound(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}

	onSale, err := models.OnSale(store.From(ctx).ID).WhereEq("id", variant.ProductID).Exists(ctx)
	if err != nil || !onSale {
		return nil, false, err
	}

	left, err := inventory.Available(ctx, []int64{variantID})
	units, tracked := left[variantID]

	return &variant, !tracked || units > 0, err
}

// enrollAlerts plans an email to everyone whose variant is back.
func enrollAlerts(ctx context.Context) error {
	flow, active, err := running(ctx, models.FlowBackInStock)
	if err != nil || !active {
		return err
	}

	now, storeID := date.Now(ctx), store.From(ctx).ID

	_, err = db.Exec(ctx, `
		with told as (
			update stock_alerts set notified_at = ?, updated_at = ? where id in (
				select a.id from stock_alerts a
				join variants v on v.id = a.variant_id and v.deleted_at is null
				join products p on p.id = v.product_id and p.deleted_at is null and p.status = 'active' and `+models.SoldInSQL("p.id")+`
				where a.store_id = ? and a.notified_at is null and `+inventory.BuyableSQL+`
				order by a.id limit ? for update of a skip locked
			) returning id, email
		)
		insert into marketing_messages (store_id, token, email, marketing_flow_id, marketing_flow_step_id, about_id, status, next_attempt_at, created_at, updated_at)
		select ?, replace(gen_random_uuid()::text, '-', ''), email, ?, ?, id, ?, ?, ?, ? from told
		order by id on conflict (marketing_flow_step_id, about_id) do nothing`,
		now, now, storeID, storeID, storeID, enrolled, storeID, flow.ID, flow.Steps[0].ID, models.MessagePlanned, now, now, now)

	return err
}

func stockEmail(ctx context.Context, message models.MarketingMessage) (mail.Mailable, string, error) {
	alert, err := model.Query[models.StockAlert]().WhereEq("id", message.AboutID).First(ctx)
	if db.IsNotFound(err) {
		return nil, "They don't wait for it anymore.", nil
	}
	if err != nil {
		return nil, "", err
	}

	variant, sells, err := variantForSale(ctx, alert.VariantID)
	if err != nil {
		return nil, "", err
	}
	if variant == nil || !sells {
		// They hear about it the next time...
		return nil, "It sold out again before this was sent. They stay on the list.", waitFor(ctx, alert.Email, alert.VariantID)
	}

	return productEmail(ctx, message, *variant, nameOf(*variant))
}

// productEmail is an email about one variant, by the name that it gives it.
func productEmail(ctx context.Context, message models.MarketingMessage, variant models.Variant, title string) (mail.Mailable, string, error) {
	email, err := composeFor(ctx, message)
	if err != nil {
		return nil, "", err
	}

	terms, err := pricing.For(ctx, nil, []int64{variant.ID})
	if err != nil {
		return nil, "", err
	}

	shop := store.From(ctx)
	picture := pictureOf(ctx, *variant.Product)
	if own := images.Showing(*variant.Product, variant); own != nil {
		picture = shop.Absolute(images.AtLeast(ctx, *own, pictureWidth))
	}

	email.name(title)
	email.URL = link(ctx, message) + "/go"
	email.Products = []Tile{{Title: title, ImageURL: picture, Price: money.Format(terms.Price(variant, 1), shop.Currency), URL: email.URL}}
	email.Code, err = working(ctx, message.MarketingFlowStep.DiscountCode)

	return email, "", err
}

// nameOf is a product's title, with that of the variant when it has a choice.
func nameOf(variant models.Variant) string {
	if len(variant.Product.Options.V) == 0 || variant.Title == "" {
		return variant.Product.Title
	}

	return variant.Product.Title + " (" + variant.Title + ")"
}

func followAlert(ctx context.Context, message models.MarketingMessage) (string, error) {
	alert, err := model.Query[models.StockAlert]().WhereEq("id", message.AboutID).With("variant").First(ctx)
	if db.IsNotFound(err) {
		return store.From(ctx).SiteURL, nil
	}
	if err != nil {
		return "", err
	}

	return variantAddress(ctx, alert.Variant.ProductID, alert.VariantID)
}

// variantAddress is the page of a product with one of its variants chosen.
func variantAddress(ctx context.Context, productID, variantID int64) (string, error) {
	address, err := productAddress(ctx, productID)
	if err != nil || address == store.From(ctx).SiteURL {
		return address, err
	}

	separator := "?"
	if strings.Contains(address, "?") {
		separator = "&"
	}

	return address + separator + "variant=" + strconv.FormatInt(variantID, 10), nil
}

// Wanted is a variant that people wait for.
type Wanted struct {
	ProductID    int64  `json:"product_id"`
	Title        string `json:"title"`
	VariantTitle string `json:"variant_title"`
	People       int64  `json:"people"`
}

// MostWanted lists the variants that most people wait for in a store.
func MostWanted(ctx context.Context) ([]Wanted, error) {
	return db.Select[Wanted](ctx, `
		select p.id as product_id, p.title, case when p.options = '[]' then '' else v.title end as variant_title, count(*) as people
		from stock_alerts a join variants v on v.id = a.variant_id join products p on p.id = v.product_id
		where a.store_id = ? and a.notified_at is null and v.deleted_at is null and p.deleted_at is null
		group by p.id, v.id order by people desc, p.title, v.id limit 20`, store.From(ctx).ID)
}
