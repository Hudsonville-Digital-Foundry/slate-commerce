package lightspeed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

const (
	apiHost  = "https://api.lightspeedapp.com"
	authHost = "https://cloud.lightspeedapp.com"
	scope    = "employee:all"

	readCost  = 1
	writeCost = 10
	attempts  = 5
)

// list reads what Lightspeed sends as a list, as a single object when there is
// only one, or as an empty string when there is none.
type list[T any] []T

func (l *list[T]) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)

	switch {
	case bytes.HasPrefix(data, []byte("[")):
		return json.Unmarshal(data, (*[]T)(l))
	case bytes.HasPrefix(data, []byte("{")):
		var one T
		if err := json.Unmarshal(data, &one); err != nil {
			return err
		}

		*l = []T{one}
	}

	return nil
}

// flag, decimal and number arrive as text or as themselves.
type flag bool

func (f *flag) UnmarshalJSON(data []byte) error {
	*f = strings.Trim(string(data), `"`) == "true"

	return nil
}

type decimal string

func (d *decimal) UnmarshalJSON(data []byte) error {
	*d = decimal(strings.Trim(string(data), `"`))

	return nil
}

type number int64

func (n *number) UnmarshalJSON(data []byte) error {
	value, err := strconv.ParseFloat(strings.Trim(string(data), `"`), 64)
	if err != nil {
		value = 0
	}

	*n = number(value)

	return nil
}

func (c *client) AuthorizeURL(_, state string) string {
	return authHost + "/auth/oauth/authorize?" + url.Values{
		"response_type": {"code"}, "client_id": {c.account.Settings["client_id"]}, "scope": {scope}, "state": {state},
	}.Encode()
}

// Authorize leaves out the address to return to, as AuthorizeURL does.
// Lightspeed keeps it with the API client, and refuses a code when only one of
// the two requests names it.
func (c *client) Authorize(ctx context.Context, code, _ string) error {
	return c.account.Renew(ctx, func(ctx context.Context, secrets map[string]string) error {
		return c.grant(ctx, secrets, url.Values{"grant_type": {"authorization_code"}, "code": {code}})
	})
}

func (c *client) grant(ctx context.Context, secrets map[string]string, form url.Values) error {
	form.Set("client_id", c.account.Settings["client_id"])
	form.Set("client_secret", c.account.Settings["client_secret"])

	res, err := httpclient.BaseURL(authHost).AcceptJSON().Form(form).Post(ctx, "/auth/oauth/token")
	if err != nil {
		return fmt.Errorf("lightspeed: %w", err)
	}

	if res.Status >= 400 && res.Status < 500 && res.Status != http.StatusTooManyRequests {
		return refusal(res, form.Has("refresh_token"))
	}

	var granted struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(res.Body, &granted); err != nil || res.Failed() || granted.AccessToken == "" {
		return fmt.Errorf("Lightspeed answered with status %d", res.Status)
	}

	secrets["token"] = granted.AccessToken
	secrets["token_expires"] = strconv.FormatInt(date.Now(ctx).Unix()+granted.ExpiresIn, 10)

	// Each refresh token works once, and the answer has the next one...
	if granted.RefreshToken != "" {
		secrets["refresh_token"] = granted.RefreshToken
	}

	return nil
}

// refusal says why Lightspeed gave no token.
func refusal(res *httpclient.Response, refreshing bool) error {
	var said struct {
		Error       string `json:"error"`
		Description string `json:"error_description"`
		Hint        string `json:"hint"`
	}
	_ = json.Unmarshal(res.Body, &said)

	switch {
	case said.Error == "invalid_client":
		return errors.New("Lightspeed didn't accept the client ID and secret. Enter them again")
	case refreshing:
		return connector.ErrSignIn
	case said.Error == "invalid_grant":
		return errors.New("Lightspeed didn't accept the sign-in code, which only works once and for a minute. Sign in again")
	}

	if reason := strings.TrimSpace(said.Description + " " + said.Hint); reason != "" {
		return fmt.Errorf("Lightspeed refused the sign-in: %s", reason)
	}

	return fmt.Errorf("Lightspeed refused the sign-in with status %d", res.Status)
}

func (c *client) token(ctx context.Context, refused string) (string, error) {
	usable := func(secrets map[string]string) bool {
		expires, _ := strconv.ParseInt(secrets["token_expires"], 10, 64)

		return secrets["token"] != "" && secrets["token"] != refused && date.Now(ctx).Unix() < expires-120
	}

	if usable(c.account.Secrets) {
		return c.account.Secrets["token"], nil
	}

	err := c.account.Renew(ctx, func(ctx context.Context, secrets map[string]string) error {
		switch {
		case usable(secrets):
			return nil
		case secrets["refresh_token"] == "":
			return connector.ErrSignIn
		}

		return c.grant(ctx, secrets, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {secrets["refresh_token"]}})
	})

	return c.account.Secrets["token"], err
}

