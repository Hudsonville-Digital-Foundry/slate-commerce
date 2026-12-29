// Package email is where owners choose what sends the store's email.
package email

import (
	"context"
	"log/slog"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/mailers"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// account is what the page shows. It only says whether there is a key or a
// password, and never what it is.
type account struct {
	Service     string `json:"service"`
	Sender      string `json:"sender"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Unencrypted bool   `json:"unencrypted"`
	HasKey      bool   `json:"has_key"`
	HasPassword bool   `json:"has_password"`
	// Saved is false while the server's settings count.
	Saved bool `json:"saved"`
}

func shown(a mailers.Account) account {
	return account{
		Service: a.Service, Sender: a.Sender,
		Host: a.Server.Host, Port: a.Server.Port, Username: a.Server.Username, Unencrypted: a.Server.Unencrypted,
		HasKey: a.Key != "", HasPassword: a.Server.Password != "", Saved: a.Saved,
	}
}

// Sending is what the form for the store's own email shows.
func Sending(ctx context.Context) (inertia.Props, error) {
	main, err := mailers.Main(ctx)

	return inertia.Props{"account": shown(main), "server": mailers.FromServer(ctx).Service}, err
}

func Show(r *web.Request) *web.Response {
	props, err := Sending(r)
	if err != nil {
		return web.Fail(err)
	}

	second, err := mailers.ForMarketing(r)
	if err != nil {
		return web.Fail(err)
	}

	webhooks, err := marketing.Webhooks(r)
	if err != nil {
		return web.Fail(err)
	}

	ownAccount, err := marketing.HasAccount(r)
	if err != nil {
		return web.Fail(err)
	}

	props["marketing"], props["webhooks"], props["own_account"] = shown(second), webhooks, ownAccount

	return inertia.Render("Admin/Email", props)
}

type form struct {
	Service     string `json:"service"`
	Sender      string `json:"sender"`
	Key         string `json:"key"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	Unencrypted bool   `json:"unencrypted"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Sender, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Key, rule.Max(1000)),
		rule.Field(&f.Host, rule.Max(255)),
		rule.Field(&f.Username, rule.Max(255)),
		rule.Field(&f.Password, rule.Max(1000)),
	)
}

func Update(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	err = mailers.SaveMain(r, mailers.Account{
		Service: f.Service, Key: f.Key, Sender: f.Sender,
		Server: mailers.SMTPTransport{Host: f.Host, Port: f.Port, Username: f.Username, Password: f.Password, Unencrypted: f.Unencrypted},
	})
	if err == nil {
		slog.InfoContext(r, "Someone changed what sends the store's email", "service", f.Service, "user", models.CurrentUser(r).ID)
	}

	return respond.Saved(r, err, "Saved. Now send yourself a test email.")
}

// Destroy goes back to the server's settings.
func Destroy(r *web.Request) *web.Response {
	err := mailers.UseServer(r)
	if err == nil {
		slog.InfoContext(r, "Someone went back to the server's email settings", "user", models.CurrentUser(r).ID)
	}

	return respond.Saved(r, err, "Slate uses the settings on your server again.")
}
