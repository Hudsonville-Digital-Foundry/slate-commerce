package assistants

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/webhooks"
)

// Problem is why an app can't connect, for whoever is trying to.
type Problem struct{ Message string }

func (p *Problem) Error() string { return p.Message }

// Client is an app that wants to connect.
type Client struct {
	ID           string
	Name         string
	RedirectURIs []string
}

// longestName keeps an app from filling the page that asks about it.
const longestName = 60

// Register remembers an app that introduces itself, and gives it an ID.
func Register(ctx context.Context, name string, redirectURIs []string) (Client, error) {
	if len(redirectURIs) == 0 || len(redirectURIs) > 20 || slices.ContainsFunc(redirectURIs, func(uri string) bool { return !returnable(uri) }) {
		return Client{}, &Problem{"Redirect addresses have to start with https://, or with http://localhost."}
	}

	client := Client{ID: secret("app_"), Name: tidyName(name, "An app"), RedirectURIs: redirectURIs}

	return client, model.Create(ctx, &models.AssistantClient{ClientID: client.ID, Name: client.Name, RedirectURIs: db.NewJSON(client.RedirectURIs)})
}

func tidyName(name, otherwise string) string {
	letters := []rune(strings.Join(strings.Fields(name), " "))

	return cmp.Or(strings.TrimSpace(string(letters[:min(len(letters), longestName)])), otherwise)
}

// returnable reports whether an app may ask for people to be sent back to an
// address: a website, or a program on their own computer.
func returnable(uri string) bool {
	to, err := url.Parse(uri)
	if err != nil || to.Hostname() == "" || to.User != nil || strings.Contains(uri, "#") || len(uri) > 2000 {
		return false
	}

	return to.Scheme == "https" || to.Scheme == "http" && local(to)
}

func local(to *url.URL) bool {
	return slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, to.Hostname())
}

// Local reports whether an address is on the computer of whoever opens it.
func Local(uri string) bool {
	to, err := url.Parse(uri)

	return err == nil && local(to)
}

// Accepts reports whether an address is one that the app named. Programs on
// someone's own computer pick another port each time.
func (c Client) Accepts(uri string) bool {
	if !returnable(uri) {
		return false
	}

	return slices.ContainsFunc(c.RedirectURIs, func(named string) bool {
		if named == uri {
			return true
		}

		a, err := url.Parse(named)
		b, _ := url.Parse(uri)

		return err == nil && a.Scheme == "http" && b.Scheme == "http" && local(a) && a.Hostname() == b.Hostname() &&
			a.EscapedPath() == b.EscapedPath() && a.RawQuery == b.RawQuery
	})
}

var errUnknown = &Problem{"Slate doesn't know this app. Remove the connection in the app, and add it again."}

// FindClient returns an app by its ID. Some register first, and others use the
// address of a page about themselves as their ID.
func FindClient(ctx context.Context, id string) (Client, error) {
	if strings.HasPrefix(id, "https://") {
		return read(ctx, id)
	}

	found, err := model.Query[models.AssistantClient]().WhereEq("client_id", id).First(ctx)
	if db.IsNotFound(err) {
		return Client{}, errUnknown
	}
	if err != nil {
		return Client{}, err
	}

	client := Client{ID: found.ClientID, Name: found.Name, RedirectURIs: found.RedirectURIs.V}

	return client, model.Update(ctx, &found, db.Values{"updated_at": date.Now(ctx)})
}

func stay(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

const largestDocument = 64 << 10

// read fetches the page that an app has about itself.
func read(ctx context.Context, id string) (Client, error) {
	unreadable := &Problem{"Slate couldn't read who this app is. Try again in a minute."}

	address, err := url.Parse(id)
	if err != nil || webhooks.CheckURL(id) != nil || strings.Trim(address.Path, "/") == "" || address.Fragment != "" {
		return Client{}, errUnknown
	}

	// A redirect could lead somewhere that the ID doesn't name...
	response, err := httpclient.Transport(webhooks.PublicOnly).Timeout(5*time.Second).CheckRedirect(stay).Accept("application/json").Stream(ctx, http.MethodGet, id)
	if err == nil {
		defer response.Body.Close()
	}
	if err != nil || response.StatusCode != http.StatusOK {
		slog.WarnContext(ctx, "the page about an AI assistant could not be read", "client", id, "error", err)

		return Client{}, unreadable
	}

	var document struct {
		ClientID     string   `json:"client_id"`
		Name         string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, largestDocument)).Decode(&document); err != nil {
		return Client{}, unreadable
	}
	if document.ClientID != id {
		return Client{}, errUnknown
	}

	return Client{ID: id, Name: tidyName(document.Name, address.Hostname()), RedirectURIs: document.RedirectURIs}, nil
}

// Return adds an answer to the address that an app wants people sent back to.
func Return(uri string, answer map[string]string) string {
	to, err := url.Parse(uri)
	if err != nil {
		return uri
	}

	query := to.Query()
	for key, value := range answer {
		if value != "" {
			query.Set(key, value)
		}
	}
	to.RawQuery = query.Encode()

	return to.String()
}
