package feature_test

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/smallstep/pkcs7"
	"go.laravel.com/date"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// fakeApple signs certificates the way Apple's developer website does.
type fakeApple struct {
	key  *rsa.PrivateKey
	cert *x509.Certificate
}

func newFakeApple(t testing.TB, now time.Time) fakeApple {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Worldwide Developer Relations"}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign, NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(5, 0, 0),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	must(t, err)
	cert, err := x509.ParseCertificate(der)
	must(t, err)

	return fakeApple{key, cert}
}

func (a fakeApple) sign(t testing.TB, public any, passType string, until time.Time) []byte {
	t.Helper()
	der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		SerialNumber: big.NewInt(2), NotBefore: a.cert.NotBefore, NotAfter: until,
		Subject: pkix.Name{
			CommonName: "Pass Type ID: " + passType, OrganizationalUnit: []string{"TEAM123456"},
			ExtraNames: []pkix.AttributeTypeAndValue{{Type: asn1.ObjectIdentifier{0, 9, 2342, 19200300, 100, 1, 1}, Value: passType}},
		},
		IssuingCertificateURL: []string{"http://certs.apple.com/wwdrg4.der"},
	}, a.cert, public, a.key)
	must(t, err)

	return der
}

func uploadKey(client *laraveltest.Client, path, field string, content []byte, form url.Values) *webtest.Response {
	return client.WithoutRedirects().Upload(path, form, webtest.File{Field: field, Name: field, Content: content})
}

func TestTicketsGoInAppleWallet(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "events", nil)
	now := date.Now(client.Context())
	apple := newFakeApple(t, now)
	fake := httpclienttest.New(client).PreventStrayRequests()
	fake.Respond("https://certs.apple.com/wwdrg4.der", httpclienttest.Text(string(apple.cert.Raw)))

	owner := signIn(client, models.RoleOwner)
	signIn(client, models.RoleManager).Get("/admin/events/wallets").AssertForbidden()
	owner.Get("/admin/events/wallets").AssertOK().AssertProp("linked.apple", false)
	uploadKey(owner, "/admin/events/wallets/apple", "certificate", []byte("anything"), nil).AssertInvalid("certificate")

	// The request stays the same key, so a certificate can be renewed with it...
	block, _ := pem.Decode([]byte(owner.Get("/admin/events/wallets/apple/request").AssertOK().Body))
	request, err := x509.ParseCertificateRequest(block.Bytes)
	must(t, err)
	must(t, request.CheckSignature())
	block, _ = pem.Decode([]byte(owner.Get("/admin/events/wallets/apple/request").Body))
	again, err := x509.ParseCertificateRequest(block.Bytes)
	must(t, err)
	if !request.PublicKey.(*rsa.PublicKey).Equal(again.PublicKey) {
		t.Error("the second request has another key")
	}

	other, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err)
	for name, file := range map[string][]byte{
		"no certificate": []byte("nonsense"),
		"another key":    apple.sign(t, &other.PublicKey, "pass.com.example.tickets", now.AddDate(1, 0, 0)),
		"another kind":   apple.sign(t, request.PublicKey, "com.example.app", now.AddDate(1, 0, 0)),
		"expired":        apple.sign(t, request.PublicKey, "pass.com.example.tickets", now.AddDate(0, 0, -1)),
	} {
		if res := uploadKey(owner, "/admin/events/wallets/apple", "certificate", file, nil); res.Status != 302 && res.Status != 422 {
			t.Errorf("%s: %d", name, res.Status)
		}
		owner.Get("/admin/events/wallets").AssertProp("linked.apple", false)
	}
	uploadKey(owner, "/admin/events/wallets/apple", "certificate", apple.sign(t, request.PublicKey, "pass.com.example.tickets", now.AddDate(1, 0, 0)), nil).AssertFound()
	owner.Get("/admin/events/wallets").AssertProp("linked.apple", true).AssertProp("linked.pass_type", "pass.com.example.tickets")

	event := addEvent(t, client, "Tournament", obj{"admission": "tickets"})
	client.WithHeader("X-Inertia", "true").PostJSON("/book/"+text(event.Dates[0].ID), obj{"name": "Sam", "email": "sam@example.com", "quantity": 2})
	booking := bookings(t, client.Context())[0]
	page := "/tickets/" + booking.Token
	client.Get(page).AssertProp("wallets.apple", true).AssertProp("wallets.google", false)

	res := client.Get(page + "/passes/" + text(booking.Tickets[1].ID) + "/apple").AssertOK()
	if got := res.Header.Get("Content-Type"); got != "application/vnd.apple.pkpass" {
		t.Errorf("the pass is %s", got)
	}

	files := unzip(t, []byte(res.Body))
	manifest := map[string]string{}
	must(t, json.Unmarshal(files["manifest.json"], &manifest))
	for name, content := range files {
		if sum := sha1.Sum(content); name != "manifest.json" && name != "signature" && manifest[name] != hex.EncodeToString(sum[:]) {
			t.Errorf("the manifest is wrong about %s", name)
		}
	}
	if len(files["icon.png"]) == 0 {
		t.Error("the pass has no icon")
	}

	signature, err := pkcs7.Parse(files["signature"])
	must(t, err)
	signature.Content = files["manifest.json"]
	trusted := x509.NewCertPool()
	trusted.AddCert(apple.cert)
	must(t, signature.VerifyWithChainAtTime(trusted, now))

	var pass struct {
		Type     string `json:"passTypeIdentifier"`
		Team     string `json:"teamIdentifier"`
		Barcodes []struct{ Message string }
	}
	must(t, json.Unmarshal(files["pass.json"], &pass))
	if pass.Type != "pass.com.example.tickets" || pass.Team != "TEAM123456" || pass.Barcodes[0].Message != booking.Tickets[1].Code {
		t.Errorf("the pass is %+v", pass)
	}

	// Without the account, the code still works...
	owner.WithoutRedirects().DeleteJSON("/admin/events/wallets/apple", nil).AssertFound()
	client.Get(page).AssertProp("wallets.apple", false).AssertPropCount("tickets", 2)
}

