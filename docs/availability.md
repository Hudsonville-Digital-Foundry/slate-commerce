# Staying available

Slate runs on one server. That's fine for most shops, as long as you know what keeps that server selling, what happens if it stops, and how you'd get back quickly. This page covers all three.

> [!WARNING]
> Running Slate on several servers at once isn't supported, and we haven't tested it. There is no setup today in which a second server takes over by itself.

## What one server already does

- **Updates don't close the store.** The new version starts next to the old one and only gets visitors once it works. If it doesn't, the old one keeps running. See [Updating](updating.md#updating).
- **A bad version can be undone** with `./slate rollback`, also without closing the store.
- **Changed settings are taken over the same way**, with `./slate restart`.
- **Everything starts again by itself** after a crash or a restart of the server.
- **Work that was cut off starts over.** An import, a sync, or a video that was running when Slate stopped goes on when it is back.

A new major version is the exception. It closes the store for a few minutes, and only when you start it yourself. See [New major versions](updating.md#new-major-versions).

## When the server is down

| | |
| :-- | :-- |
| The admin, the checkout, and the APIs | Don't answer |
| A shop that Slate hosts | Doesn't open |
| A static shop hosted [somewhere else](hosting.md#hosting-it-somewhere-else) | Still shows its pages. Carts and the checkout don't work, and prices and stock that it reads in the browser are missing. The [Astro starter](../templates/astro) tells shoppers that they can look around but can't check out, and [other sites can too](storefronts.md#when-the-store-is-down). |
| Square, Lightspeed, and the other systems you sync with | Keep selling, because they don't depend on Slate. Slate reads what it missed when it is back. |
| Payments that were going on | Stripe and PayPal send their notifications again later, so a shopper who paid still gets an order |
| Emails and webhooks that were waiting | Are sent when Slate is back |

After an outage, look at **Home**, at **Sync**, and at the Square card under **Modules**. They list what needs a person, such as a stock count that differs.

## Know when it happens

Slate can't tell you that Slate is down. Have an outside service ask for `https://your-store/up` every minute and alert you when it doesn't answer. If you only do one thing on this page, do this.

## Getting back

How fast you are back depends on what broke.

| What broke | What to do | What you lose |
| :-- | :-- | :-- |
| Slate stopped | `./slate status`, `./slate logs`, then `./slate start` | Nothing |
| An update or a setting | `./slate rollback`, or put the setting back and `./slate restart` | Nothing |
| The disk is full | Delete old backups and unused Docker images. The database stops when the disk is full. | Nothing, if you are in time |
| The server is gone | [Move to a new server](updating.md#moving-to-another-server) with your latest backup | Everything since that backup |
| The data is damaged | [Restore a backup](updating.md#restoring) | Everything since that backup |

So the copy of your backup that you keep somewhere else decides how bad your worst day can get. With a backup every night, you can lose a day of orders. Shoppers who paid in that time were still charged, and their payments are listed at Stripe or PayPal, but the orders have to be entered again by hand. If that is too much, make [backups more often](backups.md#how-often).

Write down the steps for your store, with where the backups are and who has the keys. Then [rehearse them](backups.md#rehearsing-a-restore) once on a spare machine, and time it.

## A spare server

You can keep a second server ready to shorten the worst day. Slate has no command for this, so it is work you do yourself:

1. [Install Slate](install.md) on the spare, with the same domain in its settings, and stop it with `./slate stop`.
2. Copy every backup to it as it is made, or have it fetch them from the [bucket](backups.md#a-copy-somewhere-else) that Slate copies them to.
3. When the first server is gone, restore the latest backup on the spare and point the domain at it.
4. Run `./slate resume` on the spare. A restored store is [paused](updating.md#switching-a-restored-store-on) until you do.

Only switch the spare on when the first server is really gone or switched off. The copy has your real keys, so with both on, both would sync stock, send emails, and publish posts.

Keep your domain's DNS at a short time to live, such as five minutes, so that the change reaches shoppers quickly. Restoring also brings back the `APP_KEY` and your settings. The certificate is new on the spare, and Slate gets one by itself once the domain points there.

## Why not several servers

A second server that shares the work needs three things that Slate doesn't have yet:

- **Shared files.** The files you sell and your site are on the server's disk, and so are images unless you use a [bucket](images.md#using-a-bucket-and-a-cdn).
- **A database that survives its server.** The installed release keeps PostgreSQL on the same machine as Slate. A database with a standby of its own is something you would build and run yourself.
- **Tools that know about it.** The installer and the `./slate` commands manage one machine.

Some groundwork is there. Slate's background work takes each task with a claim, because two versions already run side by side during an update, and the system monitor shows every running copy. That doesn't make a cluster, and nobody has run one.

A cluster in one building also can't protect you from what that building shares, which is its internet connection and its power. If you sell online, one server in a data center with good backups will be up more of the time than three in a back room.
