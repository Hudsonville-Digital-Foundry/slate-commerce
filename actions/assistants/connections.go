// Package assistants connects AI assistants to the store. An assistant works as the
// member of staff who connected it, and never gets further than they do.
package assistants

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	codeLasts    = 5 * time.Minute
	TokenLasts   = time.Hour
	refreshLasts = 60 * 24 * time.Hour

	// lateRefresh covers an app that never got the answer to its last refresh. After
	// that, someone else has the old token.
	lateRefresh = 2 * time.Minute
)

// ErrGrant is a code or refresh token that doesn't work, or doesn't anymore.
var ErrGrant = errors.New("this code or token doesn't work")

// Tokens and codes are long and random, so a fast hash is enough.
func hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))

	return hex.EncodeToString(sum[:])
}

func secret(prefix string) string { return prefix + rand.Text() + rand.Text() }

// Challenge is what an app sends ahead of the verifier that proves a code is its own.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Personal makes a token to paste into an app, and returns it. It works until
// someone takes it away.
func Personal(ctx context.Context, userID int64, name, resource string, canChange bool) (string, error) {
	token := secret("slate_mcp_")

	return token, model.Create(ctx, &models.AssistantConnection{
		UserID: userID, Name: name, Resource: resource, CanChange: canChange, Hash: hash(token),
	})
}

// Allow makes the code that an app trades for a connection.
func Allow(ctx context.Context, code models.AssistantCode) (string, error) {
	if err := tidy(ctx); err != nil {
		return "", err
	}

	made := secret("slate_code_")
	code.Hash, code.ExpiresAt = hash(made), date.Now(ctx).Add(codeLasts)

	return made, model.Create(ctx, &code)
}

// Grant is what an app gets to work with.
type Grant struct {
	Token     string
	Refresh   string
	CanChange bool
}

// Trade turns a code into a connection. A code works once, also when what came with
// it is wrong.
func Trade(ctx context.Context, code, clientID, redirectURI, verifier, resource string) (Grant, error) {
	found, err := db.Select[models.AssistantCode](ctx, "delete from assistant_codes where hash = ? returning *", hash(code))
	if err != nil {
		return Grant{}, err
	}
	if len(found) == 0 {
		return Grant{}, ErrGrant
	}

	allowed := found[0]
	if !allowed.ExpiresAt.After(date.Now(ctx)) || allowed.ClientID != clientID || allowed.RedirectURI != redirectURI ||
		verifier == "" || Challenge(verifier) != allowed.Challenge || resource != "" && resource != allowed.Resource {
		return Grant{}, ErrGrant
	}

	if _, _, err := person(ctx, allowed.UserID); err != nil {
		return Grant{}, err
	}

	connection := models.AssistantConnection{
		UserID: allowed.UserID, Name: allowed.Name, ClientID: clientID, Resource: allowed.Resource, CanChange: allowed.CanChange,
	}
	grant := renew(ctx, &connection)

	return grant, model.Create(ctx, &connection)
}

// renew gives a connection new tokens.
func renew(ctx context.Context, connection *models.AssistantConnection) Grant {
	grant := Grant{Token: secret("slate_mcp_"), Refresh: secret("slate_refresh_"), CanChange: connection.CanChange}
	now := date.Now(ctx)

	connection.Hash, connection.ExpiresAt = hash(grant.Token), new(now.Add(TokenLasts))
	connection.LastRefreshHash, connection.RefreshHash = connection.RefreshHash, new(hash(grant.Refresh))
	connection.RefreshExpiresAt, connection.RefreshedAt = new(now.Add(refreshLasts)), &now

	return grant
}

