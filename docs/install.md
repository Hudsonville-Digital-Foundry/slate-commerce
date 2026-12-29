# Installing Slate

Slate is one program and a PostgreSQL database. It does its background work itself, so it needs no queue worker. A store runs in Docker containers, on any server from a small VPS up.

Just want a look around? [Trying Slate](trying-slate.md) runs a demo store on your own computer, and you don't need a server or a domain for it.

## Installing a release

> [!WARNING]
> Every version so far is a beta. It's fine for trying Slate on a server, but please don't take real orders with it yet. [Test versions](updating.md#test-versions) explains how updates from a beta differ.

You need a Linux server and a domain that points at it. If the server doesn't have Docker, the installer offers to install it when you run it as root.

```shell
curl -fsSL https://github.com/Hudsonville-Digital-Foundry/slate-commerce/releases/download/v0.1.0-beta.10/install.sh | sh
```

This installs v0.1.0-beta.10. If [the releases page](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/releases) lists a newer version at the top, put that one in the command instead.

It asks for your domain, the store's name, and its currency, then downloads Slate into a folder called `slate`, makes its keys, and starts it. It also asks whether to [install new versions by itself](updating.md#automatic-updates). Answer no to the question about HTTPS when another web server already uses ports 80 and 443, such as on the server of a WordPress site. Then send your domain to `http://127.0.0.1:8000` from that web server, and pass on the `Host` header.

When it's done, the installer prints a link. Open it to make your account, and Slate walks you through [setting up your store](setup.md) from there. You need that link because anyone can find a new store on the internet, and it keeps a stranger from making the first account before you do. It works once, for 24 hours. If it ran out, get a new one:

```shell
cd slate
./slate setup:link
```

After that, you sign in at `/admin`.

Settings are in `.env`. They are explained in [Settings on the server](configuration.md), and every command in [Commands](commands.md). Next:

- [Set up your store](setup.md)
- [Make backups](backups.md) every night, from the first day, and keep a copy somewhere else
- Read [Hosting Slate on your own server](self-hosting.md) for the setup we recommend, and [Keeping your store secure](security.md)
- [Update](updating.md) with one command when there is a new version, or let Slate do it

## What runs on your server

| Container | |
| :-- | :-- |
| `blue` or `green` | Slate. An update starts the new version in the other one, then [switches](updating.md#updating). |
| `http` or `https` | Caddy, which sends visitors to the live one. With `https` it also gets the certificate. |
| `db` | PostgreSQL |

`migrate` runs for a moment at the start, to prepare the database. The files are in Docker volumes, so they stay when a container is replaced.

## From source

This is for working on Slate. Use a release for a real store, because the commands for updates, backups, and going back only work there. To run the repository with Docker, see [Trying Slate](trying-slate.md). Without Docker, install [ffmpeg](https://ffmpeg.org) with x264 and WebP, which Slate needs for [videos](images.md#videos-and-animations), then:

```shell
npm ci && npm run build
go build -o slate .
./slate migrate --force
./slate
```

Back up the database, the `storage` folder, and `APP_KEY` yourself.

Run it from a folder that holds `slate`, `public/`, and a writable `storage/`, under something that restarts it, such as systemd. It listens on `127.0.0.1:8000`. When a proxy handles HTTPS, set `TRUSTED_PROXIES` to its address so that Slate knows its visitors' addresses.

## Limits to know about

- Files live on the server's disk, so a store runs on one server. [Staying available](availability.md) says what that means.
- Your static site is served from the same address as the admin. Only deploy sites you trust, because their scripts run next to your admin session.
