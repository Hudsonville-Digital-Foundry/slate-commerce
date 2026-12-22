package shopify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

const (
	apiVersion = "2026-10"
	// Shopify gives points back every second. Staying above this many leaves
	// some for the store's other apps...
	reserve  = 300
	attempts = 6
)

type vars map[string]any

var shopName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*\.myshopify\.com$`)

func (c *client) host() (string, error) {
	shop := strings.ToLower(strings.TrimRight(strings.TrimPrefix(c.account.Settings["shop"], "https://"), "/"))
	if !shopName.MatchString(shop) {
		return "", &connector.Problem{Message: "Enter the shop address that ends in .myshopify.com."}
	}

	return "https://" + shop, nil
}

// token returns an access token. Shopify's last a day, and one that was
// refused is replaced sooner.
func (c *client) token(ctx context.Context, host, refused string) (string, error) {
	settings := c.account.Settings
	if token := settings["access_token"]; token != "" {
		if refused != "" {
			return "", &connector.Problem{Message: "Shopify doesn't accept the access token anymore."}
		}

		return token, nil
	}

	if settings["client_id"] == "" || settings["client_secret"] == "" {
		return "", &connector.Problem{Message: "Enter the app's client ID and client secret."}
	}

	usable := func(secrets map[string]string) bool {
		expires, _ := strconv.ParseInt(secrets["token_expires"], 10, 64)

		return secrets["token"] != "" && secrets["token"] != refused && date.Now(ctx).Unix() < expires-300
	}

	if usable(c.account.Secrets) {
		return c.account.Secrets["token"], nil
	}

	err := c.account.Renew(ctx, func(ctx context.Context, secrets map[string]string) error {
		if usable(secrets) {
			return nil
		}

		res, err := httpclient.BaseURL(host).AcceptJSON().Form(url.Values{
			"grant_type": {"client_credentials"}, "client_id": {settings["client_id"]}, "client_secret": {settings["client_secret"]},
		}).Post(ctx, "/admin/oauth/access_token")
		if err != nil {
			return fmt.Errorf("shopify: %w", err)
		}

		if res.Status >= 400 && res.Status < 500 {
			return &connector.Problem{Message: "Shopify didn't accept the client ID and secret. Check that the app is installed in this store, and that both belong to the same organization."}
		}

		var granted struct {
			AccessToken string `json:"access_token"`
			ExpiresIn   int64  `json:"expires_in"`
		}
		if err := json.Unmarshal(res.Body, &granted); err != nil || res.Failed() || granted.AccessToken == "" {
			return fmt.Errorf("shopify: %s", http.StatusText(res.Status))
		}

		secrets["token"] = granted.AccessToken
		secrets["token_expires"] = strconv.FormatInt(date.Now(ctx).Unix()+granted.ExpiresIn, 10)

		return nil
	})

	return c.account.Secrets["token"], err
}

type answer struct {
	Data   json.RawMessage
	Errors []struct {
		Message    string
		Extensions struct{ Code string }
	}
	Extensions struct {
		Cost struct {
			RequestedQueryCost float64
			ThrottleStatus     struct {
				CurrentlyAvailable, RestoreRate float64
			}
		}
	}
}

func (c *client) query(ctx context.Context, query string, variables vars, result any) error {
	gaps, err := c.partly(ctx, query, variables, result)
	if err == nil && len(gaps) > 0 {
		return fmt.Errorf("Shopify: %s", gaps[0])
	}

	return err
}

// partly also accepts an answer that has gaps, and returns the reasons for
// them. Shopify leaves out what an app has no access to.
func (c *client) partly(ctx context.Context, query string, variables vars, result any) (gaps []string, err error) {
	host, err := c.host()
	if err != nil {
		return nil, err
	}

	refused := ""

	for attempt := range attempts {
		token, err := c.token(ctx, host, refused)
		if err != nil {
			return nil, err
		}

		res, err := httpclient.BaseURL(host).Header("X-Shopify-Access-Token", token).JSON(vars{"query": query, "variables": variables}).
			Post(ctx, "/admin/api/"+apiVersion+"/graphql.json")
		if err != nil {
			return nil, fmt.Errorf("shopify: %w", err)
		}

		switch {
		case res.Status == http.StatusUnauthorized && refused == "":
			refused = token

			continue
		case res.Status == http.StatusTooManyRequests:
			if err := connector.Wait(ctx, time.Duration(attempt+1)*time.Second); err != nil {
				return nil, err
			}

			continue
		case res.Status == http.StatusUnauthorized, res.Status == http.StatusForbidden:
			return nil, errors.New("Shopify refused access. Check that the app is still installed and has all of its scopes")
		case res.Status == http.StatusNotFound:
			return nil, errors.New("Shopify has no store at this address")
		case res.Failed():
			return nil, fmt.Errorf("Shopify answered with status %d", res.Status)
		}

		var a answer
		if err := json.Unmarshal(res.Body, &a); err != nil {
			return nil, fmt.Errorf("shopify: %w", err)
		}

		throttle := a.Extensions.Cost.ThrottleStatus
		rate := max(throttle.RestoreRate, 50)

		if len(a.Errors) > 0 && a.Errors[0].Extensions.Code == "THROTTLED" {
			missing := max(a.Extensions.Cost.RequestedQueryCost-throttle.CurrentlyAvailable, rate)
			if err := connector.Wait(ctx, time.Duration(missing/rate*float64(time.Second))); err != nil {
				return nil, err
			}

			continue
		}

		for _, e := range a.Errors {
			gaps = append(gaps, e.Message)
		}

		if len(a.Data) > 0 {
			if err := json.Unmarshal(a.Data, result); err != nil {
				return nil, fmt.Errorf("shopify: %w", err)
			}
		}

		if throttle.RestoreRate > 0 && throttle.CurrentlyAvailable < reserve {
			return gaps, connector.Wait(ctx, time.Duration((reserve-throttle.CurrentlyAvailable)/rate*float64(time.Second)))
		}

		return gaps, nil
	}

	return nil, errors.New("Shopify is too busy, so this will be tried again later")
}

type payload struct {
	UserErrors []userError
}

type userError struct {
	Code    string
	Message string
	Field   []string
}

func (p payload) problem() error {
	if len(p.UserErrors) == 0 {
		return nil
	}

	messages := make([]string, len(p.UserErrors))
	for i, e := range p.UserErrors {
		messages[i] = e.Message
	}

	return &connector.Problem{Message: strings.Join(messages, " ")}
}
