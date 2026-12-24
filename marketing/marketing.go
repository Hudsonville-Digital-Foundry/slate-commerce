// Package marketing writes to customers on the store's behalf: it keeps who
// agreed to that, decides who gets which email, and sends them.
package marketing

import (
	"context"
	"encoding/json"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// influence is how long after following an email an order still counts for it.
// Those about a cart are different: they count for that cart.
const influence = 5 * 24 * time.Hour

// Problem is something that staff have to correct.
type Problem struct{ Field, Message string }

func (p *Problem) Error() string { return p.Message }

// Package follows orders, to see which ones came of an email.
type Package struct{}

func (Package) Register(app *laravel.Registrar) error {
	laravel.Builder[outbox.Registry](app).Subscribe(outbox.Subscriber{
		Name:   "marketing",
		Topics: []string{outbox.OrderPaid},
		Handle: orderPaid,
	})

	return nil
}

func orderPaid(ctx context.Context, event outbox.Event) error {
	var data struct {
		OrderID int64 `json:"order_id"`
	}
	if err := json.Unmarshal(event.Data, &data); err != nil {
		return err
	}

	order, err := model.Find[models.Order](ctx, data.OrderID)
	if err != nil {
		return err
	}

	if order.Source != models.SourceOnline || order.CartID == nil {
		return nil
	}

	if ctx, err = store.On(ctx, order.StoreID); err != nil {
		return err
	}

	cart, err := model.Find[models.Cart](ctx, *order.CartID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	if cart.AcceptsMarketing && cart.Email == order.Email {
		if err := subscribeAtCheckout(ctx, order); err != nil {
			return err
		}
	}

	return credit(ctx, order)
}

// credit ties an order to the last email that its shopper followed: one about
// the cart, or any other that they followed in the days before.
func credit(ctx context.Context, order models.Order) error {
	_, err := db.Exec(ctx, `
		update marketing_messages set order_id = ?, updated_at = now()
		where id = (
			select id from marketing_messages
			where store_id = ? and clicked_at <= ? and (cart_id = ? or (marketing_campaign_id is not null or about_id is not null) and email = ? and clicked_at > ?)
			order by clicked_at desc, id desc limit 1
		) and not exists (select 1 from marketing_messages where order_id = ?)`,
		order.ID, order.StoreID, *order.PaidAt, *order.CartID, normalize(order.Email), order.PaidAt.Add(-influence), order.ID)

	return err
}

// Reaches reports whether text messages and rewards cover the store that ctx is
// about. For now, that is only the first store.
func Reaches(ctx context.Context) bool { return store.From(ctx).ID == models.FirstStore }

// LoadSettings reads the settings of the store that ctx is about.
func LoadSettings(ctx context.Context) (models.MarketingSettings, error) {
	storeID := store.From(ctx).ID

	settings, err := model.Query[models.MarketingSettings]().WhereEq("store_id", storeID).First(ctx)
	if db.IsNotFound(err) {
		return models.MarketingSettings{
			StoreID: storeID, ConsentText: "Email me with news and offers",
			SignupText: "Get news and offers by email. You can unsubscribe at any time.", ProductPath: "/products/{handle}",
		}, nil
	}

	return settings, err
}

// OnlyLogged reports whether emails are written to the log and go nowhere,
// as in a new installation.
func OnlyLogged(ctx context.Context) bool {
	return config.From(ctx).Mail.Mailer == "log"
}
