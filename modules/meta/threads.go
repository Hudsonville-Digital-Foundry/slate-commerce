package meta

import (
	"context"
	"net/url"
	"unicode"
	"unicode/utf8"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/network"
)

const (
	threadsHost    = "https://graph.threads.com"
	threadsVersion = "/v1.0"
	threadsScope   = "threads_basic,threads_content_publish"
)

// Threads posts on Threads accounts.
type Threads struct{}

func NewThreads() Threads { return Threads{} }

func (Threads) Info() module.Info {
	return module.Info{ID: "threads", Name: "Threads", Description: "Posts on your Threads account.", Settings: app("Threads")}
}

func (t Threads) Register(app *module.Registrar) error {
	app.Network(t)

	return nil
}

func (Threads) Traits() network.Traits {
	return network.Traits{MaxText: 500, MaxImages: 20, Narrowest: 0.1, Widest: 10}
}

// Length counts emojis by their size in bytes, as Threads does.
func (Threads) Length(post network.Post) int {
	length := 0
	for _, r := range threadsText(post) {
		if r >= 0x1F000 || r == 0x200D || r == 0xFE0F || unicode.Is(unicode.So, r) {
			length += utf8.RuneLen(r)
		} else {
			length++
		}
	}

	return length
}

// threadsText has the link in it when there are images, because Threads only
// shows a link of its own below a text without them.
func threadsText(post network.Post) string {
	if len(post.Images) == 0 && post.Text != "" {
		return post.Text
	}

	return withLink(post.Text, post.Link)
}

func (Threads) Open(account *network.Account) network.Client {
	return &threads{account, graph{threadsHost, account.Secrets["token"]}}
}

type threads struct {
	account *network.Account

	graph
}

func (c *threads) AuthorizeURL(redirect, state string) string {
	return "https://threads.com/oauth/authorize?" + url.Values{
		"client_id": {c.account.Settings["app_id"]}, "redirect_uri": {redirect}, "response_type": {"code"}, "scope": {threadsScope}, "state": {state},
	}.Encode()
}

func (c *threads) Authorize(ctx context.Context, code, redirect string) ([]network.Grant, error) {
	short, err := graph{host: threadsHost}.post[token](ctx, "/oauth/access_token", url.Values{
		"client_id": {c.account.Settings["app_id"]}, "client_secret": {c.account.Settings["app_secret"]},
		"grant_type": {"authorization_code"}, "redirect_uri": {redirect}, "code": {code},
	})
	if err != nil {
		return nil, err
	}

	c.token = short.AccessToken

	return lasting(ctx, c.graph, "/access_token", "th_exchange_token", c.account.Settings["app_secret"], threadsProfile)
}

func threadsProfile(ctx context.Context, g graph) (network.Profile, error) {
	found, err := g.get[struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	}](ctx, threadsVersion+"/me", url.Values{"fields": {"id,username"}})

	return network.Profile{ID: found.ID, Name: "@" + found.Username}, err
}

func (c *threads) Check(ctx context.Context) (network.Profile, error) {
	return renew(ctx, c.account, c.graph, "th_refresh_token", threadsProfile)
}

func (c *threads) Publish(ctx context.Context, post network.Post) (string, error) {
	form := url.Values{"media_type": {"TEXT"}, "text": {threadsText(post)}}
	if len(post.Images) == 0 {
		form = with(form, "link_attachment", post.Link)
	}

	return containers{
		graph: c.graph, version: threadsVersion, account: c.account.Secrets["id"],
		create: "/threads", publish: "/threads_publish", status: "status", detail: "error_message",
	}.send(ctx, post, form, func(image network.Image) url.Values {
		return with(url.Values{"media_type": {"IMAGE"}, "image_url": {image.URL}}, "alt_text", image.Alt)
	})
}
