# Emails

Slate writes to your customers about their orders, and to your staff about their work.

## To customers

Slate emails a customer about an online order:

| When | Subject |
| :-- | :-- |
| The payment is confirmed | Order 1001 is confirmed |
| You send items, for each parcel | Order 1001 is on its way |
| You refund some or all of it | Refund for order 1001 |
| They order now and [pay later](wholesale.md#paying-later), or you enter an order for them | Order 1001 is confirmed |
| You remind them of one that they have to pay | Order 1001 hasn't been paid yet |
| That order is paid | We received your payment for order 1001 |

Each links to the page where the customer follows the order. Nobody is emailed about sales in person, imported orders, or orders from systems you sync with.

Someone who [signs in to your shop](customers.md#accounts) gets one more, with the code they need: "123456 is your code for Your store".

A customer who leaves a device with you for a [repair](repairs.md) gets an email when you take it in, when there is an estimate, and when it is ready.

To remind shoppers of a cart that they left behind, or to write to many customers at once, see [Marketing emails](marketing.md).

With [several stores](stores.md#emails), each email carries the name of its own store.

## To your staff

Slate emails people an [invitation](staff.md#inviting-someone) when you add them, and a link when they forget their password. Everyone can also choose [alerts](staff.md#alerts) about new orders, low stock, repairs, and wholesale applications.

## Sending them

A new store only writes its emails to the log. Until you change that, customers get no receipts and can't sign in, and your staff get no invitations or alerts. Slate can send through [SendGrid](#sendgrid), [Resend](#resend), or [any mail server](#smtp). Pick the one you already use, and add its lines to [Slate's settings](configuration.md), together with who your emails are from:

```ini
MAIL_FROM_ADDRESS=orders@example.com
MAIL_FROM_NAME="Your store"
```

Then restart Slate with `./slate restart`, and place a test order with your own email address.

### SendGrid

1. In [SendGrid](https://sendgrid.com), open **Settings**, **Sender Authentication**, and authenticate the domain you send from.
2. Under **Settings**, **API Keys**, make a key. With restricted access, it only needs **Mail Send**.
3. Set these:

   ```ini
   MAIL_MAILER=sendgrid
   SENDGRID_API_KEY=SG....
   ```

Slate turns off SendGrid's own tracking of opens and clicks and its unsubscribe link for these emails, because marketing emails already have a link to unsubscribe. Slate uses SendGrid's global service, so a subuser in the EU region doesn't work yet.

### Resend

Create an account at [Resend](https://resend.com), confirm the domain you send from, and make an API key. Then set these:

```ini
MAIL_MAILER=resend
RESEND_API_KEY=re_...
```

### SMTP

Use this for the mail server of your host or your office, or for a service that isn't listed here. You'll find the server's name, your username, and your password in its settings, usually under SMTP:

```ini
MAIL_MAILER=smtp
MAIL_HOST=smtp.example.com
MAIL_PORT=587
MAIL_USERNAME=orders@example.com
MAIL_PASSWORD='your password'
```

Keep the single quotes, so that characters such as `$` and `#` in the password stay as they are. Leave the username and password out if your server doesn't ask for them.

The connection is always encrypted. Slate does that right away on port 465, and with STARTTLS on any other. If your mail server is on your own network and can't encrypt, set `MAIL_ENCRYPTION=none`.

Many hosting companies block ports 25, 465, and 587 on new servers. If Slate can't connect, ask yours to open one, or see if your mail service also listens on port 2525. SendGrid and Resend don't need any of that with an API key.

A mail server can't tell Slate about [bounces and complaints](marketing.md#bounces-and-complaints), so SendGrid or Resend is the better choice if you send marketing.

## If an email can't be sent

Slate tries again, seven more times over about 35 hours. Each alert goes to each person separately, so one wrong address doesn't hold up everyone else's. Only a code to sign in isn't sent again: the shopper sees that it didn't work and can ask for another. Emails that still wait or have failed are listed under **API and webhooks**, in **Events that haven't arrived**, with the reason. After you fix the cause, choose **Try now**.

Someone who unsubscribes from your [marketing emails](marketing.md#unsubscribing) still gets all of these. SendGrid and Resend are stricter: after a spam complaint, or when an address doesn't exist, they stop every email to that address. See [Bounces and complaints](marketing.md#bounces-and-complaints) for how to lift that.

## Changing the text

There is no setting for it. The emails are HTML files in [`resources/views/mails`](../resources/views/mails). If you change them, you have to [build Slate yourself](install.md#from-source).
