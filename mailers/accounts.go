package mailers

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	netmail "net/mail"
	"slices"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/mail/resend"
	"go.laravel.com/model"
	"golang.org/x/net/idna"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
)

// DefaultPort is where most mail servers take email.
const DefaultPort = 587

// Account is how email leaves the store.
type Account struct {
	// Service is Resend, SendGrid, SMTP, or another value of MAIL_MAILER. It is
	// empty for a second account that isn't there.
	Service string
	// Key is the API key at Resend or SendGrid.
	Key string
	// Server is the mail server for SMTP.
	Server SMTPTransport
	// Sender is the address that emails come from. The second account has none,
	// because each store has its own for marketing.
	Sender string
	// Saved says that it was chosen in the admin.
	Saved bool
}

// environment has the accounts from the server's settings. They count until
// someone chooses others in the admin.
type environment struct{ main, second Account }

// Problem is something that staff have to correct.
type Problem struct{ Field, Message string }

func (p *Problem) Error() string { return p.Message }

// Main is the account for everything that isn't marketing, and for marketing too
// unless that has its own.
func Main(ctx context.Context) (Account, error) {
	return load(ctx, models.MainEmail, FromServer(ctx))
}

// ForMarketing is the account that is only for marketing.
func ForMarketing(ctx context.Context) (Account, error) {
	return load(ctx, models.MarketingEmail, laravel.ServicesOf[*environment](ctx).second)
}

// FromServer is the main account in the server's settings.
func FromServer(ctx context.Context) Account {
	return laravel.ServicesOf[*environment](ctx).main
}

func load(ctx context.Context, purpose string, otherwise Account) (Account, error) {
	row, err := model.Query[models.EmailAccount]().WhereEq("purpose", purpose).First(ctx)
	if db.IsNotFound(err) {
		return otherwise, nil
	}
	if err != nil {
		return Account{}, err
	}

	settings := row.Settings.Value
	port, _ := strconv.Atoi(settings["port"])

	return Account{
		Service: row.Service, Key: settings["key"],
		Server: SMTPTransport{
			Host: settings["host"], Port: cmp.Or(port, DefaultPort), Username: settings["username"], Password: settings["password"],
			Unencrypted: settings["unencrypted"] == "true",
		},
		Sender: row.Sender, Saved: true,
	}, nil
}

// SaveMain chooses the main account. An empty key or password keeps the one that
// is there already, because the form never shows it.
func SaveMain(ctx context.Context, a Account) error {
	current, err := Main(ctx)
	if err != nil {
		return err
	}

	if parsed, err := netmail.ParseAddress(a.Sender); err != nil || parsed.Address != a.Sender {
		return &Problem{"sender", "Enter an email address, such as orders@example.com."}
	}

	switch a.Service {
	case Resend, SendGrid:
		if a.Key, err = keyOf(a, current); err != nil {
			return err
		}
		a.Server = SMTPTransport{}
	case SMTP:
		a.Key = ""
		if a.Server, err = a.Server.complete(current); err != nil {
			return err
		}
	default:
		return &Problem{"service", "Choose what sends your email."}
	}

	return save(ctx, models.MainEmail, a)
}

// SaveMarketing chooses the account that is only for marketing. An empty service
// sends marketing with the main one.
func SaveMarketing(ctx context.Context, service, key string) error {
	if service == "" {
		if laravel.ServicesOf[*environment](ctx).second.Service == "" {
			return forget(ctx, models.MarketingEmail)
		}

		return save(ctx, models.MarketingEmail, Account{})
	}
	if service != Resend && service != SendGrid {
		return &Problem{"service", "Choose SendGrid or Resend."}
	}

	current, err := ForMarketing(ctx)
	if err != nil {
		return err
	}

	a := Account{Service: service, Key: key}
	if a.Key, err = keyOf(a, current); err != nil {
		return err
	}

	return save(ctx, models.MarketingEmail, a)
}

// UseServer goes back to the main account in the server's settings.
func UseServer(ctx context.Context) error { return forget(ctx, models.MainEmail) }

func forget(ctx context.Context, purpose string) error {
	_, err := model.Query[models.EmailAccount]().WhereEq("purpose", purpose).Delete(ctx)

	return err
}

