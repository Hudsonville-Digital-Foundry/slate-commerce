# Settings on the server

What you change from day to day is in the admin. The settings on this page are in the file `.env`, in the `slate` folder on your server. After a change, run:

```shell
./slate restart
```

## The store

| Setting | |
| :-- | :-- |
| `APP_NAME` | The store's name, which shoppers see |
| `APP_URL` | Slate's own address, such as `https://store.example.com`. Slate only answers to this one and its subdomains. |
| `STORE_CURRENCY` | A three letter code, such as `USD`. Don't change it once you have products: prices aren't converted. |
| `STOREFRONT_URL` | Where your shop is, when [Slate doesn't host it](hosting.md#hosting-it-somewhere-else) |
| `APP_ENV` | `production` for a real store. Live payments and notifications from synced systems only work then, and test payments don't. |
| `APP_KEY` | Encrypts the keys and passwords of your modules in the database. If you lose it, you have to enter them again. Never share it. |

## Email

| Setting | |
| :-- | :-- |
| `MAIL_MAILER` | `resend` to send email, or `log` to only write it to the log |
| `RESEND_API_KEY` | Your key from Resend |
| `MAIL_FROM_ADDRESS`, `MAIL_FROM_NAME` | Who the emails are from |

See [Emails to customers](emails.md).

## The server

| Setting | |
| :-- | :-- |
| `SLATE_VERSION` | The version that runs. `./slate update` changes it. |
| `SLATE_DOMAIN` | The domain that Slate gets an HTTPS certificate for |
| `COMPOSE_PROFILES` | `https` when Slate handles HTTPS. Empty when another web server does. |
| `SLATE_PORT` | The port on `127.0.0.1` for that other web server. 8000 if you leave it out. |
| `DB_PASSWORD` | The database's password. It is set when the database is first made, so changing it here alone stops Slate from connecting. |
| `SESSION_LIFETIME` | After how many quiet minutes staff have to sign in again, unless they chose to stay signed in. 120 if you leave it out. |
| `LOG_LEVEL` | How much goes to the log: `debug`, `info`, `warn` or `error` |

After changing one of the first four, run `./slate start` instead of `./slate restart`.

To change how the containers run, put it in a file called `compose.override.yaml`. An update replaces `compose.yaml` but leaves yours alone.

If you run Slate [from source](install.md#from-source), you also need `DATABASE_URL`, and `TRUSTED_PROXIES` when a proxy handles HTTPS. [`.env.example`](../.env.example) lists everything.

## Changing the address

Choose Slate's address before you add images if you can. To change it later:

1. Make a [backup](updating.md#backups).
2. Point the new domain at the server.
3. In `.env`, change `APP_URL` and `SLATE_DOMAIN`, then run `./slate start`.
4. Product images remember the full old address. Correct them, with your own two addresses:

   ```shell
   docker compose exec db psql -U slate -c "update product_images set url = replace(url, 'https://old.example.com/', 'https://new.example.com/')"
   ```

5. Change the address of the webhooks at [Stripe](stripe.md), [PayPal](paypal.md) and [Square](square.md), and the redirect URI at [Lightspeed](sync.md#lightspeed-r-series).
6. If your shop is hosted elsewhere, give it the new address and build it again. In the WordPress plugin, it is under **Settings**, **Slate**.
