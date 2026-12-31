# Hosting Slate on your own server

If you're going to look after the server yourself, this is how we'd set it up: what to get, where to put it, and what to do on the first day. If you rent the server from a cloud provider, read [Hosting Slate in the cloud](cloud-hosting.md) as well.

If you'd rather not look after a server at all, Hudsonville Digital Foundry, the studio that makes Slate, can [host and run your store for you](https://hudsonvilledigital.com/managed-stores).

> [!NOTE]
> Slate is in beta. The setup below is what the installer builds and what our tests run, but no live store has run on it yet. See [what's ready](status.md).

## The setup we recommend

One Linux server that runs the [installed release](install.md#installing-a-release) in Docker, with these around it:

- [Backups](backups.md) every night, with a copy somewhere else
- [Automatic updates](updating.md#automatic-updates), or a day each week on which you update by hand
- An outside service that checks `https://your-store/up` every minute and tells you when it stops answering
- A [bucket and a CDN](images.md#using-a-bucket-and-a-cdn) for product images, once you have many of them or shoppers far away

Slate runs on one server. Running it on several at once isn't supported. [Staying available](availability.md) says what that means when something breaks, and what you can do about it.

## What the server needs

| | |
| :-- | :-- |
| System | A 64-bit Linux that runs Docker, such as Debian or Ubuntu LTS. The installer offers to install Docker. |
| Address | A domain that points at the server, and ports 80 and 443 open to the internet |
| Processor and memory | Start with 2 cores and 4 GB |
| Disk | An SSD with room for the database, your images, the files you sell, and your backups. Start with 40 GB. |

We haven't measured Slate under the load of a busy store yet, so treat these numbers as a place to start. This is what uses the server:

- An [update](updating.md#updating) runs the old and the new version next to each other for a moment, so Slate needs its memory twice.
- [Converting a video](images.md#videos-and-animations) keeps half of the processor busy until it is done.
- Backups are kept on the same disk, and you choose how many. Fourteen of them take fourteen times the size of your store.

The [system monitor](monitor.md) shows what your store really uses, and warns you in the admin from 90% on.

## Where to put it

**In a data center.** This is what we recommend for a store that sells online. A rented server or a small cloud server has a connection and power that don't depend on your building.

**In your shop or office.** This works, and your data never leaves the building. Here's what you take on:

- Shoppers, payment providers, and the systems you sync with all have to reach the server from the internet. You need an address that doesn't change, or a tunnel service, and a router that passes ports 80 and 443 on.
- When the building's internet or power goes out, your online store and its checkout go out with it. More servers in the same building don't change that, because they share the one connection.
- Someone has to replace a broken disk, and notice that it broke.

A server in the building does one thing a data center can't: the people at your counter can still use Slate's admin while the internet is down. Your online store still needs the connection, though, so think about which of the two matters more to you.

## The first day

1. [Install Slate](install.md) and create your account.
2. Read [Keeping your store secure](security.md) and close what should be closed on the server.
3. [Set up backups](backups.md), and [rehearse a restore](backups.md#rehearsing-a-restore) before you rely on them.
4. Point an uptime check at `/up`. Slate's own warnings only show in the admin, and can't reach you when Slate itself is down.
5. Decide about [automatic updates](updating.md#automatic-updates).
6. Go on with [Setting up your store](setup.md).

## Looking after it

| How often | What |
| :-- | :-- |
| Every day | Nothing, if backups and the uptime check run by themselves |
| Every week | Look at **System monitor** and at `updates.log`, or update by hand |
| Every month | Install your server's own updates and restart it at a quiet hour. Check under **System**, then **Backups**, that last night's backup reached the other place. |
| Twice a year | [Rehearse a restore](backups.md#rehearsing-a-restore) from start to finish |

Restarting the server closes the store for as long as it takes to start. Slate, the proxy, and the database come back by themselves, as long as Docker starts with the server. It does after a standard install of Docker.

## Without Docker

Slate also runs as one program [from source](install.md#from-source), next to a PostgreSQL that you manage. The commands for updates, backups, and going back only work with the installed release, so you'd be doing all of that yourself. We wouldn't run a store that way.
