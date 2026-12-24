package twilio

import (
	"net/url"
	"testing"
)

// The example is from Twilio's own libraries.
func TestSignsLikeTwilio(t *testing.T) {
	signature := sign("12345", "https://mycompany.com/myapp.php?foo=1&bar=2", url.Values{
		"CallSid": {"CA1234567890ABCDE"}, "Caller": {"+14158675309"}, "Digits": {"1234"}, "From": {"+14158675309"}, "To": {"+18005551212"},
	})

	if signature != "RSOYDt4T1cUTdK1PDd93/VVr8B8=" {
		t.Fatal(signature)
	}
}
