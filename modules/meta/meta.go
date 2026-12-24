// Package meta posts on Meta's networks: Facebook pages, Instagram and Threads.
// The store's owner makes an app at developers.facebook.com, which each network
// is a part of, and signs in with it.
package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/network"
)

const version = "/v26.0"

// app are the settings that every network of Meta needs.
func app(name string) []module.Setting {
	return []module.Setting{
		{Key: "app_id", Label: name + " app ID", Kind: module.Text, Required: true, Help: "From your app at developers.facebook.com."},
		{Key: "app_secret", Label: name + " app secret", Kind: module.Secret, Required: true, Help: "Next to the app ID. Slate stores it encrypted."},
	}
}

// graph is one of Meta's APIs, for one account. They are alike.
type graph struct {
	host  string
	token string
}

func (g graph) get[T any](ctx context.Context, path string, query url.Values) (T, error) {
	// Tokens are in the address, so that has to stay out of logs...
	query = with(query, "access_token", g.token)

	return answer[T](httpclient.BaseURL(g.host).RedactURL().Query(query).Get(ctx, path))
}

func (g graph) post[T any](ctx context.Context, path string, form url.Values) (T, error) {
	return answer[T](httpclient.BaseURL(g.host).RedactURL().Form(with(form, "access_token", g.token)).Post(ctx, path))
}

func with(values url.Values, key, value string) url.Values {
	if values == nil {
		values = url.Values{}
	}
	if value != "" {
		values.Set(key, value)
	}

	return values
}

type failure struct {
	Error struct {
		Message     string `json:"message"`
		UserMessage string `json:"error_user_msg"`
		Code        int    `json:"code"`
		Transient   bool   `json:"is_transient"`
	} `json:"error"`
	// Sign-ins answer in another way.
	ErrorMessage string `json:"error_message"`
}

// passing are the codes for errors that go away by themselves, such as a limit
// on the number of requests or posts.
var passing = []int{1, 2, 4, 9, 17, 32, 341, 368, 613}

const expiredToken = 190

func answer[T any](res *httpclient.Response, err error) (T, error) {
	var result T

	if err != nil {
		return result, fmt.Errorf("Meta can't be reached: %w", err)
	}

	if res.Failed() {
		return result, refusal(res)
	}

	if err := json.Unmarshal(res.Body, &result); err != nil {
		return result, fmt.Errorf("Meta answered with something unexpected: %w", err)
	}

	return result, nil
}

func refusal(res *httpclient.Response) error {
	var f failure
	_ = json.Unmarshal(res.Body, &f)

	message := f.Error.UserMessage
	for _, other := range []string{f.Error.Message, f.ErrorMessage, http.StatusText(res.Status)} {
		if message == "" {
			message = other
		}
	}

	switch {
	case f.Error.Code == expiredToken:
		return network.ErrSignIn
	case res.Status >= http.StatusInternalServerError, res.Status == http.StatusTooManyRequests,
		f.Error.Transient, slices.Contains(passing, f.Error.Code):
		return fmt.Errorf("Meta answered: %s", message)
	}

	return &network.Refused{Message: "Meta answered: " + message}
}

// one reads an object that Meta sends by itself or in a list, depending on
// which page of its documentation you read.
type one[T any] struct{ value T }

func (o *one[T]) UnmarshalJSON(data []byte) error {
	var list struct {
		Data []T `json:"data"`
	}
	if err := json.Unmarshal(data, &list); err == nil && len(list.Data) > 0 {
		o.value = list.Data[0]

		return nil
	}

	return json.Unmarshal(data, &o.value)
}

type token struct {
	AccessToken string `json:"access_token"`
}

// withLink adds a link to a text, for posts that have no other place for it.
func withLink(text, link string) string {
	return strings.TrimSpace(text + "\n\n" + link)
}
