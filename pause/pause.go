// Package pause keeps a copy of a store from reaching anything outside of it.
// A restored backup has the keys of the real store, so while it is paused it
// doesn't sync, email, post or take payments next to the store it came from.
//
// The pause covers everything that Slate sends, whoever sends it: Client stops
// every request to another service, which is also how emails and text messages
// leave, and Quiet stops the background work. New modules need to do nothing.
// Only what doesn't use HTTP asks On itself, such as mailers.SMTPTransport.
package pause

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclient"
	"go.laravel.com/storage"
	"go.laravel.com/web"
)

// file is there while the store is paused. It isn't in the database, so that
// deploy/slate can pause a backup before anything of it runs.
const file = "paused"

// Err is why something didn't leave the store.
var Err = paused{}

type paused struct{}

func (paused) Error() string {
	return "This copy of the store is paused, so it doesn't reach other services."
}

// Respond tells staff what happened. Someone chose this, so it isn't reported
// as a failure.
func (e paused) Respond(*web.Request) *web.Response {
	return web.Abortf(http.StatusServiceUnavailable, "%s", e.Error())
}

// On reports whether the store is paused. When it can't tell, it is.
func On(ctx context.Context) bool {
	there, err := disk().Exists(ctx, file)
	if err != nil {
		slog.ErrorContext(ctx, "Slate can't tell whether it is paused, so it acts as if it is", "error", err)
	}

	return there || err != nil
}

// BackupFrom is when the backup was made that this copy came from, or nil when
// it was paused by hand.
func BackupFrom(ctx context.Context) *time.Time {
	contents, err := disk().Get(ctx, file)
	if err != nil {
		return nil
	}

	at, err := time.Parse(time.RFC3339, strings.TrimSpace(string(contents)))
	if err != nil {
		return nil
	}

	return &at
}

func Start(ctx context.Context) error {
	if On(ctx) {
		return nil
	}

	return disk().Put(ctx, file, nil)
}

func End(ctx context.Context) error { return disk().Delete(ctx, file) }

// Client stops the requests of a paused store.
func Client(client *httpclient.Client) *httpclient.Client {
	return client.BeforeSending(func(req *http.Request) error {
		if On(req.Context()) {
			return Err
		}

		return nil
	})
}

// Quiet makes background work wait while the store is paused. Every tick goes
// through it, except those that only look at Slate itself.
func Quiet(ticks ...laravel.Tick) []laravel.Tick {
	quiet := make([]laravel.Tick, len(ticks))

	for i, tick := range ticks {
		run := tick.Run
		tick.Run = func(ctx context.Context) error {
			if On(ctx) {
				return nil
			}

			return run(ctx)
		}
		quiet[i] = tick
	}

	return quiet
}

func disk() *storage.Disk { return storage.Use("local") }
