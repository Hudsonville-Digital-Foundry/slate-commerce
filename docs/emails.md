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

## How they look

Your emails have the logo, colors, fonts, and corners of your [branding](website.md#branding-your-checkout). An order email also shows pictures of what someone bought, what it all came to, and where it's going. For the rest, open **Website**, then **Emails**:

1. Upload a **Logo for emails** if you'd like another one than your checkout has. It has to be a PNG or JPG, because Gmail and Outlook don't show SVG files. If your usual logo is an SVG, Slate makes a PNG of it when you upload it, so you don't have to.
2. Choose how big the logo is and where it goes, and whether products have pictures.
3. Fill in what goes **At the bottom of every email**, such as your address or your hours. Marketing emails leave it out, because they already have your postal address there, and so do emails to your staff.
4. Under **Your own words**, pick an email about an order. You can give it another heading, and add a message, such as how long you need to make things.

The preview changes along while you type. When it looks right, choose **Send it to** yourself, and open it on your phone and your computer. Then choose **Save**.

Every mail app does its own thing with emails, so don't expect them to match to the pixel. Apple Mail loads your fonts, but Gmail and Outlook use one of their own. If you have your own logo or colors, Slate asks mail apps to keep them in dark mode too. Most do, though Gmail and some others may darken them anyway.

## To your staff

Slate emails people an [invitation](staff.md#inviting-someone) when you add them, and a link when they forget their password. Everyone can also choose [alerts](staff.md#alerts) about new orders, low stock, repairs, and wholesale applications.

## Sending them

A new store only writes its emails to the log. Until you change that, customers get no receipts and can't sign in, and your staff get no invitations or alerts. Slate can send through [SendGrid](#sendgrid), [Resend](#resend), or [any mail server](#smtp). Pick the one you already use, and get it ready with the steps below. Then, in the admin:

1. Open **Settings**, then **Email**. Only owners see it, unless you give [a role of your own](staff.md#making-your-own-roles) the permission **Set up email**.
2. Choose your service under **Send with**, and paste its key.
3. Under **Emails come from**, fill in the address people see, such as `orders@example.com`. It has to be one that your service lets you send from.
4. Choose **Save**, then **Send me a test email**.

It works right away, without a restart. If the test doesn't go out, the page tells you what your service said about it. Slate keeps your key encrypted and never shows it again.

All your [stores](stores.md#emails) share this account, and each one can have an address of its own.

### SendGrid

1. In [SendGrid](https://sendgrid.com), open **Settings**, **Sender Authentication**, and authenticate the domain you send from.
2. Under **Settings**, **API Keys**, make a key. With restricted access, it only needs **Mail Send**.
3. In Slate, paste it under **Settings**, then **Email**.

Slate turns off SendGrid's own tracking of opens and clicks and its unsubscribe link for these emails, because marketing emails already have a link to unsubscribe. Slate uses SendGrid's global service, so a subuser in the EU region doesn't work yet.

### Resend

Create an account at [Resend](https://resend.com), confirm the domain you send from, and make an API key. Then paste it under **Email** in Slate.

### SMTP

Use this for the mail server of your host or your office, or for a service that isn't listed here. You'll find the server's name, your username, and your password in its settings, usually under SMTP. In Slate, choose **Another mail server (SMTP)** under **Email** and fill them in. The port is usually 587. Leave the username empty if your server doesn't ask for one.

The connection is always encrypted. Slate does that right away on port 465, and with STARTTLS on any other. If your mail server is on your own network and can't encrypt, tick **This server can't encrypt**.

Many hosting companies block ports 25, 465, and 587 on new servers. If Slate can't connect, ask yours to open one, or see if your mail service also listens on port 2525. SendGrid and Resend don't need any of that with an API key.

A mail server can't tell Slate about [bounces and complaints](marketing.md#bounces-and-complaints), so SendGrid or Resend is the better choice if you send marketing.

### In the settings on the server

You can also set up email in [`.env`](configuration.md#email), which is how it worked before Slate had an **Email** page. If you did it that way, everything keeps working and you don't have to change anything.

Once you save the form under **Email**, Slate uses that instead and ignores those lines in `.env`. You don't have to look up your key again if you stay with the same service, because Slate takes it along. To go back, choose **Use the server's settings**, which is only there if your server has some. The [second account for marketing](marketing.md#keeping-receipts-apart-from-marketing) has a form of its own and works the same way.

> [!WARNING]
> Versions of Slate from before the **Email** page only read `.env`. If you [go back to one](updating.md#going-back), put your settings there too, or your emails only go to the log.

## If an email can't be sent

Slate tries again, seven more times over about 35 hours. Each alert goes to each person separately, so one wrong address doesn't hold up everyone else's. Only a code to sign in isn't sent again: the shopper sees that it didn't work and can ask for another. Emails that still wait or have failed are listed under **API and webhooks**, in **Events that haven't arrived**, with the reason. After you fix the cause, choose **Try now**.

Someone who unsubscribes from your [marketing emails](marketing.md#unsubscribing) still gets all of these. SendGrid and Resend are stricter: after a spam complaint, or when an address doesn't exist, they stop every email to that address. See [Bounces and complaints](marketing.md#bounces-and-complaints) for how to lift that.

## Changing the text

There is no setting for it. The emails are HTML files in [`resources/views/mails`](../resources/views/mails). If you change them, you have to [build Slate yourself](install.md#from-source).
