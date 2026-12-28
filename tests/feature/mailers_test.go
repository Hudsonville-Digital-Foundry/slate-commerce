package feature_test

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"

	"github.com/hudsonville-digital-foundry/slate-commerce/mailers"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

var receipt = mail.Message{
	From: mail.Addr("orders@example.com", "Corner Shop"), ReplyTo: []mail.Address{mail.Addr("help@example.com")},
	Subject: "Thänks", HTML: "<p>Hello</p>", Text: "Hello",
}

func TestSendGridSendsEmail(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "sendgrid", "SENDGRID_API_KEY": "SG.1", "MARKETING_SENDGRID_API_KEY": ""})).Freeze()
	ctx := client.Context()
	answer := httpclienttest.JSON(nil).WithStatus(202)
	fake := httpclienttest.New(client).PreventStrayRequests().
		Respond("api.sendgrid.com/v3/mail/send", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer { return answer }))

	must(t, mail.To(mail.Addr("robin@example.com", "Robin")).Send(ctx, receipt))

	sent := fake.Sent()[0]
	if got := sent.Header.Get("Authorization"); got != "Bearer SG.1" {
		t.Errorf("signed in with %q", got)
	}
	body := string(sent.Body)
	for _, want := range []string{
		`"to":[{"email":"robin@example.com","name":"Robin"}]`,
		`"from":{"email":"orders@example.com","name":"Corner Shop"}`,
		`"reply_to_list":[{"email":"help@example.com"}]`,
		`"content":[{"type":"text/plain","value":"Hello"},{"type":"text/html"`,
		`"click_tracking":{"enable":false}`, `"subscription_tracking":{"enable":false}`,
		`"bypass_unsubscribe_management":{"enable":true}`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("%s isn't in %s", want, body)
		}
	}

	// Marketing leaves alone who unsubscribed at SendGrid...
	subscribers(t, ctx, "a@example.com")
	made := campaign(t, ctx)
	must(t, marketing.Schedule(ctx, made.ID, nil))
	answer = httpclienttest.JSON(obj{"errors": []obj{{"message": "Maximum credits exceeded"}}}).WithStatus(401)
	work(t, client, 0)
	if last := string(fake.Sent()[1].Body); strings.Contains(last, "bypass") || !strings.Contains(last, "List-Unsubscribe") {
		t.Errorf("marketing: %s", last)
	}

	// ...and waits when the plan's limit is reached
	client.AssertDatabaseHas("marketing_messages", db.Values{"email": "a@example.com", "status": "queued", "attempts": 0})
	answer = httpclienttest.JSON(nil).WithStatus(202)
	work(t, client, 2*time.Minute)
	client.AssertDatabaseHas("marketing_messages", db.Values{"email": "a@example.com", "status": "sent"})

	answer = httpclienttest.JSON(obj{"errors": []obj{{"message": "The from address isn't verified."}}}).WithStatus(403)
	err := mail.To(mail.Addr("robin@example.com")).Send(ctx, receipt)
	if rejected, ok := errors.AsType[*mail.RejectedError](err); !ok || !rejected.Permanent() || !strings.Contains(err.Error(), "isn't verified") {
		t.Errorf("got %v", err)
	}
}

func TestMarketingCanUseASecondSendGridAccount(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"MAIL_MAILER": "resend", "RESEND_API_KEY": "re_1", "MARKETING_RESEND_API_KEY": "", "MARKETING_SENDGRID_API_KEY": "SG.2",
	})).Freeze()
	ctx := client.Context()
	fake := httpclienttest.New(client).PreventStrayRequests().Respond("api.sendgrid.com/*", httpclienttest.JSON(nil).WithStatus(202))
	subscribers(t, ctx, "a@example.com")
	made := campaign(t, ctx)
	marketingSettings(t, ctx, db.Values{"sender": "hello@news.example.com"})
	must(t, marketing.Schedule(ctx, made.ID, nil))
	work(t, client, 0)

	if sent := fake.Sent(); len(sent) != 1 || sent[0].Header.Get("Authorization") != "Bearer SG.2" {
		t.Fatalf("sent %d", len(sent))
	}

	signIn(client, models.RoleManager).Get("/admin/marketing").
		AssertProp("webhooks.0.service", "resend").AssertProp("webhooks.1.service", "sendgrid").AssertProp("own_account", true)
}

