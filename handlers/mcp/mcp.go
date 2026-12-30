// Package mcp is where AI assistants reach the store, and where their apps sign in.
package mcp

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/assistants"
	"github.com/hudsonville-digital-foundry/slate-commerce/mcp"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// LargestMessage leaves room for a product with a lot of variants.
const LargestMessage = 4 << 20

// largestForm is plenty for what an app sends to sign in.
const largestForm = 64 << 10

// Someone's assistants share these, and one that works through a long list stays
// below them.
var (
	perMinute = rate.PerMinute(120)
	perHour   = rate.PerHour(2000)
	guesses   = rate.PerMinute(10)
)

// Store answers one message from an assistant.
func Store(server mcp.Server) web.Handler {
	return func(r *web.Request) *web.Response {
		if !mcp.Welcome(r.Header.Get("Origin"), r.Host) {
			return web.Abort(http.StatusForbidden)
		}

		visitor, response := visitorOf(r)
		if response != nil {
			return response
		}
		if _, err := rate.Attempt(r, "mcp:user:"+strconv.FormatInt(visitor.User.ID, 10), perMinute, perHour); err != nil {
			return web.Fail(err)
		}

		body, err := io.ReadAll(io.LimitReader(r.Body, LargestMessage+1))
		if err != nil {
			return web.Abort(http.StatusBadRequest)
		}
		if len(body) > LargestMessage {
			return web.Abort(http.StatusRequestEntityTooLarge)
		}

		return server.Answer(r, visitor, body).WithHeader("Cache-Control", "no-store")
	}
}

// visitorOf finds the assistant by its token, or says how to get one.
func visitorOf(r *web.Request) (*assistants.Visitor, *web.Response) {
	token := r.BearerToken()
	if token == "" {
		return nil, signIn(r, "")
	}

	key := "mcp:guesses:" + r.IP()
	if _, err := rate.Check(r, key, guesses); err != nil {
		return nil, web.Fail(err)
	}

	visitor, err := assistants.Find(r, token, Resource(r))
	if err != nil {
		return nil, web.Fail(err)
	}
	if visitor == nil {
		if err := rate.Hit(r, key, guesses); err != nil {
			return nil, web.Fail(err)
		}

		return nil, signIn(r, `error="invalid_token", `)
	}

	return visitor, nil
}

func signIn(r *web.Request, problem string) *web.Response {
	return web.JSON(map[string]string{"error": "invalid_token", "error_description": "Sign in to Slate first."}).
		WithStatus(http.StatusUnauthorized).
		WithHeader("WWW-Authenticate", "Bearer "+problem+`resource_metadata="`+r.Root()+`/.well-known/oauth-protected-resource/mcp", scope="`+assistants.ScopeRead+" "+assistants.ScopeWrite+`"`)
}

// Refuse answers apps that want to listen for messages. Slate only answers.
func Refuse(*web.Request) *web.Response {
	return web.Text("Send messages with POST.").WithStatus(http.StatusMethodNotAllowed).WithHeader("Allow", "POST")
}

// Resource is the address that assistants connect to.
func Resource(r *web.Request) string { return r.Root() + "/mcp" }

// ShowResource tells an app where to sign in.
func ShowResource(r *web.Request) *web.Response {
	return web.JSON(map[string]any{
		"resource":                 Resource(r),
		"resource_name":            store.First(r).Name,
		"authorization_servers":    []string{r.Root()},
		"scopes_supported":         []string{assistants.ScopeRead, assistants.ScopeWrite},
		"bearer_methods_supported": []string{"header"},
	})
}

// ShowServer tells an app how to sign in.
func ShowServer(r *web.Request) *web.Response {
	root := r.Root()

	return web.JSON(map[string]any{
		"issuer":                                         root,
		"authorization_endpoint":                         root + "/admin/assistants/authorize",
		"token_endpoint":                                 root + "/mcp/token",
		"registration_endpoint":                          root + "/mcp/register",
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"scopes_supported":                               []string{assistants.ScopeRead, assistants.ScopeWrite},
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
	})
}

func refuse(code, description string) *web.Response {
	return web.JSON(map[string]string{"error": code, "error_description": description}).
		WithStatus(http.StatusBadRequest).WithHeader("Cache-Control", "no-store")
}

// StoreClient lets an app introduce itself.
func StoreClient(r *web.Request) *web.Response {
	var app struct {
		Name         string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, largestForm)).Decode(&app); err != nil {
		return refuse("invalid_client_metadata", "Send JSON with the redirect_uris of the app.")
	}

	client, err := assistants.Register(r, app.Name, app.RedirectURIs)
	if problem, ok := errors.AsType[*assistants.Problem](err); ok {
		return refuse("invalid_redirect_uri", problem.Message)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"client_id": client.ID, "client_id_issued_at": date.Now(r).Unix(), "client_name": client.Name, "redirect_uris": client.RedirectURIs,
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}, "token_endpoint_auth_method": "none",
	}).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

// StoreToken gives an app a token for a code, or a new one for its refresh token.
func StoreToken(r *web.Request) *web.Response {
	body, err := io.ReadAll(io.LimitReader(r.Body, largestForm))
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	form, err := url.ParseQuery(string(body))
	if err != nil {
		return refuse("invalid_request", "Send a form.")
	}

	var grant assistants.Grant
	switch form.Get("grant_type") {
	case "authorization_code":
		grant, err = assistants.Trade(r, form.Get("code"), form.Get("client_id"), form.Get("redirect_uri"), form.Get("code_verifier"), form.Get("resource"))
	case "refresh_token":
		grant, err = assistants.Refresh(r, form.Get("refresh_token"), form.Get("client_id"))
	default:
		return refuse("unsupported_grant_type", "Slate takes authorization_code and refresh_token.")
	}
	if errors.Is(err, assistants.ErrGrant) {
		return refuse("invalid_grant", "This code or token doesn't work anymore. Connect again.")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"access_token": grant.Token, "refresh_token": grant.Refresh, "token_type": "Bearer",
		"expires_in": int(assistants.TokenLasts / time.Second), "scope": strings.Join(assistants.Scopes(grant.CanChange), " "),
	}).WithHeader("Cache-Control", "no-store")
}
