package meta

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/network"
)

const (
	facebookHost  = "https://graph.facebook.com"
	facebookScope = "pages_show_list,pages_manage_posts,pages_read_engagement,business_management"
)

// Facebook posts on pages. Facebook lets no app post on a personal profile.
type Facebook struct{}

func NewFacebook() Facebook { return Facebook{} }

func (Facebook) Info() module.Info {
	return module.Info{
		ID: "facebook", Name: "Facebook", Description: "Posts on your Facebook pages.",
		Settings: append(app("Facebook"), module.Setting{
			Key: "config_id", Label: "Login configuration ID", Kind: module.Text,
			Help: "Only if your app uses Facebook Login for Business. Leave it empty otherwise.",
		}),
	}
}

func (f Facebook) Register(app *module.Registrar) error {
	app.Network(f)

	return nil
}

func (Facebook) Traits() network.Traits { return network.Traits{MaxText: 63_206, MaxImages: 10} }

func (Facebook) Length(post network.Post) int { return utf8.RuneCountInString(message(post)) }

// message has the link in it when there are images, because Facebook only shows
// one of the two below a text.
func message(post network.Post) string {
	if len(post.Images) == 0 {
		return post.Text
	}

	return withLink(post.Text, post.Link)
}

func (Facebook) Open(account *network.Account) network.Client {
	return &page{account, graph{facebookHost, account.Secrets["token"]}}
}

type page struct {
	account *network.Account

	graph
}

func (p *page) AuthorizeURL(redirect, state string) string {
	query := url.Values{"client_id": {p.account.Settings["app_id"]}, "redirect_uri": {redirect}, "state": {state}, "response_type": {"code"}}

	if config := p.account.Settings["config_id"]; config != "" {
		query.Set("config_id", config)
	} else {
		query.Set("scope", facebookScope)
	}

	return "https://www.facebook.com" + version + "/dialog/oauth?" + query.Encode()
}

func (p *page) Authorize(ctx context.Context, code, redirect string) ([]network.Grant, error) {
	secrets := url.Values{"client_id": {p.account.Settings["app_id"]}, "client_secret": {p.account.Settings["app_secret"]}}
	person := graph{host: facebookHost}

	short, err := person.post[token](ctx, version+"/oauth/access_token", with(with(clone(secrets), "code", code), "redirect_uri", redirect))
	if err != nil {
		return nil, err
	}

	// The tokens of pages only last when they come from one that does...
	long, err := person.post[token](ctx, version+"/oauth/access_token",
		with(with(clone(secrets), "grant_type", "fb_exchange_token"), "fb_exchange_token", short.AccessToken))
	if err != nil {
		return nil, err
	}

	person.token = long.AccessToken

	found, err := person.get[struct {
		Data []struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}](ctx, version+"/me/accounts", url.Values{"fields": {"id,name,access_token"}, "limit": {"100"}})

	grants := []network.Grant{}
	for _, each := range found.Data {
		if each.AccessToken != "" {
			grants = append(grants, network.Grant{
				Profile: network.Profile{ID: each.ID, Name: each.Name}, Secrets: map[string]string{"id": each.ID, "token": each.AccessToken},
			})
		}
	}

	return grants, err
}

func clone(values url.Values) url.Values {
	copied := url.Values{}
	for key, value := range values {
		copied[key] = value
	}

	return copied
}

func (p *page) path(rest string) string {
	return version + "/" + url.PathEscape(p.account.Secrets["id"]) + rest
}

// Check only looks, because the token of a page doesn't expire.
func (p *page) Check(ctx context.Context) (network.Profile, error) {
	found, err := p.get[struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}](ctx, p.path(""), url.Values{"fields": {"id,name"}})

	return network.Profile{ID: found.ID, Name: found.Name}, err
}

const sentKey = "sent"

type pagePost struct {
	ID        string `json:"id"`
	Message   string `json:"message"`
	Permalink string `json:"permalink_url"`
}

func (p *page) Publish(ctx context.Context, post network.Post) (string, error) {
	if sent := post.Progress.Get(sentKey); sent != "" {
		// An earlier try may have worked, even though its answer never came...
		if address, found, err := p.find(ctx, post, sent); err != nil || found {
			return address, err
		}
	}

	form := url.Values{"message": {message(post)}}
	if len(post.Images) == 0 {
		form = with(form, "link", post.Link)
	}

	for i, image := range post.Images {
		id, err := p.upload(ctx, post, i, image)
		if err != nil {
			return "", err
		}

		attached, err := json.Marshal(map[string]string{"media_fbid": id})
		if err != nil {
			return "", err
		}
		form.Set("attached_media["+strconv.Itoa(i)+"]", string(attached))
	}

	if err := post.Progress.Set(ctx, sentKey, strconv.FormatInt(date.Now(ctx).Unix(), 10)); err != nil {
		return "", err
	}

	made, err := p.post[pagePost](ctx, p.path("/feed"), form)
	if _, refused := errors.AsType[*network.Refused](err); refused {
		// Uploads don't last, so another try starts all over...
		clear(post.Progress.Values)

		return "", cmp.Or(post.Progress.Set(ctx, sentKey, ""), err)
	}
	if err != nil {
		return "", err
	}

	found, err := p.get[pagePost](ctx, version+"/"+url.PathEscape(made.ID), url.Values{"fields": {"permalink_url"}})
	if err != nil {
		return "https://www.facebook.com/" + made.ID, nil
	}

	return found.Permalink, nil
}

func (p *page) upload(ctx context.Context, post network.Post, i int, image network.Image) (string, error) {
	key := "photo" + strconv.Itoa(i)
	if id := post.Progress.Get(key); id != "" {
		return id, nil
	}

	made, err := p.post[pagePost](ctx, p.path("/photos"),
		with(url.Values{"url": {image.URL}, "published": {"false"}}, "alt_text_custom", image.Alt))
	if err != nil {
		return "", err
	}

	return made.ID, post.Progress.Set(ctx, key, made.ID)
}

// find looks for a post that went out since a moment.
func (p *page) find(ctx context.Context, post network.Post, since string) (address string, found bool, err error) {
	posts, err := p.get[struct {
		Data []pagePost `json:"data"`
	}](ctx, p.path("/published_posts"), url.Values{"fields": {"id,message,permalink_url"}, "since": {since}, "limit": {"50"}})
	if err != nil {
		return "", false, err
	}

	for _, each := range posts.Data {
		if sameText(each.Message, message(post)) {
			return each.Permalink, true, nil
		}
	}

	return "", false, nil
}

func sameText(a, b string) bool {
	return strings.Join(strings.Fields(a), " ") == strings.Join(strings.Fields(b), " ")
}