func TestSendGridReportsBounces(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "sendgrid", "SENDGRID_API_KEY": "SG.1", "MARKETING_SENDGRID_API_KEY": "", "MARKETING_RESEND_API_KEY": ""})).Freeze()
	ctx := client.Context()
	subscribers(t, ctx, "a@example.com", "b@example.com", "c@example.com", "d@example.com")

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(t, err)
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	must(t, err)

	const events = `[
		{"event":"bounce","type":"bounce","email":"a@example.com","reason":"500 unknown recipient"},
		{"event":"bounce","type":"blocked","email":"b@example.com"},
		{"event":"dropped","reason":"Unsubscribed Address","email":"b@example.com"},
		{"event":"spamreport","email":"C@example.com"},
		{"event":"dropped","reason":"Bounced Address","email":"d@example.com"},
		{"event":"delivered","email":"b@example.com"}]`
	tell := func(at time.Time, signed, body string) int {
		stamp := strconv.FormatInt(at.Unix(), 10)
		hash := sha256.Sum256([]byte(stamp + signed))
		signature, err := ecdsa.SignASN1(rand.Reader, key, hash[:])
		must(t, err)

		return client.WithHeader("X-Twilio-Email-Event-Webhook-Timestamp", stamp).
			WithHeader("X-Twilio-Email-Event-Webhook-Signature", base64.StdEncoding.EncodeToString(signature)).
			PostJSON("/api/webhooks/email/sendgrid", json.RawMessage(body)).Status
	}
	now := date.Now(ctx)
	// The client sends the JSON without spaces...
	compact, err := json.Marshal(json.RawMessage(events))
	must(t, err)
	body := string(compact)

	// The secret of another service doesn't count
	manager := signIn(client.NewBrowser(), models.RoleManager)
	manager.PutJSON("/admin/marketing/webhook", obj{"webhook_secret": "whsec_b3RoZXI="}).AssertRedirectContains("")
	manager.Get("/admin/marketing").AssertProp("webhooks.0.service", "sendgrid").AssertProp("webhooks.0.ready", false).
		AssertProp("webhooks.0.url", "http://localhost:8000/api/webhooks/email/sendgrid")
	if status := tell(now, body, body); status != 404 {
		t.Fatalf("without a key: %d", status)
	}

	manager.PutJSON("/admin/marketing/webhook", obj{"webhook_secret": base64.StdEncoding.EncodeToString(public)}).AssertRedirectContains("")
	manager.Get("/admin/marketing").AssertProp("webhooks.0.ready", true)

	if status := tell(now, `[]`, body); status != 400 {
		t.Fatalf("a forged webhook: %d", status)
	}
	if status := tell(now.Add(-48*time.Hour), body, body); status != 400 {
		t.Fatalf("an old webhook: %d", status)
	}
	client.AssertDatabaseEmpty("email_suppressions")

	if status := tell(now, body, body); status != 204 {
		t.Fatalf("got %d", status)
	}
	client.AssertDatabaseHas("email_suppressions", db.Values{"email": "a@example.com", "reason": "bounced"})
	client.AssertDatabaseHas("email_suppressions", db.Values{"email": "c@example.com", "reason": "complained"})
	client.AssertDatabaseHas("email_suppressions", db.Values{"email": "d@example.com", "reason": "bounced"})
	client.AssertDatabaseMissing("email_suppressions", db.Values{"email": "b@example.com"})
}

func TestAMailServerSendsEmail(t *testing.T) {
	server := newMailServer(t)
	client := tests.New(t, laraveltest.FakeDisk("local"), laraveltest.Env(map[string]string{
		"MAIL_MAILER": "smtp", "MAIL_HOST": "127.0.0.1", "MAIL_PORT": strconv.Itoa(server.port), "MAIL_ENCRYPTION": "none",
		"MAIL_USERNAME": "shop", "MAIL_PASSWORD": "p$ss",
	}))
	ctx := client.Context()
	send := func() error {
		return mail.To(mail.Addr("robin@example.com")).BCC(mail.Addr("copy@example.com")).Send(ctx, receipt)
	}

	for _, ways := range []string{"PLAIN LOGIN", "LOGIN"} {
		server.ways = ways
		must(t, send())
	}
	if len(server.received) != 2 {
		t.Fatalf("received %d", len(server.received))
	}
	for _, got := range server.received {
		if got.user != "shop" || got.password != "p$ss" || got.from != "orders@example.com" || strings.Join(got.to, " ") != "robin@example.com copy@example.com" {
			t.Errorf("got %+v", got)
		}
		if !strings.Contains(got.data, "Reply-To: ") || strings.Contains(got.data, "copy@example.com") {
			t.Errorf("got %s", got.data)
		}
	}

	for _, refusal := range []struct {
		answer    string
		permanent bool
		status    int
	}{
		{"550 5.1.1 No such user", true, 422},
		{"550 5.4.5 Daily sending limit exceeded", false, 429},
		{"421 4.7.0 Too many connections", false, 429},
		{"451 4.7.1 Greylisted, try again later", false, 0},
		{"452 4.2.2 Mailbox full", false, 0},
	} {
		server.refusal = refusal.answer
		err := send()
		rejected, ok := errors.AsType[*mail.RejectedError](err)
		if err == nil || ok != (refusal.status != 0) || ok && (rejected.Status != refusal.status || rejected.Permanent() != refusal.permanent) {
			t.Errorf("%s: %v", refusal.answer, err)
		}
	}
	server.refusal = ""

	client.Command("pause").AssertSuccessful()
	if err := send(); !errors.Is(err, pause.Err) {
		t.Errorf("paused: %v", err)
	}
	if len(server.received) != 2 {
		t.Error("a paused store sent an email")
	}

	signIn(client, models.RoleManager).Get("/admin/marketing").AssertPropCount("webhooks", 0)
}

