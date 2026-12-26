package marketing

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// sendGridPatience is long, because SendGrid tries for a day to deliver a
// webhook, and doesn't say whether it signs it again each time.
const sendGridPatience = 25 * time.Hour

func ownsSendGrid(secret string) bool {
	_, ok := sendGridKey(secret)

	return ok
}

func sendGridKey(secret string) (*ecdsa.PublicKey, bool) {
	encoded, err := base64.StdEncoding.DecodeString(secret)
	if err != nil {
		return nil, false
	}

	parsed, err := x509.ParsePKIXPublicKey(encoded)
	if err != nil {
		return nil, false
	}
	key, ok := parsed.(*ecdsa.PublicKey)

	return key, ok
}

func signedBySendGrid(header http.Header, body []byte, secret string, now time.Time) bool {
	key, ok := sendGridKey(secret)
	timestamp := header.Get("X-Twilio-Email-Event-Webhook-Timestamp")
	if !ok || !recent(timestamp, now, sendGridPatience) {
		return false
	}

	signature, err := base64.StdEncoding.DecodeString(header.Get("X-Twilio-Email-Event-Webhook-Signature"))
	if err != nil {
		return false
	}

	hash := sha256.New()
	hash.Write([]byte(timestamp))
	hash.Write(body)

	return ecdsa.VerifyASN1(key, hash.Sum(nil), signature)
}

func readSendGrid(body []byte) ([]lost, error) {
	var events []struct {
		Event  string `json:"event"`
		Email  string `json:"email"`
		Type   string `json:"type"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(body, &events); err != nil {
		return nil, err
	}

	var found []lost
	for _, event := range events {
		switch {
		case event.Email == "":
		case event.Event == "spamreport", event.Event == "dropped" && event.Reason == "Spam Reporting Address":
			found = append(found, lost{event.Email, models.SuppressedComplained})
		// One that was only blocked may arrive tomorrow...
		case event.Event == "bounce" && event.Type != "blocked",
			event.Event == "dropped" && (event.Reason == "Bounced Address" || event.Reason == "Invalid"):
			found = append(found, lost{event.Email, models.SuppressedBounced})
		}
	}

	return found, nil
}