func save(ctx context.Context, purpose string, a Account) error {
	settings := map[string]string{}
	switch a.Service {
	case Resend, SendGrid:
		settings["key"] = a.Key
	case SMTP:
		settings["host"], settings["port"] = a.Server.Host, strconv.Itoa(a.Server.Port)
		settings["username"], settings["password"] = a.Server.Username, a.Server.Password
		settings["unencrypted"] = strconv.FormatBool(a.Server.Unencrypted)
	}

	_, _, err := model.UpdateOrCreate[models.EmailAccount](ctx, db.Values{"purpose": purpose}, db.Values{
		"service": a.Service, "sender": a.Sender, "settings": crypt.NewEncrypted(settings),
	})

	return err
}

func keyOf(a, current Account) (string, error) {
	if key := strings.TrimSpace(a.Key); key != "" {
		return key, nil
	}
	if a.Service == current.Service && current.Key != "" {
		return current.Key, nil
	}

	return "", &Problem{"key", "Paste your API key."}
}

func (t SMTPTransport) complete(current Account) (SMTPTransport, error) {
	t.Host, t.Username = strings.TrimSpace(t.Host), strings.TrimSpace(t.Username)

	switch {
	case t.Host == "":
		return t, &Problem{"host", "Enter the name of your mail server."}
	case strings.ContainsAny(t.Host, "/ ") || strings.Count(t.Host, ":") == 1:
		return t, &Problem{"host", "Enter only the server's name, such as smtp.example.com. The port has a field of its own."}
	case t.Port < 1 || t.Port > 65535:
		return t, &Problem{"port", "Enter a port, such as 587."}
	case t.Username == "":
		t.Password = ""
	case t.Password == "":
		// A password only goes to the server that it was entered for...
		if old := current.Server; current.Service != SMTP || old.Host != t.Host || old.Username != t.Username || old.Password == "" {
			return t, &Problem{"password", "Enter the password for this server and username."}
		}
		t.Password = current.Server.Password
	}

	return t, nil
}

// Provider is the service that sends the emails, Resend or SendGrid, also when
// they reach it over SMTP. It is empty for any other.
func (a Account) Provider() string {
	switch host := strings.ToLower(a.Server.Host); {
	case a.Service == Resend, a.Service == SendGrid:
		return a.Service
	case a.Service == SMTP && strings.HasSuffix(host, ".sendgrid.net"):
		return SendGrid
	case a.Service == SMTP && strings.HasSuffix(host, ".resend.com"):
		return Resend
	}

	return ""
}

func (a Account) send(ctx context.Context, email *mail.Email, marketing bool) error {
	switch a.Service {
	case Resend:
		return (&resend.Transport{Key: a.Key}).Send(ctx, email)
	case SendGrid:
		return SendGridTransport{Key: a.Key, Marketing: marketing}.Send(ctx, email)
	case SMTP:
		return a.Server.Send(ctx, email)
	}

	return mail.Use(a.Service).SendEmail(ctx, email)
}

// sign puts the sender that was chosen in the admin on an email that has the one
// from the server's settings, which is what emails have when their store has no
// address of its own. The name is the store's, so that stays.
func (a Account) sign(ctx context.Context, email *mail.Email) (*mail.Email, error) {
	if !a.Saved || !strings.EqualFold(email.From.Email, ascii(FromServer(ctx).Sender)) {
		return email, nil
	}

	// Another store may have chosen that same address for itself, and keeps it.
	chosen, err := model.Query[models.Store]().WhereNe("id", models.FirstStore).WhereEq("name", email.From.Name).Pluck[string](ctx, "email")
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(chosen, func(address string) bool { return strings.EqualFold(ascii(address), email.From.Email) }) {
		return email, nil
	}

	signed := *email
	signed.From.Email = ascii(a.Sender)

	return &signed, nil
}

// ascii writes an address as the framework does before it sends an email.
func ascii(address string) string {
	local, domain, _ := strings.Cut(address, "@")
	if written, err := idna.Lookup.ToASCII(domain); err == nil {
		return local + "@" + written
	}

	return address
}

// Explain tells staff why a test email didn't go out.
func Explain(err error) string {
	if errors.Is(err, pause.Err) {
		return pause.Err.Error()
	}

	if rejected, ok := errors.AsType[*mail.RejectedError](err); ok {
		if rejected.Status == http.StatusUnauthorized {
			return rejected.Provider + " didn't accept the API key. Check that you copied all of it, and that it may send email."
		}
		err = rejected.Err
	}

	// What comes before the service's own name is about how Slate works inside.
	reason := err.Error()
	for _, service := range []string{Resend, SendGrid, SMTP} {
		if _, after, found := strings.Cut(reason, service+": "); found {
			reason = after
			break
		}
	}

	return "The email didn't go out: " + reason
}