func TestAMailServerHasToEncrypt(t *testing.T) {
	server := newMailServer(t)
	ctx := tests.New(t, laraveltest.FakeDisk("local")).Context()
	email := &mail.Email{ID: "1", From: receipt.From, To: []mail.Address{mail.Addr("robin@example.com")}, Subject: "Hi", Text: "Hi"}
	transport := mailers.SMTPTransport{Host: "127.0.0.1", Port: server.port, Username: "shop", Password: "secret"}

	if err := transport.Send(ctx, email); err == nil || !strings.Contains(err.Error(), "switch encryption off") {
		t.Errorf("without encryption: %v", err)
	}

	server.offerTLS()
	if err := transport.Send(ctx, email); err == nil {
		t.Error("sent to a server that nobody vouches for")
	}
	if len(server.received) != 0 || server.heardPassword {
		t.Fatal("something reached the server")
	}

	transport.RootCAs = server.roots
	must(t, transport.Send(ctx, email))
	if len(server.received) != 1 || !server.received[0].encrypted {
		t.Errorf("got %+v", server.received)
	}

	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if err := transport.Send(stopped, email); err == nil {
		t.Error("sent after it was stopped")
	}
}

type receivedEmail struct {
	user, password, from, data string
	to                         []string
	encrypted                  bool
}

// mailServer is a small mail server. It handles one connection at a time.
type mailServer struct {
	port          int
	ways, refusal string
	certificate   *tls.Config
	roots         *x509.CertPool
	received      []receivedEmail
	heardPassword bool
}

func newMailServer(t *testing.T) *mailServer {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	server := &mailServer{port: listener.Addr().(*net.TCPAddr).Port, ways: "PLAIN"}

	var done sync.WaitGroup
	done.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			server.serve(conn)
			_ = conn.Close()
		}
	})
	t.Cleanup(func() { _ = listener.Close(); done.Wait() })

	return server
}

func (s *mailServer) offerTLS() {
	borrowed := httptest.NewTLSServer(nil)
	defer borrowed.Close()
	s.certificate = &tls.Config{Certificates: borrowed.TLS.Certificates}
	s.roots = x509.NewCertPool()
	s.roots.AddCert(borrowed.Certificate())
}

func (s *mailServer) serve(conn net.Conn) {
	in, email := bufio.NewReader(conn), receivedEmail{}
	say := func(line string) { fmt.Fprintf(conn, "%s\r\n", line) }
	hear := func() string {
		line, _ := in.ReadString('\n')

		return strings.TrimRight(line, "\r\n")
	}
	decode := func(text string) string {
		decoded, _ := base64.StdEncoding.DecodeString(text)

		return string(decoded)
	}

	say("220 ready")
	for {
		line := hear()
		command, rest, _ := strings.Cut(line, " ")
		switch strings.ToUpper(command) {
		case "":
			return
		case "EHLO":
			say("250-hello")
			if s.certificate != nil && !email.encrypted {
				say("250-STARTTLS")
			}
			say("250 AUTH " + s.ways)
		case "STARTTLS":
			say("220 go ahead")
			conn = tls.Server(conn, s.certificate)
			in, email.encrypted = bufio.NewReader(conn), true
		case "AUTH":
			s.heardPassword = true
			if way, first, _ := strings.Cut(rest, " "); way == "PLAIN" {
				parts := strings.Split(decode(first), "\x00")
				email.user, email.password = parts[1], parts[2]
			} else {
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Username:")))
				email.user = decode(hear())
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Password:")))
				email.password = decode(hear())
			}
			say("235 welcome")
		case "MAIL":
			email.from = strings.Trim(strings.Fields(strings.TrimPrefix(rest, "FROM:"))[0], "<>")
			say("250 ok")
		case "RCPT":
			if s.refusal != "" {
				say(s.refusal)
				continue
			}
			email.to = append(email.to, strings.Trim(strings.TrimPrefix(rest, "TO:"), "<>"))
			say("250 ok")
		case "DATA":
			say("354 go ahead")
			for line := hear(); line != "."; line = hear() {
				email.data += line + "\n"
			}
			s.received = append(s.received, email)
			say("250 taken")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("500 what?")
		}
	}
}
