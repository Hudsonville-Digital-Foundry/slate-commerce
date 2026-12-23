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

Settings are in `.env`. They are explained in [Settings on the server](configuration.md), and every command in [Commands](commands.md). Next:

- [Set up your store](setup.md)
- [Make backups](updating.md#backups) every night, from the first day
- [Update](updating.md) with one command when there is a new version

## From source

To run Slate from the repository with Docker, see [Trying Slate](trying-slate.md). Without Docker, install [ffmpeg](https://ffmpeg.org) with x264 and WebP, which Slate needs for [videos](images.md#videos-and-animations), then:

```shell
npm ci && npm run build
go build -o slate .
./slate migrate --force
./slate
```

Back up the database, the `storage` folder and `APP_KEY` yourself.

Run it from a folder that holds `slate`, `public/` and a writable `storage/`, under something that restarts it, such as systemd. It listens on `127.0.0.1:8000`. When a proxy handles HTTPS, set `TRUSTED_PROXIES` to its address so that Slate knows its visitors' addresses.

## Limits to know about

- Files live on the server's disk, so run one copy of the web server.
- Your static site is served from the same address as the admin. Only deploy sites you trust, because their scripts run next to your admin session.
