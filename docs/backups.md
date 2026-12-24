# Planning your backups

If you lose the server or its data gets damaged, a backup is your only way back. This page helps you decide how often to make one, where to keep it, and how to be sure it works. The commands themselves are in [Updates and backups](updating.md#backups).

## What a backup holds

`./slate backup` writes one file to the `backups` folder.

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

## How often

When you restore, you lose everything since that backup. So ask yourself how many hours of orders you could stand to enter again by hand, working from the payments that Stripe or PayPal still list.

- **Every night** is the least a store should do.
- **Every few hours** makes sense for a busy store. A backup holds every image again, so many of them need a large disk, or images in a bucket.

Slate has no way to restore to a moment between two backups.

The backups that an update makes first, `before-v0.2.0.tar.gz` and so on, are there to undo that update. Slate keeps three of them. Don't count on them as your nightly backup.

## A copy somewhere else

A backup on the server is lost with the server. Copy every backup to a second place, at another provider or in another building, and to a third if you want to be careful.

Slate doesn't copy backups anywhere itself. Any tool that copies files to where you keep them works. For example, with [rclone](https://rclone.org) and a storage bucket, every night at 2:

```
0 2 * * * cd /path/to/slate && ./slate backup --keep 14 && rclone copy backups offsite:my-shop-backups
```

That line is an example and isn't part of our tests. Check the next morning that the file arrived.

Three things to get right:

- **Use a key that can only add files** to that place, if your storage service has such keys. Someone who breaks into the server then can't delete the copies.
- **Delete old copies there on a schedule**, such as after 30 days, with the storage service's own rule. `--keep` only tidies the folder on the server.
- **Keep one copy that the server can't reach at all**, now and then, such as a download to a computer of your own.

## Protect them like the store

A backup isn't encrypted. Anyone who has one can read your customers' names and addresses, and every key in `.env`: the ones for Stripe, PayPal, your email service, and the systems you sync with.

- Encrypt backups before they leave the server, or send them to a place that encrypts them with a key of yours. rclone's `crypt` does the first.
- Keep that key, or its password, somewhere other than the server. Without it the copies are worthless on the day you need them.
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