func unzip(t testing.TB, data []byte) map[string][]byte {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	must(t, err)

	files := map[string][]byte{}
	for _, file := range archive.File {
		opened, err := file.Open()
		must(t, err)
		files[file.Name], err = io.ReadAll(opened)
		must(t, err)
	}

	return files
}

func TestTicketsGoInGoogleWallet(t *testing.T) {
	client := tests.New(t)
	enable(t, client.Context(), "events", nil)
	allowed := false
	fake := httpclienttest.New(client).PreventStrayRequests()
	fake.Respond("https://oauth2.googleapis.com/token", httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
		return httpclienttest.JSON(obj{"access_token": "granted"})
	}))
	fake.Respond("https://walletobjects.googleapis.com/*", httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
		if !allowed {
			return httpclienttest.JSON(obj{"error": obj{"message": "no"}}).WithStatus(403)
		}

		return httpclienttest.JSON(obj{"resources": []obj{}})
	}))

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	must(t, err)
	file, err := json.Marshal(obj{
		"type": "service_account", "client_email": "slate@example.iam.gserviceaccount.com",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
	})
	must(t, err)

	owner := signIn(client, models.RoleOwner)
	issuer := url.Values{"issuer": {"3388000000012345678"}}
	uploadKey(owner, "/admin/events/wallets/google", "key", []byte("{}"), issuer).AssertInvalid("key")
	uploadKey(owner, "/admin/events/wallets/google", "key", file, url.Values{"issuer": {"me"}}).AssertInvalid("issuer")
	uploadKey(owner, "/admin/events/wallets/google", "key", file, issuer).AssertInvalid("issuer")
	allowed = true
	uploadKey(owner, "/admin/events/wallets/google", "key", file, issuer).AssertFound()
	page := owner.Get("/admin/events/wallets").AssertProp("linked.google", true).AssertProp("linked.google_email", "slate@example.iam.gserviceaccount.com")
	if strings.Contains(page.Body, "PRIVATE KEY") {
		t.Error("the page shows the key")
	}

	event := addEvent(t, client, strings.Repeat("A very long name for a tournament ", 7), obj{"admission": "tickets", "address": strings.Repeat("1 Main Street, ", 30)})
	client.WithHeader("X-Inertia", "true").PostJSON("/book/"+text(event.Dates[0].ID), obj{"name": "Sam", "email": "sam@example.com", "quantity": 1})
	booking := bookings(t, client.Context())[0]

	link := client.WithoutRedirects().Get("/tickets/" + booking.Token + "/passes/" + text(booking.Tickets[0].ID) + "/google").AssertFound().Header.Get("Location")
	token, ok := strings.CutPrefix(link, "https://pay.google.com/gp/v/save/")
	if !ok || len(token) > 1800 {
		t.Fatalf("the link has %d characters: %s", len(token), link)
	}

	body, err := base64.RawURLEncoding.DecodeString(strings.Split(token, ".")[1])
	must(t, err)
	if !strings.Contains(string(body), booking.Tickets[0].Code) || !strings.Contains(string(body), "3388000000012345678.") {
		t.Errorf("the ticket says %s", body)
	}
}
