package store

import (
	"context"
	"net/http"
	"slices"
	"strconv"

	"go.laravel.com/web"
)

type managedKey struct{}

// Managed returns the store that a member of staff is working on in the admin.
func Managed(ctx context.Context) *Store {
	if s, ok := ctx.Value(managedKey{}).(*Store); ok {
		return s
	}

	return From(ctx)
}

// Managing makes the store that staff are working on the one that ctx is about.
func Managing(ctx context.Context) context.Context { return With(ctx, Managed(ctx)) }

const managedStore = "managed_store"

// Choose finds the store that staff are working on. They choose it with
// ?store= in the address of a page, and the session remembers it. Every form
// says which store its page was about, because someone may have chosen another
// one in a second tab.
//
// The admin is the same at every store's address, so pages there are never
// about the store that a request came to.
type Choose struct{}

func (Choose) Handle(r *web.Request, next web.Next) *web.Response {
	if !r.Is("admin", "admin/*") {
		return next(r)
	}

	stores, err := All(r)
	if err != nil {
		return web.Fail(err)
	}

	find := func(id int64) *Store {
		if at := slices.IndexFunc(stores, func(s *Store) bool { return s.ID == id }); at >= 0 {
			return stores[at]
		}

		return nil
	}

	remembered, _ := r.Session().Value[int64](managedStore)

	managed := find(remembered)
	if managed == nil {
		managed = stores[0]
	}

	if chosen, err := strconv.ParseInt(r.URL.Query().Get("store"), 10, 64); err == nil && find(chosen) != nil {
		managed = find(chosen)
		r.Session().Put(managedStore, chosen)
	}

	// Browsers repeat the header when they follow a redirect to a page...
	if sent := r.Header.Get("X-Store"); sent != "" && r.Method != http.MethodGet {
		id, _ := strconv.ParseInt(sent, 10, 64)
		if managed = find(id); managed == nil {
			return web.Invalid("store", "This store is gone. Reload the page.")
		}
	}

	ctx := context.WithValue(With(r.Context(), stores[0]), managedKey{}, managed)

	return next(r.WithContext(ctx))
}
