package meta

import (
	"context"
	"encoding/json"
	"net/url"
	"unicode/utf8"

	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/network"
)

const (
	instagramHost  = "https://graph.instagram.com"
	instagramScope = "instagram_business_basic,instagram_business_content_publish"
)

// Instagram posts on professional accounts. Others can't be posted to by apps.
type Instagram struct{}

func NewInstagram() Instagram { return Instagram{} }

func (Instagram) Info() module.Info {
	return module.Info{
		ID: "instagram", Name: "Instagram", Description: "Posts images on your Instagram business or creator account.", Settings: app("Instagram"),
	}
}

func (i Instagram) Register(app *module.Registrar) error {
	app.Network(i)

	return nil
}

func (Instagram) Traits() network.Traits {
	return network.Traits{MaxText: 2200, MaxImages: 10, NeedsImage: true, IgnoresLinks: true, Narrowest: 0.8, Widest: 1.91}
}

func (Instagram) Length(post network.Post) int { return utf8.RuneCountInString(post.Text) }

func (Instagram) Open(account *network.Account) network.Client {
	return &instagram{account, graph{instagramHost, account.Secrets["token"]}}
}

type instagram struct {
	account *network.Account

	graph
}

func (c *instagram) AuthorizeURL(redirect, state string) string {
	return "https://www.instagram.com/oauth/authorize?" + url.Values{
		"client_id": {c.account.Settings["app_id"]}, "redirect_uri": {redirect}, "response_type": {"code"}, "scope": {instagramScope}, "state": {state},
	}.Encode()
}

func (c *instagram) Authorize(ctx context.Context, code, redirect string) ([]network.Grant, error) {
	short, err := answer[one[token]](httpclient.RedactURL().Form(url.Values{
		"client_id": {c.account.Settings["app_id"]}, "client_secret": {c.account.Settings["app_secret"]},
		"grant_type": {"authorization_code"}, "redirect_uri": {redirect}, "code": {code},
	}).Post(ctx, "https://api.instagram.com/oauth/access_token"))
	if err != nil {
		return nil, err
	}

	c.token = short.value.AccessToken

	return lasting(ctx, c.graph, "/access_token", "ig_exchange_token", c.account.Settings["app_secret"], instagramProfile)
}

// lasting trades a token for one that lasts 60 days, and finds out whose it is.
func lasting(ctx context.Context, g graph, path, kind, secret string, whose func(context.Context, graph) (network.Profile, error)) ([]network.Grant, error) {
	long, err := g.get[token](ctx, path, with(url.Values{"grant_type": {kind}}, "client_secret", secret))
	if err != nil {
		return nil, err
	}

	g.token = long.AccessToken

	profile, err := whose(ctx, g)

	return []network.Grant{{Profile: profile, Secrets: map[string]string{"id": profile.ID, "token": g.token}}}, err
}

func instagramProfile(ctx context.Context, g graph) (network.Profile, error) {
	found, err := g.get[one[struct {
		ID       json.Number `json:"user_id"`
		Username string      `json:"username"`
	}]](ctx, version+"/me", url.Values{"fields": {"user_id,username"}})

	return network.Profile{ID: found.value.ID.String(), Name: "@" + found.value.Username}, err
}

func (c *instagram) Check(ctx context.Context) (network.Profile, error) {
	return renew(ctx, c.account, c.graph, "ig_refresh_token", instagramProfile)
}

// renew makes a token last another 60 days.
func renew(ctx context.Context, account *network.Account, g graph, kind string, whose func(context.Context, graph) (network.Profile, error)) (network.Profile, error) {
	grants, err := lasting(ctx, g, "/refresh_access_token", kind, "", whose)
	if err != nil {
		return network.Profile{}, err
	}

	return grants[0].Profile, account.Renew(ctx, grants[0].Secrets)
}

func (c *instagram) Publish(ctx context.Context, post network.Post) (string, error) {
	return containers{
		graph: c.graph, version: version, account: c.account.Secrets["id"], create: "/media", publish: "/media_publish", status: "status_code", detail: "status",
	}.send(ctx, post, url.Values{"caption": {post.Text}}, func(image network.Image) url.Values {
		return with(url.Values{"image_url": {image.URL}}, "alt_text", image.Alt)
	})
}
