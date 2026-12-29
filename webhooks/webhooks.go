// Package webhooks sends events to addresses that staff register, signed the
// way Standard Webhooks (standardwebhooks.com) describes.
package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

const secretPrefix = "whsec_"

type Package struct{}

func (Package) Register(app *laravel.Registrar) error {
	laravel.Builder[outbox.Registry](app).AddSource(outbox.Source{Prefix: "webhook:", Listening: listening, Handle: deliver})

	return nil
}

// NewSecret makes a key that proves that a webhook came from Slate.
func NewSecret() string {
	key := make([]byte, 32)
	_, _ = rand.Read(key)

	return secretPrefix + base64.StdEncoding.EncodeToString(key)
}

// CheckURL refuses addresses that would let staff reach services inside the
// network Slate runs in.
func CheckURL(address string) error {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
		return errors.New("enter an address that starts with https://")
	}

	host := strings.ToLower(parsed.Hostname())
	if ip := net.ParseIP(host); host == "localhost" || ip != nil && !public(ip) {
		return errors.New("enter an address on the public internet")
	}

	return nil
}

// PublicOnly only connects to addresses on the internet. Unlike CheckURL, it
// also refuses names that turn out to point inside the network.
var PublicOnly = &http.Transport{
	DialContext: (&net.Dialer{
		Timeout: 5 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}

			if ip := net.ParseIP(host); ip == nil || !public(ip) {
				return fmt.Errorf("%s isn't on the public internet", host)
			}

			return nil
		},
	}).DialContext,
	TLSHandshakeTimeout: 5 * time.Second,
}

// reserved are ranges that Go counts as public, but that can lead back inside:
// private networks of providers and VPNs, test networks, and IPv6 addresses
// that stand for an IPv4 one.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("2002::/16"),
}

func public(ip net.IP) bool {
	address, ok := netip.AddrFromSlice(ip)
	if !ok || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}

	return !slices.ContainsFunc(reserved, func(p netip.Prefix) bool { return p.Contains(address.Unmap()) })
}

func listening(ctx context.Context, topic string) ([]string, error) {
	endpoints, err := model.Query[models.WebhookEndpoint]().WhereEq("active", true).OrderBy("id").Get(ctx)

	var names []string
	for _, endpoint := range endpoints {
		if slices.Contains(endpoint.Topics.V, topic) {
			names = append(names, strconv.FormatInt(endpoint.ID, 10))
		}
	}

	return names, err
}

func deliver(ctx context.Context, name string, event outbox.Event) error {
	id, err := strconv.ParseInt(name, 10, 64)
	if err != nil {
		return err
	}

	endpoint, err := model.Find[models.WebhookEndpoint](ctx, id)
	if err != nil {
		return err
	}

	if err := CheckURL(endpoint.URL); err != nil {
		return err
	}

	body, err := json.Marshal(event)
	if err != nil {
		return err
	}

	messageID := fmt.Sprintf("evt_%d", event.ID)
	timestamp := strconv.FormatInt(date.Now(ctx).Unix(), 10)

	signature, err := Sign(endpoint.Secret.Value, messageID, timestamp, body)
	if err != nil {
		return err
	}

	res, err := httpclient.Transport(PublicOnly).Timeout(10*time.Second).
		CheckRedirect(func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }).
		Header("webhook-id", messageID).
		Header("webhook-timestamp", timestamp).
		Header("webhook-signature", signature).
		Body(body, "application/json").
		Post(ctx, endpoint.URL)
	if err != nil {
		return err
	}

	if res.Status < 200 || res.Status > 299 {
		return fmt.Errorf("the endpoint answered with status %d", res.Status)
	}

	return nil
}

// Sign computes the webhook-signature header.
func Sign(secret, messageID, timestamp string, body []byte) (string, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, secretPrefix))
	if err != nil {
		return "", err
	}

	mac := hmac.New(sha256.New, key)
	fmt.Fprintf(mac, "%s.%s.%s", messageID, timestamp, body)

	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}
