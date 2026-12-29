// Package apikeys lets other software use the admin API.
package apikeys

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	ReadProducts   = "read_products"
	WriteProducts  = "write_products"
	ReadInventory  = "read_inventory"
	WriteInventory = "write_inventory"
	ReadOrders     = "read_orders"
	WriteOrders    = "write_orders"
	WriteSite      = "write_site"

	prefix = "slate_"
)

var Scopes = []string{ReadProducts, WriteProducts, ReadInventory, WriteInventory, ReadOrders, WriteOrders, WriteSite}

// Create makes a key and returns it. Only its hash is stored.
func Create(ctx context.Context, name string, scopes []string) (string, error) {
	secret := prefix + rand.Text() + rand.Text()

	return secret, model.Create(ctx, &models.APIKey{
		Name: name, Prefix: secret[:12], Hash: hash(secret), Scopes: db.NewJSON(scopes),
	})
}

// Keys are long and random, so a fast hash is enough.
func hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))

	return hex.EncodeToString(sum[:])
}

type currentKey struct{}

// From returns the key of a request that Require let through.
func From(ctx context.Context) *models.APIKey {
	key, _ := ctx.Value(currentKey{}).(*models.APIKey)

	return cmp.Or(key, &models.APIKey{})
}

// Require lets a request through when its key has a scope.
func Require(scope string) web.Middleware {
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		secret := r.BearerToken()
		if !strings.HasPrefix(secret, prefix) {
			return web.Abortf(http.StatusUnauthorized, "Send an API key as a bearer token.")
		}

		key, err := model.Query[models.APIKey]().WhereEq("hash", hash(secret)).First(r)
		if db.IsNotFound(err) {
			return web.Abortf(http.StatusUnauthorized, "This API key doesn't exist.")
		}
		if err != nil {
			return web.Fail(err)
		}

		if !slices.Contains(key.Scopes.V, scope) {
			return web.Abortf(http.StatusForbidden, "This API key doesn't have the %s scope.", scope)
		}

		now := date.Now(r)
		if key.LastUsedAt == nil || now.Sub(*key.LastUsedAt) > time.Minute {
			if err := model.Update(r, &key, db.Values{"last_used_at": now}); err != nil {
				return web.Fail(err)
			}
		}

		return next(r.WithContext(context.WithValue(r.Context(), currentKey{}, &key)))
	})
}