// Refresh trades a refresh token for new tokens. When one comes back that was used
// already, two apps have it, and one of them shouldn't. So neither can go on.
func Refresh(ctx context.Context, token, clientID string) (Grant, error) {
	var grant Grant
	stolen := false

	err := db.Transaction(ctx, func(ctx context.Context) error {
		connection, err := model.Query[models.AssistantConnection]().
			WhereRaw("refresh_hash = ? or last_refresh_hash = ?", hash(token), hash(token)).LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			return ErrGrant
		}
		if err != nil {
			return err
		}

		now := date.Now(ctx)
		if connection.ClientID != clientID || !connection.RefreshExpiresAt.After(now) {
			return ErrGrant
		}

		late := *connection.RefreshHash != hash(token)
		if late && now.Sub(*connection.RefreshedAt) > lateRefresh {
			stolen = true

			return model.Delete(ctx, &connection)
		}

		if _, _, err := person(ctx, connection.UserID); err != nil {
			return err
		}

		usual := connection.LastRefreshHash
		grant = renew(ctx, &connection)
		if late {
			connection.LastRefreshHash = usual
		}

		return model.Save(ctx, &connection)
	})
	if err == nil && stolen {
		return Grant{}, ErrGrant
	}

	return grant, err
}

// person returns who a connection works as, and what they may do now. It is
// ErrGrant once they can't connect assistants anymore.
func person(ctx context.Context, userID int64) (models.User, *access.Access, error) {
	user, err := model.Find[models.User](ctx, userID)
	if db.IsNotFound(err) {
		return user, nil, ErrGrant
	}
	if err != nil {
		return user, nil, err
	}

	may, err := access.Of(ctx, user)
	if err != nil {
		return user, nil, err
	}
	if !may.Can(access.ConnectAssistants) {
		return user, nil, ErrGrant
	}

	return user, may, nil
}

// Visitor is the assistant behind a request.
type Visitor struct {
	Connection models.AssistantConnection
	User       models.User
	Access     *access.Access
}

// Find returns the assistant that a token belongs to, or nil when it doesn't work.
func Find(ctx context.Context, token, resource string) (*Visitor, error) {
	connection, err := model.Query[models.AssistantConnection]().WhereEq("hash", hash(token)).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	now := date.Now(ctx)
	if connection.Resource != resource || connection.ExpiresAt != nil && !connection.ExpiresAt.After(now) {
		return nil, nil
	}

	user, may, err := person(ctx, connection.UserID)
	if errors.Is(err, ErrGrant) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if connection.LastUsedAt == nil || now.Sub(*connection.LastUsedAt) > time.Minute {
		if err := model.Update(ctx, &connection, db.Values{"last_used_at": now}); err != nil {
			return nil, err
		}
	}

	return &Visitor{Connection: connection, User: user, Access: may}, nil
}

// Active are the connections that still work, the newest first. The userID is whose,
// or 0 for everyone's.
func Active(ctx context.Context, userID int64) ([]models.AssistantConnection, error) {
	return model.Query[models.AssistantConnection]().With("user").WhereEqIf(userID != 0, "user_id", userID).
		WhereRaw("(refresh_expires_at is null or refresh_expires_at > ?)", date.Now(ctx)).OrderByDesc("id").Get(ctx)
}

// tidy removes what no longer works, and apps that registered and never came back.
func tidy(ctx context.Context) error {
	now := date.Now(ctx)

	for _, stale := range []struct {
		sql string
		at  time.Time
	}{
		{"delete from assistant_codes where expires_at < ?", now},
		{"delete from assistant_connections where refresh_expires_at < ?", now},
		{`delete from assistant_clients c where c.updated_at < ? and not exists (
			select 1 from assistant_connections a where a.client_id = c.client_id)`, now.Add(-90 * 24 * time.Hour)},
	} {
		if _, err := db.Exec(ctx, stale.sql, stale.at); err != nil {
			return err
		}
	}

	return nil
}

// What a connection may do, in the words of OAuth.
const (
	ScopeRead  = "read"
	ScopeWrite = "write"
)

// Scopes says what a connection may do.
func Scopes(canChange bool) []string {
	if canChange {
		return []string{ScopeRead, ScopeWrite}
	}

	return []string{ScopeRead}
}
