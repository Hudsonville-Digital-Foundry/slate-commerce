package wallet

import (
	"cmp"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"
)

const (
	tokenURL  = "https://oauth2.googleapis.com/token"
	walletURL = "https://walletobjects.googleapis.com/walletobjects/v1"
	saveURL   = "https://pay.google.com/gp/v/save/"
	scope     = "https://www.googleapis.com/auth/wallet_object.issuer"

	// Browsers may cut a longer link off, according to Google.
	longestToken = 1800
)

var issuerPattern = regexp.MustCompile(`^\d{5,30}$`)

// Google makes links that save a ticket to Google Wallet.
type Google struct {
	Issuer string
	Email  string
	Key    *rsa.PrivateKey
}

// OpenGoogle reads an issuer ID and the JSON key of a service account.
func OpenGoogle(issuer, key string) (*Google, error) {
	if !issuerPattern.MatchString(issuer) {
		return nil, &Problem{"issuer", "Enter the issuer ID, which is a long number."}
	}

	var account struct {
		Type  string `json:"type"`
		Email string `json:"client_email"`
		Key   string `json:"private_key"`
	}
	if err := json.Unmarshal([]byte(key), &account); err != nil || account.Type != "service_account" || account.Email == "" {
		return nil, &Problem{"key", "This isn't the key of a service account. Choose the JSON file that you downloaded from Google."}
	}

	private, err := readKey(account.Key)
	if err != nil {
		return nil, &Problem{"key", "The key in this file can't be read. Make a new one at Google."}
	}

	return &Google{Issuer: issuer, Email: account.Email, Key: private}, nil
}

// Check asks Google whether the service account may make tickets.
func (g *Google) Check(ctx context.Context) error {
	now := date.Now(ctx)
	assertion, err := g.token(map[string]any{
		"iss": g.Email, "scope": scope, "aud": tokenURL, "iat": now.Unix(), "exp": now.Add(10 * time.Minute).Unix(),
	})
	if err != nil {
		return err
	}

	unreachable := &Problem{"key", "We couldn't reach Google. Try again in a while."}

	res, err := httpclient.Timeout(20*time.Second).Form(url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion},
	}).Post(ctx, tokenURL)
	if err != nil || res.ServerError() {
		return unreachable
	}

	granted, err := res.JSON[struct {
		Token string `json:"access_token"`
	}]()
	if err != nil || !res.Successful() || granted.Token == "" {
		return &Problem{"key", "Google doesn't accept this key. It may have been deleted. Make a new one at Google."}
	}

	res, err = httpclient.Timeout(20*time.Second).Token(granted.Token).
		Get(ctx, walletURL+"/eventTicketClass?maxResults=1&issuerId="+g.Issuer)
	if err != nil || res.ServerError() {
		return unreachable
	}
	if !res.Successful() {
		slog.WarnContext(ctx, "Google Wallet refused an account", "status", res.Status, "answer", res.Text())

		return &Problem{"issuer", "Google knows the key, but doesn't let it make tickets. Switch on the Google Wallet API in the key's project, " +
			"and invite " + g.Email + " as a user in the Google Pay & Wallet Console."}
	}

	return nil
}

// Link is where someone saves a ticket to their Google Wallet.
func (g *Google) Link(ctx context.Context, p Pass) (string, error) {
	place := cmp.Or(p.Place, p.Store)
	when := map[string]any{"start": p.StartsAt.Format(time.RFC3339)}
	if p.EndsAt != nil {
		when["end"] = p.EndsAt.Format(time.RFC3339)
	}

	link, err := g.link(ctx, p, place, cmp.Or(p.Address, place), when)
	if err != nil || len(link) <= longestToken {
		return link, err
	}

	// Long names and addresses are what makes it too long...
	p.Event, p.Name, p.Store = shorten(p.Event), shorten(p.Name), shorten(p.Store)

	return g.link(ctx, p, shorten(place), shorten(cmp.Or(p.Address, place)), when)
}

func (g *Google) link(ctx context.Context, p Pass, place, address string, when map[string]any) (string, error) {
	class := g.Issuer + "." + p.EventID
	object := map[string]any{
		"id": g.Issuer + "." + p.ID, "classId": class, "state": "ACTIVE", "ticketHolderName": p.Name,
		"barcode": map[string]string{"type": "QR_CODE", "value": p.Code, "alternateText": p.Code},
	}
	if p.Number != "" {
		object["ticketNumber"] = p.Number
	}

	token, err := g.token(map[string]any{
		"iss": g.Email, "aud": "google", "typ": "savetowallet", "iat": date.Now(ctx).Unix(),
		"payload": map[string]any{
			"eventTicketClasses": []map[string]any{{
				"id": class, "issuerName": p.Store, "reviewStatus": "UNDER_REVIEW", "eventName": localized(p.Event),
				"venue": map[string]any{"name": localized(place), "address": localized(address)}, "dateTime": when,
			}},
			"eventTicketObjects": []map[string]any{object},
		},
	})

	return saveURL + token, err
}

func localized(text string) map[string]any {
	return map[string]any{"defaultValue": map[string]string{"language": "en-US", "value": text}}
}

func shorten(text string) string {
	const most = 40

	letters := []rune(text)
	if len(letters) <= most {
		return text
	}

	return strings.TrimSpace(string(letters[:most-1])) + "…"
}

// token signs claims as a JSON Web Token.
func (g *Google) token(claims map[string]any) (string, error) {
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	encode := base64.RawURLEncoding.EncodeToString
	text := encode([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + encode(body)
	sum := sha256.Sum256([]byte(text))

	signature, err := rsa.SignPKCS1v15(rand.Reader, g.Key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}

	return text + "." + encode(signature), nil
}
