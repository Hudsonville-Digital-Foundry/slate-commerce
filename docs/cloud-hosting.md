# Hosting Slate in the cloud

Slate runs at any cloud provider that will rent you a Linux server. Providers sell a lot more than servers, though, so this page goes through which of their services fit Slate today and which don't yet.

> [!NOTE]
> We haven't run a live store at a cloud provider yet. The server setup is the same one our tests run. Images in a bucket were tried with an S3-compatible server on the same machine, not with a real provider. See [what's ready](status.md).

## What fits

| Service | Use it for | |
| :-- | :-- | :-- |
| A virtual server | Slate, its proxy, and its database | Supported. This is the [installed release](install.md#installing-a-release). |
| The provider's firewall | Letting in only what the store needs | Recommended |
| Snapshots of the server | A second way back, next to Slate's backups | Recommended |
| A storage bucket | A copy of your [backups](backups.md#a-copy-somewhere-else) in another place | Recommended |
| A storage bucket with a CDN | [Product images and videos](images.md#using-a-bucket-and-a-cdn) | Supported and new. [Help us test it](help-test.md) with a real provider |
| A managed database | | Not supported by the installed release |
| A load balancer with several servers | | Not supported |
| Kubernetes, or a service that runs containers for you | | Not supported, and never tried |

## Setting it up

1. **Make the server.** Choose a region near your customers. [What the server needs](self-hosting.md#what-the-server-needs) has sizes to start with. Pick a size you can make bigger later without moving.
2. **Give it an address that stays.** Most providers change a server's address when you rebuild it, unless you reserve one. Point your domain at the reserved address.
3. **Set the firewall.** Let in ports 80 and 443 from everywhere, and SSH from your own address only if you can. Nothing else has to be open: the database isn't reachable from outside the server.
4. **Install Slate** with [the installer](install.md#installing-a-release).
5. **Turn on snapshots** of the server, daily if the provider offers that.
6. **Send backups to a bucket** in another region, or at another provider. See [Planning your backups](backups.md).
7. **Check `/up` from outside**, with the provider's monitoring or a separate service.
8. **Move images to a bucket and a CDN** when you are ready. You don't need this to start.

Then follow [the first day](self-hosting.md#the-first-day) from step 2.

## Snapshots aren't backups

A snapshot copies the whole disk while the server is running, so the database inside it looks like one whose server just lost power. PostgreSQL recovers from that, but we'd still treat a snapshot as your second way back. `./slate backup` is the first: it is made for restoring, it holds the version of Slate it was made with, and it works at any provider.

A snapshot also lives at the same provider as the server. A problem with your account there takes both.

## A CDN in front of the whole store

A [bucket with a CDN](images.md#using-a-bucket-and-a-cdn) takes images and videos off your server, which is most of what a store sends.

Putting a CDN or a proxy service in front of Slate itself is a different thing, and we haven't tried it. If you do:

- Don't let it keep copies of `/admin`, `/api`, `/checkout`, or `/login`. Those answers differ for every visitor.
- Slate's proxy gets its own certificate, and the domain has to reach the server for that. If the service ends HTTPS itself, [install Slate without HTTPS](install.md#installing-a-release) and send the domain to it, with the `Host` header passed on.
- Read [which addresses belong to Slate](hosting.md#addresses) before you write rules.

## What doesn't fit yet

**A managed database.** The installed release keeps PostgreSQL in a container on the same server, and `./slate backup`, `restore`, and `update` work with that one. Slate itself only needs a `DATABASE_URL`, so [from source](install.md#from-source) it can use any PostgreSQL 16 or later. You would then make backups and do updates yourself, and nobody has tried it with a provider's database.

**Several servers.** Some of Slate's files are on the server's disk: the files you sell, your site, and images unless they are in a bucket. A second server wouldn't have them. See [Staying available](availability.md#why-not-several-servers).

**Kubernetes and container services.** There are no manifests or charts, and the update, rollback, and backup commands are written for Docker Compose on one machine. The [system monitor](monitor.md) can measure Slate inside Kubernetes, and that is all that exists.

If you need one of these, [tell us on GitHub](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/issues) what your setup looks like. It helps us decide what to build next.

## Your storefront can live elsewhere

Your shop is a website of its own. Slate can host a static build, or you can put it at a service made for websites and point it at Slate. A static shop that is hosted elsewhere still shows its pages while Slate is down, though nobody can check out. See [Hosting your storefront](hosting.md#hosting-it-somewhere-else).