// budget follows Lightspeed's leaky bucket: every request adds to it, it
// drips, and a request that would make it overflow is refused.
type budget struct {
	used, size, drip float64
	at               time.Time
}

func (b *budget) wait(ctx context.Context, cost float64) error {
	if b.size == 0 {
		return nil
	}

	used := max(0, b.used-b.drip*time.Since(b.at).Seconds())
	if over := used + cost - b.size + 1; over > 0 {
		return connector.Wait(ctx, time.Duration(over/b.drip*float64(time.Second)))
	}

	return nil
}

func (b *budget) note(header http.Header) {
	used, size, ok := strings.Cut(header.Get("X-LS-API-Bucket-Level"), "/")
	if !ok {
		return
	}

	b.used, _ = strconv.ParseFloat(used, 64)
	b.size, _ = strconv.ParseFloat(size, 64)
	b.drip, _ = strconv.ParseFloat(header.Get("X-LS-API-Drip-Rate"), 64)
	b.drip, b.at = max(b.drip, 0.5), time.Now()
}

func (c *client) get(ctx context.Context, address string, query url.Values, result any) error {
	if len(query) > 0 {
		address += "?" + query.Encode()
	}

	return c.request(ctx, http.MethodGet, address, nil, result)
}

func (c *client) request(ctx context.Context, method, address string, body, result any) error {
	cost, refused := float64(readCost), ""
	if method != http.MethodGet {
		cost = writeCost
	}

	for attempt := range attempts {
		token, err := c.token(ctx, refused)
		if err != nil {
			return err
		}

		if err := c.budget.wait(ctx, cost); err != nil {
			return err
		}

		request := httpclient.BaseURL(apiHost).Token(token).AcceptJSON()
		if body != nil {
			request = request.JSON(body)
		}

		res, err := request.Send(ctx, method, address)
		if err != nil {
			return fmt.Errorf("lightspeed: %w", err)
		}

		c.budget.note(res.Header)

		switch {
		case res.Status == http.StatusUnauthorized && refused == "":
			refused = token

			continue
		case res.Status == http.StatusUnauthorized:
			return connector.ErrSignIn
		case res.Status == http.StatusTooManyRequests:
			if err := connector.Wait(ctx, time.Duration(attempt+1)*3*time.Second); err != nil {
				return err
			}

			continue
		case res.Failed():
			return failure(res)
		}

		if err := json.Unmarshal(res.Body, result); err != nil {
			return fmt.Errorf("lightspeed: %w", err)
		}

		return nil
	}

	return errors.New("Lightspeed is too busy, so this will be tried again later")
}

func failure(res *httpclient.Response) error {
	var said struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(res.Body, &said)

	switch {
	case res.Status == http.StatusNotFound:
		return &connector.Problem{Message: "Lightspeed doesn't have this item anymore."}
	case res.Status == http.StatusForbidden:
		return errors.New("Lightspeed refused access. The employee who connected the account may lack a permission")
	case res.Status < 500 && said.Message != "":
		return &connector.Problem{Message: said.Message}
	default:
		return fmt.Errorf("Lightspeed answered with status %d", res.Status)
	}
}

// resource returns the address of a resource in the account.
func (c *client) resource(ctx context.Context, name string) (string, error) {
	id := c.account.Secrets["account_id"]

	if id == "" {
		found, err := c.find(ctx)
		if err != nil {
			return "", err
		}
		id = found.ID

		err = c.account.Renew(ctx, func(_ context.Context, secrets map[string]string) error {
			secrets["account_id"] = id

			return nil
		})
		if err != nil {
			return "", err
		}
	}

	return "/API/V3/Account/" + url.PathEscape(id) + "/" + name + ".json", nil
}

// pages passes on every record of a resource that a query finds.
func pages[T any](ctx context.Context, c *client, name string, query url.Values, yield func([]T) error) error {
	address, err := c.resource(ctx, name)
	if err != nil {
		return err
	}

	query.Set("limit", "100")
	address += "?" + query.Encode()

	for address != "" {
		var page map[string]json.RawMessage
		if err := c.get(ctx, address, nil, &page); err != nil {
			return err
		}

		var records list[T]
		if found, ok := page[name]; ok {
			if err := json.Unmarshal(found, &records); err != nil {
				return fmt.Errorf("lightspeed: %w", err)
			}
		}

		if err := yield(records); err != nil {
			return err
		}

		var attributes struct {
			Next string `json:"next"`
		}
		if found, ok := page["@attributes"]; ok {
			if err := json.Unmarshal(found, &attributes); err != nil {
				return fmt.Errorf("lightspeed: %w", err)
			}
		}

		if attributes.Next == address {
			break
		}

		// The token must not go anywhere else...
		if address = attributes.Next; address != "" && !strings.HasPrefix(address, apiHost+"/") {
			return errors.New("Lightspeed sent an address that isn't its own")
		}
	}

	return nil
}
