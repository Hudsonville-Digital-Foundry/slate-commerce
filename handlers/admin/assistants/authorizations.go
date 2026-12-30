package assistants

import (
	"errors"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/assistants"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/mcp"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Ask is what an app asks for, in the words of OAuth.
type Ask struct {
	ResponseType  string `json:"response_type"`
	ClientID      string `json:"client_id"`
	RedirectURI   string `json:"redirect_uri"`
	State         string `json:"state"`
	Scope         string `json:"scope"`
	Resource      string `json:"resource"`
	Challenge     string `json:"code_challenge"`
	ChallengeKind string `json:"code_challenge_method"`
}

// back is the address that sends someone to the app again with an answer.
func (a Ask) back(r *web.Request, answer map[string]string) string {
	answer["state"], answer["iss"] = a.State, r.Root()

	return assistants.Return(a.RedirectURI, answer)
}

// mayChange reports whether an app wants more than to look things up. One that doesn't
// say gets to ask.
func (a Ask) mayChange() bool {
	return a.Scope == "" || slices.Contains(strings.Fields(a.Scope), assistants.ScopeWrite)
}

// check returns the app that asks. A wrong answer goes to the person and not to the
// app while it isn't sure that the address is the app's own.
func (a Ask) check(r *web.Request) (client assistants.Client, wrong *web.Response) {
	client, err := assistants.FindClient(r, a.ClientID)
	if problem, ok := errors.AsType[*assistants.Problem](err); ok {
		return client, sorry(problem.Message)
	}
	if err != nil {
		return client, web.Fail(err)
	}
	if !client.Accepts(a.RedirectURI) {
		return client, sorry("This app wants you sent to an address that isn't its own, so Slate stopped here. Only connect apps you know.")
	}

	refuse := func(code, description string) *web.Response {
		return inertia.Location(a.back(r, map[string]string{"error": code, "error_description": description}))
	}
	switch {
	case a.ResponseType != "code":
		return client, refuse("unsupported_response_type", "Ask for a code.")
	case len(a.Challenge) != 43 || a.ChallengeKind != "S256":
		return client, refuse("invalid_request", "Send a code_challenge with S256.")
	case a.Resource != "" && a.Resource != mcp.Resource(r):
		return client, refuse("invalid_target", "This store's assistants connect to "+mcp.Resource(r)+".")
	}

	return client, nil
}

func sorry(problem string) *web.Response {
	return inertia.Render("ConnectAssistant", inertia.Props{"problem": problem})
}

// CreateAuthorization asks someone whether an app may work in the store for them.
func CreateAuthorization(r *web.Request) *web.Response {
	asked, err := r.Query[Ask]()
	if err != nil {
		return web.Fail(err)
	}

	client, wrong := asked.check(r)
	if wrong != nil {
		return wrong
	}

	// An address on the person's own computer says nothing about who the app is.
	host := ""
	if to, err := url.Parse(asked.RedirectURI); err == nil && !assistants.Local(asked.RedirectURI) {
		host = to.Hostname()
	}
	return inertia.Render("ConnectAssistant", inertia.Props{
		"problem": "", "ask": asked, "app": client.Name, "host": host,
		"may_change": asked.mayChange(),
	})
}

type decision struct {
	Ask
	Allow     bool `json:"allow"`
	CanChange bool `json:"can_change"`
}

// StoreAuthorization sends someone back to the app with their answer.
func StoreAuthorization(r *web.Request) *web.Response {
	d, err := r.Bind[decision]()
	if err != nil {
		return web.Fail(err)
	}

	client, wrong := d.check(r)
	if wrong != nil {
		return wrong
	}
	if !d.Allow {
		return inertia.Location(d.back(r, map[string]string{"error": "access_denied"}))
	}

	code, err := assistants.Allow(r, models.AssistantCode{
		UserID: models.CurrentUser(r).ID, ClientID: client.ID, Name: client.Name, RedirectURI: d.RedirectURI,
		Challenge: d.Challenge, Resource: mcp.Resource(r), CanChange: d.CanChange && d.mayChange(),
	})
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Location(d.back(r, map[string]string{"code": code}))
}
