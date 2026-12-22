# Installing Slate

Slate is one program and a PostgreSQL database. It does its background work itself, so it needs no queue worker and no cron.

## With Docker

1. Copy `.env.example` to `.env` and set at least these:

   ```ini
   APP_NAME="My Store"
   APP_ENV=production
   APP_DEBUG=false
   APP_URL=https://shop.example.com
   APP_KEY=                 # from the next step
   STORE_CURRENCY=USD
   DB_PASSWORD=             # letters and digits, chosen before the first start
   SLATE_DOMAIN=shop.example.com
   ```

2. Build the image and generate a key. Keep a copy of the key somewhere safe: the secrets in your database can't be read without it.

   ```shell
   docker compose build
   docker compose run --rm --no-deps slate key:generate --show
   ```

3. Point your domain at the server and start everything. The `https` profile adds a proxy that gets a certificate for `SLATE_DOMAIN`. Leave the profile out if you already have a proxy, and send it to port 8000.

   ```shell
   docker compose --profile https up -d
   ```

4. Create your account, then sign in at `/admin`.

   ```shell
   docker compose exec slate ./slate staff:create
   ```

To update, get the new version of the code and run `docker compose --profile https up -d --build`. Migrations run before the new version starts.

## Without Docker

```shell
npm ci && npm run build
go build -o slate .
./slate migrate --force
./slate
```

Run it from a folder that holds `slate`, `public/` and a writable `storage/`, under something that restarts it, such as systemd. It listens on `127.0.0.1:8000`. When a proxy handles HTTPS, set `TRUSTED_PROXIES` to its address so that Slate knows its visitors' addresses.

## Before customers can order

In the admin:

1. **Settings**: add a shipping rate and the tax rates that apply to you. Prices don't include tax.
2. **Modules**: switch on a payment module.
3. **Site**: deploy a [storefront](storefronts.md).

## Email

Slate emails customers when an order is paid, sent or refunded. The example settings only write mail to the log. To send it, set `MAIL_MAILER=resend` and `RESEND_API_KEY`, along with `MAIL_FROM_ADDRESS`.

## Backups

Back up three things: the database, the `storage` folder (product images and your site), and `APP_KEY`.

## Limits to know about

- Files live on the server's disk, so run one copy of the web server.
- Your static site is served from the same address as the admin. Only deploy sites you trust, because their scripts run next to your admin session.
