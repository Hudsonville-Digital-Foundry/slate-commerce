// Package wallet makes tickets for Apple Wallet and Google Wallet, with the
// accounts of the store that hosts the event.
package wallet

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"embed"
	"encoding/asn1"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/smallstep/pkcs7"
	"go.laravel.com/date"
	"go.laravel.com/httpclient"
)

//go:embed icons
var icons embed.FS

// passTypeOID is where Apple's certificates have the pass type identifier.
var passTypeOID = asn1.ObjectIdentifier{0, 9, 2342, 19200300, 100, 1, 1}

// Problem is something about an account that staff have to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Pass is what a ticket says in a wallet.
type Pass struct {
	// ID tells passes apart. It never changes for a ticket.
	ID    string
	Code  string
	Store string
	// EventID and Event name the date that the ticket is for.
	EventID  string
	Event    string
	Name     string
	Place    string
	Address  string
	StartsAt time.Time
	EndsAt   *time.Time
	// Number says which ticket of a group it is, such as "2 of 4".
	Number string
}

// Apple signs passes for Apple Wallet.
type Apple struct {
	Key         *rsa.PrivateKey
	Certificate *x509.Certificate
	// Issuer is Apple's certificate that signed Certificate.
	Issuer   *x509.Certificate
	PassType string
	Team     string
}

// NewAppleKey makes the key that Apple signs a certificate for, as PEM.
func NewAppleKey() (string, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", err
	}

	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", err
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), nil
}

// AppleRequest is the file to upload to Apple, which asks for a certificate.
func AppleRequest(key, name string) ([]byte, error) {
	private, err := readKey(key)
	if err != nil {
		return nil, err
	}

	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: name}, SignatureAlgorithm: x509.SHA256WithRSA,
	}, private)
	if err != nil {
		return nil, err
	}

	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}), nil
}

func readKey(text string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return nil, errors.New("wallet: the key isn't PEM")
	}

	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}

	private, ok := key.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("wallet: the key isn't an RSA key")
	}

	return private, nil
}

// ReadCertificate reads a certificate as Apple's website gives it, or as PEM.
func ReadCertificate(data []byte) (*x509.Certificate, error) {
	if block, _ := pem.Decode(data); block != nil {
		data = block.Bytes
	}

	return x509.ParseCertificate(data)
}

// PassTypeOf is the pass type identifier that a certificate is for, or empty.
func PassTypeOf(certificate *x509.Certificate) string {
	for _, name := range certificate.Subject.Names {
		if text, ok := name.Value.(string); ok && name.Type.Equal(passTypeOID) {
			return text
		}
	}

	return ""
}

func toPEM(certificate *x509.Certificate) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Raw}))
}

// OpenApple reads a stored account and refuses one that Apple Wallet would.
func OpenApple(ctx context.Context, key, certificate, issuer string) (*Apple, error) {
	private, err := readKey(key)
	if err != nil {
		return nil, err
	}

	cert, err := ReadCertificate([]byte(certificate))
	if err != nil {
		return nil, &Problem{"certificate", "This isn't a certificate. Choose the file that you downloaded from Apple, which is usually called pass.cer."}
	}

	apple := &Apple{Key: private, Certificate: cert, PassType: PassTypeOf(cert)}
	if len(cert.Subject.OrganizationalUnit) > 0 {
		apple.Team = cert.Subject.OrganizationalUnit[0]
	}

	switch {
	case !strings.HasPrefix(apple.PassType, "pass.") || apple.Team == "":
		return nil, &Problem{"certificate", "This certificate isn't for passes. Make one for a Pass Type ID at Apple."}
	case !private.PublicKey.Equal(cert.PublicKey):
		return nil, &Problem{"certificate", "This certificate was made with another request. Make a new one with the request from this page."}
	case !cert.NotAfter.After(date.Now(ctx)):
		return nil, &Problem{"certificate", "This certificate has expired. Make a new one at Apple."}
	}

	if issuer != "" {
		if apple.Issuer, err = ReadCertificate([]byte(issuer)); err != nil {
			return nil, err
		}
		if err := cert.CheckSignatureFrom(apple.Issuer); err != nil {
			return nil, &Problem{"certificate", "Apple's own certificate doesn't match this one. Make a new one at Apple."}
		}
	}

	return apple, nil
}

