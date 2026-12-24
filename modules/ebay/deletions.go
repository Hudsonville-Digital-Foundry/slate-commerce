package ebay

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha1" //nolint:gosec // eBay chose it for its signatures.
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

// deletionsPath is where eBay says that someone closed their account. Whoever
// keeps data about eBay's users has to have one, or eBay turns off their keys.
// It names the app, because each has a verification token of its own.
const deletionsPath = "/ebay/account-deletions/{app}"

var validToken = regexp.MustCompile(`^[A-Za-z0-9_-]{32,80}$`)

// connectionOf finds an account that was connected with an app's keys.
func connectionOf(r *web.Request) (models.SyncConnection, bool, error) {
	connections, err := model.Query[models.SyncConnection]().WhereEq("connector", moduleID).OrderByDesc("id").Get(r)
	if err != nil {
		return models.SyncConnection{}, false, err
	}

	at := slices.IndexFunc(connections, func(c models.SyncConnection) bool { return c.Settings.Value["client_id"] == r.PathValue("app") })
	if at < 0 {
		return models.SyncConnection{}, false, nil
	}

	return connections[at], true, nil
}

// answerChallenge proves to eBay that the address belongs to whoever entered
// it there.
func answerChallenge(r *web.Request) *web.Response {
	c, found, err := connectionOf(r)
	if err != nil {
		return web.Fail(err)
	}

	challenge, token := r.URL.Query().Get("challenge_code"), c.Settings.Value["deletion_token"]
	if !found || challenge == "" || !validToken.MatchString(token) {
		return web.Abort(http.StatusNotFound)
	}

	endpoint := strings.TrimRight(store.From(r).URL, "/") + "/api/ebay/account-deletions/" + url.PathEscape(c.Settings.Value["client_id"])
	sum := sha256.Sum256([]byte(challenge + token + endpoint))

	return web.JSON(map[string]string{"challengeResponse": hex.EncodeToString(sum[:])})
}

func forgetBuyer(r *web.Request) *web.Response {
	c, found, err := connectionOf(r)
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return web.Fail(err)
	}

	genuine, err := signed(r, c, r.Header.Get("X-EBAY-SIGNATURE"), body)
	if err != nil {
		return web.Fail(err)
	}
	if !genuine {
		return web.Abort(http.StatusPreconditionFailed)
	}

	var notice struct {
		Notification struct {
			Data struct {
				Username string `json:"username"`
				UserID   string `json:"userId"`
			} `json:"data"`
		} `json:"notification"`
	}
	if err := json.Unmarshal(body, &notice); err != nil {
		return web.Abort(http.StatusBadRequest)
	}

	names := slices.DeleteFunc([]string{notice.Notification.Data.Username, notice.Notification.Data.UserID}, func(name string) bool { return name == "" })
	if err := syncing.ForgetBuyer(r, moduleID, names); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// signed reports whether eBay sent a notice.
func signed(ctx context.Context, c models.SyncConnection, header string, body []byte) (bool, error) {
	decoded, err := base64.StdEncoding.DecodeString(header)
	if err != nil {
		return false, nil
	}

	var signature struct {
		KeyID     string `json:"kid"`
		Signature string `json:"signature"`
	}
	if err := json.Unmarshal(decoded, &signature); err != nil || signature.KeyID == "" {
		return false, nil
	}

	encoded, err := cache.Remember(ctx, "ebay:key:"+signature.KeyID, time.Hour, func(ctx context.Context) (string, error) {
		opened, err := syncing.Open(ctx, c)
		if err != nil {
			return "", err
		}

		var key struct {
			Key string `json:"key"`
		}
		err = opened.(*client).do(ctx, call{path: "/commerce/notification/v1/public_key/" + url.PathEscape(signature.KeyID), public: true}, &key)

		return key.Key, err
	})
	if refused, ok := errors.AsType[*refusal](err); ok && refused.status < 500 {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	key, err := publicKey(encoded)
	if err != nil {
		return false, err
	}

	proof, err := base64.StdEncoding.DecodeString(signature.Signature)
	sum := sha1.Sum(body) //nolint:gosec // See above.

	return err == nil && ecdsa.VerifyASN1(key, sum[:], proof), nil
}

func publicKey(encoded string) (*ecdsa.PublicKey, error) {
	encoded = strings.NewReplacer("-----BEGIN PUBLIC KEY-----", "", "-----END PUBLIC KEY-----", "", "\n", "", "\r", "").Replace(encoded)

	der, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, err
	}

	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}

	key, ok := parsed.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("ebay: the notification key isn't for ECDSA")
	}

	return key, nil
}

var (
	_ connector.Lister      = (*client)(nil)
	_ connector.OrderReader = (*client)(nil)
	_ connector.Authorizer  = (*client)(nil)
)
