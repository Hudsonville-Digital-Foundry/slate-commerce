# Settings on the server

What you change from day to day is in the admin. The settings on this page are in the file `.env`, in the `slate` folder on your server. After a change, run:

```shell
./slate restart
```

This starts Slate with the new settings next to the running one, and only switches over when it works.

## The store

| Setting | |
| :-- | :-- |
| `APP_NAME` | The store's name, which shoppers see, until you change it in the admin under [Stores](stores.md#your-first-store) |
| `APP_URL` | Slate's own address, such as `https://store.example.com`. Slate only answers to this one, its subdomains, and the addresses of your [other stores](stores.md). |
| `STORE_CURRENCY` | A three letter code, such as `USD`. Don't change it once you have products: prices aren't converted. |
| `STOREFRONT_URL` | Where your shop is, when [Slate doesn't host it](hosting.md#hosting-it-somewhere-else). This one is in the admin under **Settings**, then **Stores** too, and counts until you save the store there. |
| `STOREFRONT_SERVER` | The server that shows your shop at Slate's address, such as `http://storefront:4321`. See [Running it next to Slate](hosting.md#running-it-next-to-slate). |
| `APP_ENV` | `production` for a real store. Live payments and notifications from synced systems only work then, and test payments don't. |
| `APP_KEY` | Encrypts the keys and passwords of your modules in the database. If you lose it, you have to enter them again. Never share it. |

## Email

It's easier to [set up email in the admin](emails.md#sending-them), under **Settings**, then **Email**. What you save there counts instead of these:

| Setting | |
| :-- | :-- |
| `MAIL_MAILER` | `sendgrid`, `resend`, or `smtp` to send email, or `log` to only write it to the log |
| `SENDGRID_API_KEY` | Your key from SendGrid |
| `RESEND_API_KEY` | Your key from Resend |
| `MAIL_HOST`, `MAIL_PORT` | Your mail server, for `smtp`. The port is 587 if you leave it out. |
| `MAIL_USERNAME`, `MAIL_PASSWORD` | How Slate signs in to that server |
| `MAIL_ENCRYPTION` | `none` if that server is on your own network and can't encrypt |
| `MARKETING_SENDGRID_API_KEY` or `MARKETING_RESEND_API_KEY` | A key from a second account, if you want to [keep receipts apart from marketing](marketing.md#keeping-receipts-apart-from-marketing) |
| `MAIL_FROM_ADDRESS`, `MAIL_FROM_NAME` | Who the emails are from |

See [Emails](emails.md).

## The server

| Setting | |
| :-- | :-- |
| `SLATE_VERSION` | The version that runs. `./slate update` changes it. |
| `UPDATE_CHECK` | `false` if Slate shouldn't ask GitHub every day [whether a new version is out](updating.md#updating-from-the-admin) |
| `SLATE_DOMAIN` | The domain that Slate gets an HTTPS certificate for. With [several stores](stores.md), put a comma between their domains. |
| `COMPOSE_PROFILES` | `https` when Slate handles HTTPS, or `http` when another web server does. After the comma is the running copy, `blue` or `green`, which Slate changes itself. |
| `SLATE_PORT` | The port on `127.0.0.1` for that other web server. 8000 if you leave it out. |
| `DB_PASSWORD` | The database's password. It is set when the database is first made, so changing it here alone stops Slate from connecting. |
| `SESSION_LIFETIME` | After how many quiet minutes staff have to sign in again, unless they chose to stay signed in. 120 if you leave it out. |
| `LOG_LEVEL` | How much goes to the log: `debug`, `info`, `warn`, or `error` |

To change how the containers run, put it in a file called `compose.override.yaml`. An update replaces `compose.yaml` but leaves yours alone. Slate runs as `blue` or `green`, so set both. For example, to limit its memory:

```yaml
services:
  blue: &limits
    mem_limit: 1g
  green: *limits
```

If you run Slate [from source](install.md#from-source), you also need `DATABASE_URL`, and `TRUSTED_PROXIES` when a proxy handles HTTPS. [`.env.example`](../.env.example) lists everything.

## Images

You choose where product images and videos go in the admin, under [Image storage](images.md#using-a-bucket-and-a-cdn). If you set `AWS_BUCKET` and the other `AWS_` settings here before, they keep working until you save that page. See [Settings in `.env`](images.md#settings-in-env).

## Changing the address

To change where Slate is reached:

1. Make a [backup](updating.md#backups).
2. Point the new domain at the server.
3. In `.env`, change `APP_URL` and `SLATE_DOMAIN`, then run `./slate restart`.
4. Change the address of the webhooks at [Stripe](stripe.md), [PayPal](paypal.md), and [Square](square.md), and the redirect URI at [Lightspeed](sync.md#lightspeed-r-series).
5. If your shop is hosted elsewhere, give it the new address and build it again. In the WordPress plugin, it is under **Settings**, **Slate**.