// ConnectApple checks a certificate from Apple against our key, and gets the
// one of Apple that signed it. It returns both as PEM.
func ConnectApple(ctx context.Context, key string, data []byte) (certificate, issuer string, err error) {
	apple, err := OpenApple(ctx, key, string(data), "")
	if err != nil {
		return "", "", err
	}
	certificate = toPEM(apple.Certificate)

	for _, address := range apple.Certificate.IssuingCertificateURL {
		// The certificate is a file that someone uploaded, so it can't send us just anywhere...
		u, err := url.Parse(address)
		if err != nil || !strings.HasSuffix(u.Hostname(), ".apple.com") {
			continue
		}
		u.Scheme, u.Host = "https", u.Hostname()

		res, err := httpclient.Timeout(20*time.Second).Get(ctx, u.String())
		if err != nil || !res.Successful() {
			continue
		}

		signer, err := ReadCertificate([]byte(res.Text()))
		if err != nil {
			continue
		}

		issuer = toPEM(signer)
		if _, err := OpenApple(ctx, key, certificate, issuer); err != nil {
			return "", "", err
		}

		return certificate, issuer, nil
	}

	return "", "", &Problem{"certificate", "We couldn't get the certificate from Apple that belongs to this one. Try again in a while."}
}

type field struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Value     string `json:"value"`
	DateStyle string `json:"dateStyle,omitempty"`
	TimeStyle string `json:"timeStyle,omitempty"`
	// IgnoresTimeZone would show the hour where the event is.
	IgnoresTimeZone bool `json:"ignoresTimeZone,omitempty"`
}

// Sign makes the file that Apple Wallet opens.
func (a *Apple) Sign(p Pass) ([]byte, error) {
	secondary := []field{}
	if p.Place != "" {
		secondary = append(secondary, field{Key: "place", Label: "WHERE", Value: p.Place})
	}
	auxiliary := []field{{Key: "name", Label: "NAME", Value: p.Name}}
	if p.Number != "" {
		auxiliary = append(auxiliary, field{Key: "number", Label: "TICKET", Value: p.Number})
	}
	back := []field{}
	if p.Address != "" {
		back = append(back, field{Key: "address", Label: "Address", Value: p.Address})
	}

	expires := p.StartsAt.Add(24 * time.Hour)
	if p.EndsAt != nil {
		expires = p.EndsAt.Add(24 * time.Hour)
	}

	body, err := json.Marshal(map[string]any{
		"formatVersion": 1, "passTypeIdentifier": a.PassType, "teamIdentifier": a.Team, "serialNumber": p.ID,
		"organizationName": p.Store, "logoText": p.Store, "description": "Ticket for " + p.Event,
		"relevantDate": p.StartsAt.Format(time.RFC3339), "expirationDate": expires.Format(time.RFC3339),
		"foregroundColor": "rgb(255, 255, 255)", "labelColor": "rgb(200, 208, 212)", "backgroundColor": "rgb(32, 40, 44)",
		"barcodes": []map[string]string{{"format": "PKBarcodeFormatQR", "message": p.Code, "messageEncoding": "iso-8859-1", "altText": p.Code}},
		"eventTicket": map[string]any{
			"headerFields": []field{{
				Key: "when", Label: "WHEN", Value: p.StartsAt.Format(time.RFC3339), DateStyle: "PKDateStyleShort", TimeStyle: "PKDateStyleShort", IgnoresTimeZone: true,
			}},
			"primaryFields":   []field{{Key: "event", Label: "EVENT", Value: p.Event}},
			"secondaryFields": secondary, "auxiliaryFields": auxiliary, "backFields": back,
		},
	})
	if err != nil {
		return nil, err
	}

	files := map[string][]byte{"pass.json": body}
	for _, name := range []string{"icon.png", "icon@2x.png", "icon@3x.png"} {
		if files[name], err = icons.ReadFile("icons/" + name); err != nil {
			return nil, err
		}
	}

	return a.pack(files)
}

func (a *Apple) pack(files map[string][]byte) ([]byte, error) {
	manifest := map[string]string{}
	for name, data := range files {
		sum := sha1.Sum(data)
		manifest[name] = hex.EncodeToString(sum[:])
	}

	var err error
	if files["manifest.json"], err = json.Marshal(manifest); err != nil {
		return nil, err
	}
	if files["signature"], err = a.sign(files["manifest.json"]); err != nil {
		return nil, err
	}

	var packed bytes.Buffer
	archive := zip.NewWriter(&packed)
	for name, data := range files {
		w, err := archive.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}

	if err := archive.Close(); err != nil {
		return nil, err
	}

	return packed.Bytes(), nil
}

func (a *Apple) sign(manifest []byte) ([]byte, error) {
	signed, err := pkcs7.NewSignedData(manifest)
	if err != nil {
		return nil, err
	}

	signed.SetDigestAlgorithm(pkcs7.OIDDigestAlgorithmSHA256)
	if err := signed.AddSignerChain(a.Certificate, a.Key, []*x509.Certificate{a.Issuer}, pkcs7.SignerInfoConfig{}); err != nil {
		return nil, err
	}
	signed.Detach()

	return signed.Finish()
}
