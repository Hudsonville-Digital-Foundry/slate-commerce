// Package network is the contract between Slate and the social networks that
// it posts to, such as Instagram. A module only posts. Slate keeps the
// calendar, prepares the images and tries again when something goes wrong.
package network

import (
	"context"
	"errors"
)

// Network opens accounts on one social network.
type Network interface {
	Traits() Traits
	// Length is how much of Traits.MaxText a post takes, as the network counts
	// it. A link only counts where it becomes part of the text.
	Length(post Post) int
	Open(account *Account) Client
}

// Traits say what a post may look like, so that staff hear about it before it
// has to go out.
type Traits struct {
	MaxText   int `json:"max_text"`
	MaxImages int `json:"max_images"`
	// NeedsImage says that a post can't be only text.
	NeedsImage bool `json:"needs_image"`
	// IgnoresLinks says that people can't follow a link in a post, so that it is
	// left out.
	IgnoresLinks bool `json:"ignores_links"`
	// Narrowest and Widest are the width of an image divided by its height.
	// Slate adds white edges to images outside of these. Zero means any.
	Narrowest float64 `json:"-"`
	Widest    float64 `json:"-"`
}

// Client talks to one account.
type Client interface {
	// Check finds out whether the account can be posted to, and renews its
	// sign-in when that would expire. It runs every week.
	Check(ctx context.Context) (Profile, error)
	// Publish posts something and returns its address, which may be empty when
	// the network doesn't say. Slate calls it again after every error but
	// Refused and ErrSignIn, so it must use Post.Progress to not post twice.
	Publish(ctx context.Context, post Post) (address string, err error)
}

// Authorizer is a client whose owner has to sign in to the network.
type Authorizer interface {
	AuthorizeURL(redirect, state string) string
	// Authorize trades the code that the network sent back for the accounts that
	// the owner let Slate post to.
	Authorize(ctx context.Context, code, redirect string) ([]Grant, error)
}

// Grant is an account that the owner let Slate post to.
type Grant struct {
	Profile Profile
	Secrets map[string]string
}

type Profile struct {
	// ID tells accounts apart. It stays the same when an account is renamed.
	ID   string
	Name string
}

// Refused is a clear no from the network, which repeating the call won't
// change.
type Refused struct {
	// Message tells staff why.
	Message string
}

func (r *Refused) Error() string { return r.Message }

var (
	// ErrSignIn means that the owner has to sign in to the network again.
	ErrSignIn = errors.New("sign in again to reconnect")
	// ErrNotReady means that the network is still working on the post. Slate
	// calls Publish again in a moment.
	ErrNotReady = errors.New("the network is still preparing the post")
)

// Post is what goes out on one account.
type Post struct {
	Text string
	// Link is empty when there is none. LinkTitle says what it leads to.
	Link      string
	LinkTitle string
	Images    []Image
	Progress  *Progress
}

// Image is a JPEG of at most 1440 pixels wide, which fits the network's traits.
type Image struct {
	// URL is where the network can get it, if the store is on the internet.
	URL      string
	Contents []byte
	Width    int
	Height   int
	// Alt describes it for people who can't see it, or is empty.
	Alt string
}

// Progress remembers how far a post got, also when the server stops halfway.
type Progress struct {
	Values map[string]string
	Save   func(ctx context.Context, values map[string]string) error
}

func (p *Progress) Get(key string) string { return p.Values[key] }

// Set keeps a value before it returns, so that it is safe to go on. An empty
// value forgets the key.
func (p *Progress) Set(ctx context.Context, key, value string) error {
	if value == "" {
		delete(p.Values, key)
	} else {
		p.Values[key] = value
	}

	return p.Save(ctx, p.Values)
}

// Account is one that a store connected.
type Account struct {
	// Settings are what the owner filled in.
	Settings map[string]string
	// Secrets are what the module keeps by itself, such as tokens.
	Secrets map[string]string
	// Store keeps changed secrets. Renew calls it.
	Store func(ctx context.Context, secrets map[string]string) error
}

// Renew keeps new secrets for the account.
func (a *Account) Renew(ctx context.Context, secrets map[string]string) error {
	if err := a.Store(ctx, secrets); err != nil {
		return err
	}

	a.Secrets = secrets

	return nil
}
