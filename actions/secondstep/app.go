package secondstep

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// These are what every authenticator app understands, from RFC 6238.
const (
	codeLength = 6
	period     = 30
)

var alphabet = base32.StdEncoding.WithPadding(base32.NoPadding)

func newSecret() string {
	key := make([]byte, 20)
	rand.Read(key)

	return alphabet.EncodeToString(key)
}

// AppURL is what an authenticator app reads from the QR code.
func AppURL(shop, email, secret string) string {
	// Some apps show a plus sign where the query has one for a space...
	query := strings.ReplaceAll(url.Values{"secret": {secret}, "issuer": {shop}}.Encode(), "+", "%20")

	return "otpauth://totp/" + url.PathEscape(shop+":"+email) + "?" + query
}

func codeAt(secret string, step int64) string {
	key, err := alphabet.DecodeString(secret)
	if err != nil {
		return ""
	}

	mac := hmac.New(sha1.New, key)
	binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	at := sum[len(sum)-1] & 0xf

	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[at:at+4])&0x7fffffff%1_000_000)
}

// matching returns the period that a code is from. The clock of a phone may be
// one period off.
func matching(secret, code string, now time.Time) (int64, bool) {
	current := now.Unix() / period
	for _, step := range []int64{current, current - 1, current + 1} {
		if subtle.ConstantTimeCompare([]byte(codeAt(secret, step)), []byte(code)) == 1 {
			return step, true
		}
	}

	return 0, false
}

func digits(typed string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}

		return r
	}, typed)
}
