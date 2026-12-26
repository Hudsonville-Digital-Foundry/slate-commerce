package mailers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/httpclient"
	"go.laravel.com/mail"
)

const spentCredits = "Maximum credits exceeded"

// SendGridTransport sends through SendGrid's API.
type SendGridTransport struct {
	Key string
	// Marketing leaves out people who unsubscribed at SendGrid. Everyone else
	// gets their receipts and codes, whatever they unsubscribed from.
	Marketing bool
}

type sendGridAddress struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

type sendGridContent struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type sendGridAttachment struct {
	Content     string `json:"content"`
	Filename    string `json:"filename"`
	Type        string `json:"type,omitempty"`
	Disposition string `json:"disposition"`
	ContentID   string `json:"content_id,omitempty"`
}

type sendGridSwitch struct {
	Enable bool `json:"enable"`
}

type sendGridRecipients struct {
	To         []sendGridAddress `json:"to"`
	CC         []sendGridAddress `json:"cc,omitempty"`
	BCC        []sendGridAddress `json:"bcc,omitempty"`
	CustomArgs map[string]string `json:"custom_args,omitempty"`
}

type sendGridEmail struct {
	Personalizations []sendGridRecipients      `json:"personalizations"`
	From             sendGridAddress           `json:"from"`
	ReplyTo          []sendGridAddress         `json:"reply_to_list,omitempty"`
	Subject          string                    `json:"subject"`
	Content          []sendGridContent         `json:"content"`
	Attachments      []sendGridAttachment      `json:"attachments,omitempty"`
	Headers          map[string]string         `json:"headers,omitempty"`
	MailSettings     map[string]sendGridSwitch `json:"mail_settings,omitempty"`
	TrackingSettings map[string]sendGridSwitch `json:"tracking_settings"`
}

func (t SendGridTransport) Send(ctx context.Context, email *mail.Email) error {
	if t.Key == "" {
		return errors.New("sendgrid: there is no API key: set SENDGRID_API_KEY")
	}

	body, err := t.write(ctx, email)
	if err != nil {
		return err
	}

	res, err := httpclient.Token(t.Key).Timeout(30*time.Second).JSON(body).Post(ctx, "https://api.sendgrid.com/v3/mail/send")
	if err != nil {
		return fmt.Errorf("sendgrid: couldn't send the email: %w", err)
	}
	if res.Successful() {
		return nil
	}

	status, reason := res.Status, sendGridReason(res)
	// SendGrid says that the key is wrong when the plan's limit is reached...
	if strings.Contains(reason, spentCredits) {
		status = http.StatusTooManyRequests
	}

	return &mail.RejectedError{Provider: "SendGrid", Status: status, Err: fmt.Errorf("sendgrid: SendGrid rejected the email with HTTP %d: %s", res.Status, reason)}
}

func (t SendGridTransport) write(ctx context.Context, email *mail.Email) (sendGridEmail, error) {
	body := sendGridEmail{
		Personalizations: []sendGridRecipients{{
			To: sendGridAddresses(email.To), CC: sendGridAddresses(email.CC), BCC: sendGridAddresses(email.BCC), CustomArgs: email.Tags,
		}},
		From:    sendGridAddress{Email: email.From.Email, Name: email.From.Name},
		ReplyTo: sendGridAddresses(email.ReplyTo),
		Subject: email.Subject,
		Headers: email.Headers,
		// Without these, SendGrid may change links and add a pixel or a link of
		// its own to unsubscribe from everything, receipts included.
		TrackingSettings: map[string]sendGridSwitch{"click_tracking": {}, "open_tracking": {}, "subscription_tracking": {}},
	}

	if !t.Marketing {
		body.MailSettings = map[string]sendGridSwitch{"bypass_unsubscribe_management": {Enable: true}}
	}

	// SendGrid wants the plain text first.
	if email.Text != "" {
		body.Content = append(body.Content, sendGridContent{"text/plain", email.Text})
	}
	if email.HTML != "" {
		body.Content = append(body.Content, sendGridContent{"text/html", email.HTML})
	}

	size := 0
	for _, file := range email.Attachments {
		data, err := file.Read(ctx)
		if err != nil {
			return body, err
		}
		if size += len(data); size > mail.AttachmentLimit {
			return body, fmt.Errorf("sendgrid: the attachments are over %d MiB together", mail.AttachmentLimit>>20)
		}

		disposition := "attachment"
		if file.ContentID() != "" {
			disposition = "inline"
		}
		body.Attachments = append(body.Attachments, sendGridAttachment{
			Content: base64.StdEncoding.EncodeToString(data), Filename: file.Name(), Type: file.ContentType(),
			Disposition: disposition, ContentID: file.ContentID(),
		})
	}

	return body, nil
}

func sendGridAddresses(list []mail.Address) []sendGridAddress {
	addresses := make([]sendGridAddress, len(list))
	for i, address := range list {
		addresses[i] = sendGridAddress{Email: address.Email, Name: address.Name}
	}

	return addresses
}

func sendGridReason(res *httpclient.Response) string {
	var refusal struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(res.Body, &refusal) != nil || len(refusal.Errors) == 0 {
		return strings.TrimSpace(res.Text())
	}

	reasons := make([]string, len(refusal.Errors))
	for i, one := range refusal.Errors {
		reasons[i] = one.Message
	}

	return strings.Join(reasons, " ")
}
