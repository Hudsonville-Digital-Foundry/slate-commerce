package mailers

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	netsmtp "net/smtp"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/mail"

	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
)

const (
	smtpTimeout = time.Minute
	// smtpsPort is the one where encryption starts right away.
	smtpsPort = 465
)

// SMTPTransport sends through a mail server.
type SMTPTransport struct {
	Host               string
	Port               int
	Username, Password string
	// Unencrypted is for a server on the same machine or network.
	Unencrypted bool
	// RootCAs are who may vouch for the server. Nil means the usual ones.
	RootCAs *x509.CertPool
}

func (t SMTPTransport) Send(ctx context.Context, email *mail.Email) error {
	if t.Host == "" {
		return errors.New("smtp: there is no mail server: set MAIL_HOST")
	}
	// This doesn't go through the HTTP client, which stops everything else.
	if pause.On(ctx) {
		return pause.Err
	}

	message, err := email.MIME(ctx)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, smtpTimeout)
	defer cancel()

	client, err := t.connect(ctx, email.From.Email)
	if err != nil {
		return fmt.Errorf("smtp: couldn't connect to %s: %w", t.Host, busyOr(err))
	}
	defer func() { _ = client.Close() }()

	if err := deliver(client, email, message); err != nil {
		return refused(err)
	}

	// The server has the email, so nothing after this may send it again...
	_ = client.Quit()

	return nil
}

// connect opens a connection that is ready for an email. It ends with ctx.
func (t SMTPTransport) connect(ctx context.Context, from string) (*netsmtp.Client, error) {
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", net.JoinHostPort(t.Host, strconv.Itoa(t.Port)))
	if err != nil {
		return nil, err
	}
	context.AfterFunc(ctx, func() { _ = conn.Close() })

	secure := &tls.Config{ServerName: t.Host, RootCAs: t.RootCAs}
	if t.Port == smtpsPort && !t.Unencrypted {
		conn = tls.Client(conn, secure)
	}

	client, err := netsmtp.NewClient(conn, t.Host)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}

	if err := t.greet(client, secure, from); err != nil {
		_ = client.Close()
		return nil, err
	}

	return client, nil
}

func (t SMTPTransport) greet(client *netsmtp.Client, secure *tls.Config, from string) error {
	_, domain, _ := strings.Cut(from, "@")
	if err := client.Hello(domain); err != nil {
		return err
	}

	if _, encrypted := client.TLSConnectionState(); !encrypted && !t.Unencrypted {
		if offered, _ := client.Extension("STARTTLS"); !offered {
			return errors.New("the server doesn't offer encryption: try port 465, or set MAIL_ENCRYPTION to none if it is on your own network")
		}
		if err := client.StartTLS(secure); err != nil {
			return err
		}
	}

	if t.Username == "" {
		return nil
	}

	return client.Auth(t.auth(client))
}

func (t SMTPTransport) auth(client *netsmtp.Client) netsmtp.Auth {
	_, offered := client.Extension("AUTH")
	if ways := strings.Fields(strings.ToUpper(offered)); slices.Contains(ways, "LOGIN") && !slices.Contains(ways, "PLAIN") {
		return login{t}
	}

	return plain{t}
}

// plain and login send the password as it is. That is fine here, because the
// connection is encrypted unless the owner chose otherwise.
type plain struct{ SMTPTransport }

func (p plain) Start(*netsmtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + p.Username + "\x00" + p.Password), nil
}

func (plain) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("the server asked for more than a password")
	}

	return nil, nil
}

type login struct{ SMTPTransport }

func (login) Start(*netsmtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }

func (l login) Next(question []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if strings.HasPrefix(strings.ToLower(string(question)), "user") {
		return []byte(l.Username), nil
	}

	return []byte(l.Password), nil
}

func deliver(client *netsmtp.Client, email *mail.Email, message []byte) error {
	if err := client.Mail(email.From.Email); err != nil {
		return err
	}
	for _, to := range slices.Concat(email.To, email.CC, email.BCC) {
		if err := client.Rcpt(to.Email); err != nil {
			return err
		}
	}

	body, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := body.Write(message); err != nil {
		return err
	}

	return body.Close()
}

// refused tells apart an email that the server doesn't want from one that it
// may take later, in the HTTP statuses that the rest of Slate knows.
func refused(err error) error {
	if busy := busyOr(err); busy != err {
		return busy
	}

	answer, ok := errors.AsType[*textproto.Error](err)
	// 530 asks to sign in first, which is about the settings and not the email.
	if !ok || answer.Code < 500 || answer.Code == 530 {
		return fmt.Errorf("smtp: couldn't send the email: %w", err)
	}

	return rejected(http.StatusUnprocessableEntity, err)
}

// busyOr recognizes a server that wants fewer emails, or has had its limit for
// today. A full mailbox is only about one recipient.
func busyOr(err error) error {
	answer, ok := errors.AsType[*textproto.Error](err)
	if !ok {
		return err
	}

	switch {
	case answer.Code == 421, answer.Code == 454,
		answer.Code == 452 && !strings.Contains(answer.Msg, "4.2.2"),
		strings.Contains(answer.Msg, "5.4.5"), strings.Contains(answer.Msg, spentCredits):
		return rejected(http.StatusTooManyRequests, err)
	}

	return err
}

func rejected(status int, err error) error {
	return &mail.RejectedError{Provider: "The mail server", Status: status, Err: fmt.Errorf("smtp: the mail server rejected the email: %w", err)}
}
