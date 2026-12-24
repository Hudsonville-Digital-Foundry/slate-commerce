package ebay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

const (
	attempts  = 4
	scopeRoot = "https://api.ebay.com/oauth/api_scope"
)

var scopes = strings.Join([]string{
	scopeRoot + "/sell.inventory", scopeRoot + "/sell.account.readonly", scopeRoot + "/sell.fulfillment.readonly",
	scopeRoot + "/commerce.identity.readonly",
}, " ")

func (c *client) address(host string) string {
	if c.testing() {
		return "https://" + host + ".sandbox.ebay.com"
	}

	return "https://" + host + ".ebay.com"
}

// AuthorizeURL leaves out the address to return to, because eBay keeps that
// with the RuName.
func (c *client) AuthorizeURL(_, state string) string {
	return c.address("auth") + "/oauth2/authorize?" + url.Values{
		"response_type": {"code"}, "client_id": {c.account.Settings["client_id"]}, "redirect_uri": {c.account.Settings["redirect_name"]},
		"scope": {scopes}, "state": {state},
	}.Encode()
}

func (c *client) Authorize(ctx context.Context, code, _ string) error {
	return c.account.Renew(ctx, func(ctx context.Context, secrets map[string]string) error {
		return c.grant(ctx, secrets, "token", url.Values{
			"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {c.account.Settings["redirect_name"]},
		})
	})
}

func (c *client) grant(ctx context.Context, secrets map[string]string, name string, form url.Values) error {
	res, err := httpclient.BaseURL(c.address("api")).AcceptJSON().
		BasicAuth(c.account.Settings["client_id"], c.account.Settings["client_secret"]).Form(form).Post(ctx, "/identity/v1/oauth2/token")
	if err != nil {
		return fmt.Errorf("ebay: %w", err)
	}

	if res.Status >= 400 && res.Status < 500 && res.Status != http.StatusTooManyRequests {
		return connector.ErrSignIn
	}

	var granted struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(res.Body, &granted); err != nil || res.Failed() || granted.AccessToken == "" {
		return fmt.Errorf("eBay answered with status %d", res.Status)
	}

	secrets[name] = granted.AccessToken
	secrets[name+"_expires"] = strconv.FormatInt(date.Now(ctx).Unix()+granted.ExpiresIn, 10)

	if granted.RefreshToken != "" {
		secrets["refresh_token"] = granted.RefreshToken
	}

	return nil
}

// token returns the seller's token, or the app's own for what is public.
func (c *client) token(ctx context.Context, public bool, refused string) (string, error) {
	c.signing.Lock()
	defer c.signing.Unlock()

	name := "token"
	if public {
		name = "app_token"
	}

	usable := func(secrets map[string]string) bool {
		expires, _ := strconv.ParseInt(secrets[name+"_expires"], 10, 64)

		return secrets[name] != "" && secrets[name] != refused && date.Now(ctx).Unix() < expires-120
	}

	if usable(c.account.Secrets) {
		return c.account.Secrets[name], nil
	}

	err := c.account.Renew(ctx, func(ctx context.Context, secrets map[string]string) error {
		switch {
		case usable(secrets):
			return nil
		case public:
			return c.grant(ctx, secrets, name, url.Values{"grant_type": {"client_credentials"}, "scope": {scopeRoot}})
		case secrets["refresh_token"] == "":
			return connector.ErrSignIn
		}

		return c.grant(ctx, secrets, name, url.Values{
			"grant_type": {"refresh_token"}, "refresh_token": {secrets["refresh_token"]}, "scope": {scopes},
		})
	})

	return c.account.Secrets[name], err
}

type call struct {
	// host is api unless it says something else.
	host   string
	method string
	path   string
	query  url.Values
	body   any
	// public calls don't need a seller.
	public bool
}

type values = map[string]any

// refusal is an answer that isn't a success.
type refusal struct {
	status  int
	message string
}

func (r *refusal) Error() string { return r.message }

func (c *client) do(ctx context.Context, call call, result any) error {
	if call.host == "" {
		call.host = "api"
	}
	if call.method == "" {
		call.method = http.MethodGet
	}

	address := call.path
	if len(call.query) > 0 {
		address += "?" + call.query.Encode()
	}

	refused := ""

	for attempt := range attempts {
		token, err := c.token(ctx, call.public, refused)
		if err != nil {
			return err
		}

		market := c.marketplace()
		request := httpclient.BaseURL(c.address(call.host)).Token(token).AcceptJSON().Timeout(30*time.Second).
			Header("Content-Language", market.language).Header("Accept-Language", market.language).Header("X-EBAY-C-MARKETPLACE-ID", market.id)
		if call.body != nil {
			request = request.JSON(call.body)
		}

		res, err := request.Send(ctx, call.method, address)
		if err != nil {
			return fmt.Errorf("ebay: %w", err)
		}

		switch {
		case res.Status == http.StatusUnauthorized && refused == "":
			refused = token

			continue
		case res.Status == http.StatusUnauthorized:
			return connector.ErrSignIn
		case res.Status == http.StatusTooManyRequests || res.Status >= 500 && call.method != http.MethodPost:
			if attempt == attempts-1 {
				break
			}
			if err := connector.Wait(ctx, time.Duration(attempt+1)*time.Second); err != nil {
				return err
			}

			continue
		case res.Successful():
			if result == nil || len(res.Body) == 0 {
				return nil
			}
			if err := json.Unmarshal(res.Body, result); err != nil {
				return fmt.Errorf("ebay: %w", err)
			}

			return nil
		}

		return &refusal{res.Status, said(res.Body, res.Status)}
	}

	return errors.New("eBay is too busy, so this will be tried again later")
}

type notice struct {
	Message     string `json:"message"`
	LongMessage string `json:"longMessage"`
}

func (n notice) text() string {
	if n.LongMessage != "" {
		return n.LongMessage
	}

	return n.Message
}

func said(body []byte, status int) string {
	var answer struct {
		Errors    []notice `json:"errors"`
		Responses []struct {
			Errors []notice `json:"errors"`
		} `json:"responses"`
	}
	_ = json.Unmarshal(body, &answer)

	notices := answer.Errors
	for _, response := range answer.Responses {
		notices = append(notices, response.Errors...)
	}

	texts := []string{}
	for _, n := range notices {
		if text := strings.TrimSpace(n.text()); text != "" && !slices.Contains(texts, text) {
			texts = append(texts, text)
		}
	}

	if len(texts) == 0 {
		return fmt.Sprintf("eBay answered with status %d", status)
	}

	return "eBay says: " + strings.Join(texts, " ")
}

func missing(err error) bool {
	refused, ok := errors.AsType[*refusal](err)

	return ok && refused.status == http.StatusNotFound
}

// explain turns what a person can correct into a problem. Trouble at eBay's end
// stays an error, and is tried again.
func explain(err error) error {
	if refused, ok := errors.AsType[*refusal](err); ok && refused.status < 500 && refused.status != http.StatusTooManyRequests {
		return &connector.Problem{Message: refused.message}
	}

	return err
}

func isProblem(err error) bool {
	_, ok := errors.AsType[*connector.Problem](err)

	return ok
}
