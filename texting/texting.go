// Package texting is the contract between Slate and the services that send
// text messages, such as Twilio. A module only sends and listens. Slate keeps
// who agreed to texts, and decides what goes out and when.
package texting

import (
	"context"
	"errors"
	"net/http"
)

type Provider interface {
	// Number is the first store's number, which people text to, such as
	// +12605550100. The other stores have numbers of their own in the same account.
	Number(ctx context.Context) (string, error)
	// Owns reports whether a number belongs to the account.
	Owns(ctx context.Context, number string) (bool, error)
	// Send hands a text to the service. After Refused and ErrBusy it surely
	// wasn't sent. Slate doesn't repeat a text after any other error, because it
	// may have arrived.
	Send(ctx context.Context, text Text) error
	// Receive verifies a webhook that the service sent to the address, and reads
	// what it tells.
	Receive(ctx context.Context, address string, header http.Header, body []byte) (Event, error)
}

type Text struct {
	// From is the number of the store that the text is from.
	From string
	// To is a number with its country, such as +12605550100.
	To   string
	Body string
	// Webhook is where the service can tell what became of the text. It is empty
	// when the store isn't on the internet.
	Webhook string
}

// Event has one of these, or neither when it doesn't matter to Slate.
type Event struct {
	Reply   *Reply
	Failure *Failure
}

// Reply is a text that someone sent to the store.
type Reply struct {
	// Ref is the service's name for it, so that Slate handles it once.
	Ref  string
	From string
	// To is the number that they texted, which tells the stores apart.
	To   string
	Body string
	// Answered says that the service replied by itself, as many do to STOP.
	Answered bool
}

// Failure is a text that the service took, but that didn't arrive. It is for
// the text whose Webhook was called.
type Failure struct {
	Message string
	// Blocked says that the service doesn't let the store text this number,
	// because its owner sent STOP.
	Blocked bool
}

// Refused is a clear no from the service, which repeating the call won't
// change.
type Refused struct {
	// Message tells staff why.
	Message string
	Blocked bool
}

func (r *Refused) Error() string { return r.Message }

var (
	// ErrBusy means that the text wasn't sent, and may be later.
	ErrBusy = errors.New("the text service asked to wait")
	// ErrInvalidWebhook is for a request that the service didn't send.
	ErrInvalidWebhook = errors.New("texting: invalid webhook")
)
