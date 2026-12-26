package etsy

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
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
	apiAddress = "https://api.etsy.com/v3"
	attempts   = 4
	// patience is how long to wait when Etsy asks to slow down. When the day's
	// requests are used up it can ask for hours, and then the engine comes back
	// later.
	patience = 10 * time.Second
	scopes   = "listings_r listings_w shops_r transactions_r"
)

func (c *client) AuthorizeURL(redirect, state string) string {
	challenge := sha256.Sum256([]byte(c.account.Secrets[connector.SignInVerifier]))

	return "https://www.etsy.com/oauth/connect?" + url.Values{
		"response_type": {"code"}, "client_id": {c.keystring()}, "redirect_uri": {redirect}, "scope": {scopes}, "state": {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"},
	}.Encode()
}

func (c *client) keystring() string { return strings.TrimSpace(c.account.Settings["client_id"]) }

func (c *client) Authorize(ctx context.Context, code, redirect string) error {
	return c.account.Renew(ctx, func(ctx context.Context, secrets map[string]string) error {
		delete(secrets, shopSecret)

		return c.grant(ctx, secrets, url.Values{
			"grant_type": {"authorization_code"}, "client_id": {c.keystring()}, "redirect_uri": {redirect},
			"code": {code}, "code_verifier": {secrets[connector.SignInVerifier]},
		})
	})
}

func (c *client) grant(ctx context.Context, secrets map[string]string, form url.Values) error {
	res, err := httpclient.BaseURL(apiAddress).AcceptJSON().Timeout(30*time.Second).Form(form).Post(ctx, "/public/oauth/token")
	if err != nil {
		return fmt.Errorf("etsy: %w", err)
	}

	if res.Status >= 400 && res.Status < 500 && res.Status != http.StatusTooManyRequests {
		if form.Get("grant_type") == "authorization_code" {
			return &connector.Problem{Message: said(res.Body, res.Status)}
		}

		return connector.ErrSignIn
	}

	var granted struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(res.Body, &granted); err != nil || res.Failed() || granted.AccessToken == "" {
		return fmt.Errorf("Etsy answered with status %d", res.Status)
	}

	secrets["token"] = granted.AccessToken
	secrets["token_expires"] = strconv.FormatInt(date.Now(ctx).Unix()+granted.ExpiresIn, 10)

	if granted.RefreshToken != "" {
		secrets["refresh_token"] = granted.RefreshToken
	}

	return nil
}

func (c *client) token(ctx context.Context, refused string) (string, error) {
	c.signing.Lock()
	defer c.signing.Unlock()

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

		return c.grant(ctx, secrets, url.Values{
			"grant_type": {"refresh_token"}, "client_id": {c.keystring()}, "refresh_token": {secrets["refresh_token"]},
		})
	})

	return c.account.Secrets["token"], err
}

type call struct {
	method string
	path   string
	query  url.Values
	// Etsy takes some things as a form and others as JSON.
	form url.Values
	body any
	// picture is a JPEG to upload.
	picture []byte
}

type values = map[string]any

// refusal is an answer that isn't a success.
type refusal struct {
	status  int
	message string
}

func (r *refusal) Error() string { return r.message }

func (c *client) do(ctx context.Context, call call, result any) error {
	call.method = cmp.Or(call.method, http.MethodGet)

	address := "/application" + call.path
	if len(call.query) > 0 {
		address += "?" + call.query.Encode()
	}

	refused := ""

	for attempt := range attempts {
		token, err := c.token(ctx, refused)
		if err != nil {
			return err
		}

		request := httpclient.BaseURL(apiAddress).Token(token).AcceptJSON().Timeout(time.Minute).
			Header("x-api-key", c.keystring()+":"+strings.TrimSpace(c.account.Settings["client_secret"]))
		switch {
		case call.picture != nil:
			request = request.Attach("image", httpclient.AttachData(call.picture, "picture.jpg"))
		case call.form != nil:
			request = request.Form(call.form)
		case call.body != nil:
			request = request.JSON(call.body)
		}

		res, err := request.Send(ctx, call.method, address)
		if err != nil {
			return fmt.Errorf("etsy: %w", err)
		}

		switch {
		case res.Status == http.StatusUnauthorized && refused == "":
			refused = token

			continue
		case res.Status == http.StatusUnauthorized:
			return connector.ErrSignIn
		case res.Status == http.StatusTooManyRequests || res.Status >= 500 && call.method != http.MethodPost:
			pause := time.Duration(attempt+1) * time.Second
			if seconds, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil {
				pause = max(pause, time.Duration(seconds)*time.Second)
			}

			if attempt == attempts-1 || pause > patience {
				return errors.New("Etsy is too busy, so this will be tried again later")
			}
			if err := connector.Wait(ctx, pause); err != nil {
				return err
			}

			continue
		case res.Successful():
			if result == nil || len(res.Body) == 0 {
				return nil
			}
			if err := json.Unmarshal(res.Body, result); err != nil {
				return fmt.Errorf("etsy: %w", err)
			}

			return nil
		}

		return &refusal{res.Status, said(res.Body, res.Status)}
	}

	return errors.New("Etsy is too busy, so this will be tried again later")
}

func said(body []byte, status int) string {
	var answer struct {
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.Unmarshal(body, &answer)

	if text := strings.TrimSpace(cmp.Or(answer.Description, answer.Error)); text != "" {
		return "Etsy says: " + text
	}

	return fmt.Sprintf("Etsy answered with status %d", status)
}

func missing(err error) bool {
	refused, ok := errors.AsType[*refusal](err)

	return ok && refused.status == http.StatusNotFound
}

// explain turns what a person can correct into a problem. Trouble at Etsy's end
// stays an error, and is tried again.
func explain(err error) error {
	if refused, ok := errors.AsType[*refusal](err); ok && refused.status < 500 {
		return &connector.Problem{Message: refused.message}
	}

	return err
}

func isProblem(err error) bool {
	_, ok := errors.AsType[*connector.Problem](explain(err))

	return ok
}
