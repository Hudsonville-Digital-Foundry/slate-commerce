package marketing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	netmail "net/mail"
	"strings"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

func ownsResend(secret string) bool {
	_, ok := resendKey(secret)

	return ok
}

func resendKey(secret string) ([]byte, bool) {
	encoded, ok := strings.CutPrefix(secret, "whsec_")
	key, err := base64.StdEncoding.DecodeString(encoded)

	return key, ok && err == nil && len(key) > 0
}

// signedByResend checks a webhook the way of Svix, which Resend sends them with.
func signedByResend(header http.Header, body []byte, secret string, now time.Time) bool {
	key, ok := resendKey(secret)
	id, timestamp := header.Get("svix-id"), header.Get("svix-timestamp")
	if !ok || !recent(timestamp, now, 5*time.Minute) {
		return false
	}

	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + timestamp + "."))
	mac.Write(body)
	want := mac.Sum(nil)

	for candidate := range strings.FieldsSeq(header.Get("svix-signature")) {
		version, signature, _ := strings.Cut(candidate, ",")
		if got, err := base64.StdEncoding.DecodeString(signature); version == "v1" && err == nil && hmac.Equal(got, want) {
			return true
		}
	}

	return false
}

func readResend(body []byte) ([]lost, error) {
	var event struct {
		Type string `json:"type"`
		Data struct {
			To     []string `json:"to"`
			Bounce struct {
				Type string `json:"type"`
			} `json:"bounce"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return nil, err
	}

	reason := ""
	switch event.Type {
	case "email.complained":
		reason = models.SuppressedComplained
	case "email.suppressed":
		reason = models.SuppressedBounced
	case "email.bounced":
		// A full mailbox may have room again tomorrow...
		if event.Data.Bounce.Type == "Permanent" {
			reason = models.SuppressedBounced
		}
	}

	if reason == "" {
		return nil, nil
	}

	found := make([]lost, len(event.Data.To))
	for i, to := range event.Data.To {
		if parsed, err := netmail.ParseAddress(to); err == nil {
			to = parsed.Address
		}
		found[i] = lost{to, reason}
	}

	return found, nil
}
