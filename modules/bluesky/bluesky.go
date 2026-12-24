// Package bluesky posts on Bluesky, with an app password that the store's owner
// makes in its settings.
package bluesky

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/network"
)

const (
	defaultServer = "https://bsky.social"
	collection    = "app.bsky.feed.post"
)

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID: "bluesky", Name: "Bluesky", Description: "Posts on your Bluesky account.",
		Settings: []module.Setting{
			{Key: "handle", Label: "Handle", Kind: module.Text, Required: true, Help: "Such as yourstore.bsky.social, without the @."},
			{
				Key: "password", Label: "App password", Kind: module.Secret, Required: true,
				Help: "Make one in Bluesky under Settings, Privacy and security, App passwords. Don't use your normal password.",
			},
			{Key: "server", Label: "Server", Kind: module.Text, Default: defaultServer, Help: "Leave it as it is, unless your account is on a server of its own."},
		},
	}
}

func (m Module) Register(app *module.Registrar) error {
	app.Network(m)

	return nil
}

func (Module) Traits() network.Traits { return network.Traits{MaxText: 300, MaxImages: 4} }

// Length counts characters. Bluesky counts some emojis that are made of several
// characters as one, so it never finds a text longer than this does.
func (Module) Length(post network.Post) int {
	text, _ := compose(post)

	return utf8.RuneCountInString(text)
}

func (Module) Open(account *network.Account) network.Client { return client{account.Settings} }

type client struct{ settings map[string]string }

type session struct {
	DID    string `json:"did"`
	Handle string `json:"handle"`
	Token  string `json:"accessJwt"`
}

func (c client) at() *httpclient.Client {
	return httpclient.BaseURL(strings.TrimRight(cmp.Or(c.settings["server"], defaultServer), "/") + "/xrpc/").Timeout(time.Minute)
}

func (c client) signIn(ctx context.Context) (session, error) {
	return answer[session](c.at().JSON(map[string]string{
		"identifier": strings.TrimPrefix(c.settings["handle"], "@"), "password": c.settings["password"],
	}).Post(ctx, "com.atproto.server.createSession"))
}

func (c client) Check(ctx context.Context) (network.Profile, error) {
	s, err := c.signIn(ctx)

	return network.Profile{ID: s.DID, Name: "@" + s.Handle}, err
}

func answer[T any](res *httpclient.Response, err error) (T, error) {
	var result T

	if err != nil {
		return result, fmt.Errorf("Bluesky can't be reached: %w", err)
	}

	if res.Failed() {
		var failure struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(res.Body, &failure)
		message := "Bluesky answered: " + cmp.Or(failure.Message, failure.Error, http.StatusText(res.Status))

		switch {
		case res.Status == http.StatusUnauthorized:
			return result, network.ErrSignIn
		case res.Status == http.StatusTooManyRequests, res.Status >= http.StatusInternalServerError:
			return result, errors.New(message)
		}

		return result, &network.Refused{Message: message}
	}

	if err := json.Unmarshal(res.Body, &result); err != nil {
		return result, fmt.Errorf("Bluesky answered with something unexpected: %w", err)
	}

	return result, nil
}

const (
	keyKey  = "key"
	timeKey = "time"
)

func (c client) Publish(ctx context.Context, post network.Post) (string, error) {
	s, err := c.signIn(ctx)
	if err != nil {
		return "", err
	}

	// Another try writes to the same key, so it can't make a second post...
	if post.Progress.Get(keyKey) == "" {
		now := date.Now(ctx).UTC()
		post.Progress.Values[timeKey] = now.Format("2006-01-02T15:04:05.000Z")

		if err := post.Progress.Set(ctx, keyKey, newKey(now)); err != nil {
			return "", err
		}
	}

	text, facets := compose(post)
	record := map[string]any{"$type": collection, "text": text, "createdAt": post.Progress.Get(timeKey)}

	if len(facets) > 0 {
		record["facets"] = facets
	}

	if record["embed"], err = c.embed(ctx, s, post); err != nil {
		return "", err
	}
	if record["embed"] == nil {
		delete(record, "embed")
	}

	_, err = answer[map[string]any](c.at().Token(s.Token).JSON(map[string]any{
		"repo": s.DID, "collection": collection, "rkey": post.Progress.Get(keyKey), "record": record,
	}).Post(ctx, "com.atproto.repo.putRecord"))

	return "https://bsky.app/profile/" + s.DID + "/post/" + post.Progress.Get(keyKey), err
}

func (c client) embed(ctx context.Context, s session, post network.Post) (any, error) {
	if len(post.Images) == 0 {
		if post.Link == "" {
			return nil, nil
		}

		return map[string]any{"$type": "app.bsky.embed.external", "external": map[string]string{
			"uri": post.Link, "title": cmp.Or(post.LinkTitle, host(post.Link)), "description": "",
		}}, nil
	}

	pictures := []map[string]any{}

	for _, image := range post.Images {
		uploaded, err := answer[struct {
			Blob json.RawMessage `json:"blob"`
		}](c.at().Token(s.Token).Body(image.Contents, "image/jpeg").Post(ctx, "com.atproto.repo.uploadBlob"))
		if err != nil {
			return nil, err
		}

		pictures = append(pictures, map[string]any{
			"image": uploaded.Blob, "alt": image.Alt, "aspectRatio": map[string]int{"width": image.Width, "height": image.Height},
		})
	}

	return map[string]any{"$type": "app.bsky.embed.images", "images": pictures}, nil
}

func host(link string) string {
	parsed, err := url.Parse(link)
	if err != nil {
		return link
	}

	return strings.TrimPrefix(parsed.Host, "www.")
}

const alphabet = "234567abcdefghijklmnopqrstuvwxyz"

// newKey makes a name for a post in the way that Bluesky wants it: the time in
// microseconds and a random number, in letters that sort like numbers.
func newKey(now time.Time) string {
	random, err := rand.Int(rand.Reader, big.NewInt(1<<10))
	if err != nil {
		panic(err)
	}

	value := now.UnixMicro()<<10 | random.Int64()

	key := make([]byte, 13)
	for i := len(key) - 1; i >= 0; i-- {
		key[i] = alphabet[value&31]
		value >>= 5
	}

	return string(key)
}
