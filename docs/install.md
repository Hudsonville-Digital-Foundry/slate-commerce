# Installing Slate

Slate is one program and a PostgreSQL database. It does its background work itself, so it needs no queue worker and no cron.

## Installing a release

> [!NOTE]
> The first release is coming soon, and the command below works once it's out. Until then, [try the demo store](trying-slate.md) or run Slate [from source](#from-source).

You need a server with Docker, and a domain that points at it.

```shell
curl -fsSL https://github.com/Hudsonville-Digital-Foundry/slate-commerce/releases/latest/download/install.sh | sh
```

It asks for your domain, the store's name and its currency, then downloads Slate into a folder called `slate`, makes its keys and starts it. Answer no to the question about HTTPS when another web server already uses ports 80 and 443, such as on the server of a WordPress site. Then send your domain to `http://127.0.0.1:8000` from that web server, and pass on the `Host` header.

Create your account, then sign in at `/admin`:

```shell
cd slate
./slate staff:create
```

Settings are in `.env`. Run `./slate restart` after you change them.

## Updating

```shell
./slate update            # to the latest version
./slate update v0.2.0     # to this one
```

This makes a backup first and downloads the new version while the store keeps running. When the database can't be updated, the store stays on the old version. You can't update to an older version. Restore a backup instead.

## Backups

```shell
./slate backup              # saves to backups/
./slate backup --keep 14    # and deletes all but the newest 14
```

A backup is one file with the database, product images, the files you sell, your site, the settings and `APP_KEY`. Anyone who has it can read your customers' details and your keys. Copy it to another place, because a backup on the same server is lost with the server.

To make one every night at 2, add this line with `crontab -e`:

```
0 2 * * * /path/to/slate/slate backup --keep 14
```

## Restoring

```shell
./slate restore backups/slate-20270101-020000.tar.gz
```

This replaces the whole store with the backup, including the version of Slate it was made with. Orders placed since then are lost, so make a new backup first if the store still works.

To move to another server, install Slate there, then copy the backup over and restore it.

## From source

To run Slate from the repository with Docker, see [Trying Slate](trying-slate.md). Without Docker:

```shell
npm ci && npm run build
go build -o slate .
./slate migrate --force
./slate
```

Back up the database, the `storage` folder and `APP_KEY` yourself.

Run it from a folder that holds `slate`, `public/` and a writable `storage/`, under something that restarts it, such as systemd. It listens on `127.0.0.1:8000`. When a proxy handles HTTPS, set `TRUSTED_PROXIES` to its address so that Slate knows its visitors' addresses.

## Before customers can order

In the admin:

1. **Settings**: add a shipping rate and the tax rates that apply to you. Prices don't include tax.
2. **Modules**: switch on a payment module.
3. **Site**: deploy a [storefront](storefronts.md), or connect [your WordPress site](wordpress.md).

## Email

Slate emails customers when an order is paid, sent or refunded. The example settings only write mail to the log. To send it, set `MAIL_MAILER=resend` and `RESEND_API_KEY`, along with `MAIL_FROM_ADDRESS`.

## Limits to know about

- Files live on the server's disk, so run one copy of the web server.
- Your static site is served from the same address as the admin. Only deploy sites you trust, because their scripts run next to your admin session.
