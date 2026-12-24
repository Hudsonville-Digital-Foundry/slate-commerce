package meta

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/network"
)

// containers post on Instagram and Threads. Both prepare a post first, fetch
// its images, and then publish it with another request. A container is only
// published once, which keeps a post from going out twice.
type containers struct {
	graph

	// version and account are the start of each address.
	version, account string
	// create, publish, status and detail are what the network calls these.
	create, publish string
	status, detail  string
}

const containerKey = "container"

func (c containers) send(ctx context.Context, post network.Post, form url.Values, image func(network.Image) url.Values) (string, error) {
	id := post.Progress.Get(containerKey)
	if id == "" {
		var err error
		if id, err = c.prepare(ctx, post, form, image); err != nil {
			return "", err
		}
	}

	switch err := c.ready(ctx, post, id); {
	case errors.Is(err, errPublished):
		return "", nil
	case err != nil:
		return "", err
	}

	made, err := c.post[struct {
		ID string `json:"id"`
	}](ctx, c.path(c.account)+c.publish, url.Values{"creation_id": {id}})
	if err != nil {
		return "", err
	}

	// It is out, whatever happens now...
	found, _ := c.get[struct {
		Permalink string `json:"permalink"`
	}](ctx, c.path(made.ID), url.Values{"fields": {"permalink"}})

	return found.Permalink, nil
}

func (c containers) path(id string) string { return c.version + "/" + url.PathEscape(id) }

func (c containers) prepare(ctx context.Context, post network.Post, form url.Values, image func(network.Image) url.Values) (string, error) {
	switch len(post.Images) {
	case 0:
	case 1:
		for key, values := range image(post.Images[0]) {
			form[key] = values
		}
	default:
		items := make([]string, len(post.Images))

		for i, picture := range post.Images {
			key := "item" + strconv.Itoa(i)

			if items[i] = post.Progress.Get(key); items[i] == "" {
				item := image(picture)
				item.Set("is_carousel_item", "true")

				id, err := c.add(ctx, item)
				if err != nil {
					return "", err
				}
				if err := post.Progress.Set(ctx, key, id); err != nil {
					return "", err
				}
				items[i] = id
			}
		}

		for _, id := range items {
			if err := c.ready(ctx, post, id); err != nil {
				return "", err
			}
		}

		form.Set("media_type", "CAROUSEL")
		form.Set("children", strings.Join(items, ","))
	}

	id, err := c.add(ctx, form)
	if err != nil {
		return "", err
	}

	return id, post.Progress.Set(ctx, containerKey, id)
}

func (c containers) add(ctx context.Context, form url.Values) (string, error) {
	made, err := c.post[struct {
		ID string `json:"id"`
	}](ctx, c.path(c.account)+c.create, form)
	if err == nil && made.ID == "" {
		err = errors.New("Meta didn't say what it calls the post")
	}

	return made.ID, err
}

var errPublished = errors.New("the post is out already")

func (c containers) ready(ctx context.Context, post network.Post, id string) error {
	state, err := c.get[map[string]any](ctx, c.path(id), url.Values{"fields": {c.status + "," + c.detail}})
	if err != nil {
		return err
	}

	switch state[c.status] {
	case "FINISHED":
		return nil
	case "PUBLISHED":
		return errPublished
	case "EXPIRED":
		if err := forget(ctx, post); err != nil {
			return err
		}
	case "ERROR":
		if err := forget(ctx, post); err != nil {
			return err
		}

		return &network.Refused{Message: fmt.Sprintf("Meta couldn't prepare the post: %v. It has to be able to reach your images on the internet.", state[c.detail])}
	}

	return network.ErrNotReady
}

func forget(ctx context.Context, post network.Post) error {
	for i := range post.Images {
		delete(post.Progress.Values, "item"+strconv.Itoa(i))
	}

	return post.Progress.Set(ctx, containerKey, "")
}
