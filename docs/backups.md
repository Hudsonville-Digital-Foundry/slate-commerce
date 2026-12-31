# Planning your backups

If you lose the server or its data gets damaged, a backup is your only way back. This page helps you decide how often to make one, where to keep it, and how to be sure it works. You set all of that up in the admin, under **System**, then **Backups**. The commands for the server are in [Updates and backups](updating.md#backups).

## What a backup holds

Every backup is one file in the `backups` folder on your server, whether the schedule, **Back up now**, or `./slate backup` made it.

| In the backup | Not in the backup |
| :-- | :-- |
| The database: products, stock, orders, customers, and settings from the admin | Images and videos in a [bucket](images.md#backups) |
| Product images and videos on the server | A storefront that is hosted somewhere else, and the source of any storefront |
| The files you sell | `compose.override.yaml`, if you made one |
| The site that Slate hosts | The HTTPS certificate. Slate gets a new one by itself. |
| `.env`, with `APP_KEY` and your other keys | Your server's own setup, such as its firewall and cron lines |
| The version of Slate it was made with | |

Keep the source of your storefront in a repository, and a note of what you changed on the server next to your backups.

The store stays open while a backup is made.

## Setting it up

You need to be an owner, or have the permission **Install updates and set up backups**.

1. Go to **System**, then **Backups**. If it says that your server doesn't take requests from the admin yet, run `./slate admin-updates on` once in Slate's folder on the server. The installer does this for new stores.
2. Under **When**, tick **Make backups by itself**. Choose how often, at what time, and how many stay on the server, then select **Save**.
3. Under **Copies somewhere else**, select **Add a place** and fill in [your storage bucket](#a-copy-somewhere-else). Slate puts a small file in it to see if it works, and saves it if it does.
4. Select **Back up now**. The server starts within a minute, and you can follow it on the page.

If a backup isn't made or a copy doesn't arrive, Home says so, and Slate emails everyone who has the [alert](staff.md#alerts) **Backup problems**. Owners get that one unless they've picked their own alerts before, so check yours.

> [!NOTE]
> If you already have a cron line with `./slate backup` in it, delete it with `crontab -e` once you've switched the schedule on. Otherwise you get two sets of backups, and each may delete files that the other wanted to keep.

## How often

When you restore, you lose everything since that backup. So ask yourself how many hours of orders you could stand to enter again by hand, working from the payments that Stripe or PayPal still list.

- **Every night** is the least a store should do.
- **Every 3, 6, or 12 hours** makes sense for a busy store. A backup holds every image again, so many of them need a large disk, or images in a bucket.

Slate has no way to restore to a moment between two backups.

The backups that an update makes first, `before-v0.2.0.tar.gz` and so on, are there to undo that update. Slate keeps three of them. Don't count on them as your nightly backup.

## A copy somewhere else

A backup on the server is lost with the server. Copy every backup to a second place, at another provider or in another building, and to a third if you want to be careful.

Slate copies each backup to a storage bucket right after it makes one. That works with Cloudflare R2, Amazon S3, and other services that speak S3, such as Backblaze B2, DigitalOcean Spaces, and MinIO. Add as many places as you like. We've tested this against a stand-in for such a service and not yet against each real one, so check that your first copy arrives.

1. Make a new bucket at your storage service. Keep it private, and don't use the one that has your images. Slate refuses both a bucket that everyone can read and your image bucket.
2. Make a key that only works for that bucket and can write files.
3. In the admin, go to **System**, then **Backups**, and select **Add a place**. Pick the service, and fill in the bucket, its address, and the key.

Three things to get right:

- **Use a key that can only add files** if your storage service has such keys, and leave **Delete old copies there** off. Someone who breaks into the server then can't delete the copies. The small file from the test, `slate-check.txt`, may stay behind in that case.
- **Delete old copies on a schedule**, such as after 30 days, with the storage service's own rule. If it has no such rule, tick **Delete old copies there** and choose how many stay. Slate only deletes copies it made itself.
- **Keep one copy that the server can't reach at all**, now and then, such as a download to a computer of your own.

Does yours need to go somewhere that isn't a bucket, such as a NAS? Slate can't do that by itself yet. Any tool that copies the `backups` folder works, and a cron line can start it.

## Protect them like the store

A backup isn't encrypted. Anyone who has one can read your customers' names and addresses, and every key in `.env`: the ones for Stripe, PayPal, your email service, and the systems you sync with.

- Slate sends them as they are. Pick a storage service that encrypts what you store, which most do by themselves, and let nobody else into the bucket.
- If you want to encrypt them with a key of your own, copy the `backups` folder yourself with a tool that does, such as [rclone](https://rclone.org) with its `crypt`. Keep that key somewhere other than the server. Without it the copies are worthless on the day you need them.
- Let as few people reach the backups as can reach the server.

## Rehearsing a restore

You don't really know a backup works until you've restored it. Do that on another machine before you open, and again every six months or so.

A restored copy has your real keys, so it starts out [paused](updating.md#switching-a-restored-store-on). It won't sync, email or text your customers, publish posts, or take payments while your real store carries on.

> [!WARNING]
> Leave the copy paused. If you run `./slate resume` in it, or restore it with `--live`, it does all of those things next to your real store.

1. [Install Slate](install.md) on a spare machine.
2. Copy last night's backup from the place where you keep the copies, not from the server. That tests the copy too.
3. Run `./slate restore` with it, and time it.
4. Check with `./slate status` that it runs, and that it says the store is paused.
5. Delete the machine, or its `slate` folder and Docker volumes. They hold your customers' details.

The spare can't show the admin under your domain, because the domain points at the real store. What the rehearsal proves is that the file is complete, that the keys to it work, and how long the restore takes.

## When you need one

- The store is damaged but the server is fine: [Restoring](updating.md#restoring).
- The server is gone: [Moving to another server](updating.md#moving-to-another-server).
- An update went wrong: you probably don't need a backup. [Go back](updating.md#going-back) instead, which keeps the orders since.

[Staying available](availability.md#getting-back) puts these side by side.
