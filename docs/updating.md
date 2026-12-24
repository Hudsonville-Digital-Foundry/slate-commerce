# Updates and backups

These commands work in the `slate` folder of an [installed release](install.md#installing-a-release). If you run Slate [from source](install.md#from-source), back up the database, the `storage` folder and `APP_KEY` yourself.

## Updating

```shell
./slate update            # to the latest version
./slate update v0.2.0     # to this one
```

Your store stays open during an update:

1. Slate makes a backup, `backups/before-v0.2.0.tar.gz`. It keeps the last three of these.
2. It downloads the new version and updates the database.
3. The new version starts next to the old one, and has to show the sign-in page.
4. New visitors go to the new version. The old one finishes what it is busy with, for up to 30 seconds, and stops. An import or a sync that is cut off goes on in the new version.

When the new version doesn't work, visitors never see it and the old one keeps running. The server needs enough memory to run Slate twice for a moment.

A version that brings a newer Postgres or Caddy restarts those, which interrupts the store for a few seconds.

`./slate status` shows the version you have. What changed is on the [releases page](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/releases).

### New major versions

A new major version, such as from v1 to v2, closes the store for a few minutes, because the old version can't work with the new database. Slate only installs one when you run `./slate update` yourself, so pick a quiet hour.

Until it is done, visitors see a page that says the store is back in a moment. It opens the store again by itself. Storefronts on other websites stay up, and shoppers there are told to try again in a few minutes when they change their cart or check out. Search engines and payment providers are told to come back later.

The backup is made after the store closes, so it has every order. If the new version doesn't work, Slate puts the old one back from it and opens the store again.

### Automatic updates

```shell
./slate updates on
./slate updates off
```

The installer asks whether you want these. When they are on, the server's cron looks for a new version every night between 3 and 4, and installs it in the same way. What happened is in `updates.log`.

Major versions wait until you install them yourself. So does a version that didn't work, or that you went back from: automatic updates skip it and wait for the next one.

### Going back

```shell
./slate rollback
```

This undoes the last update, also without interrupting the store. Orders and changes since the update stay. You can go back one version, and not from a new major version. To go back further, [restore a backup](#restoring), which loses what came after it.

## Backups

```shell
./slate backup              # saves to backups/
./slate backup --keep 14    # and deletes all but the newest 14
```

A backup is one file with the database, product images, the files you sell, your site, the settings and `APP_KEY`. Anyone who has it can read your customers' details and your keys. Copy it to another place, because a backup on the same server is lost with the server. Images in a [bucket](images.md#backups) aren't part of it.

To make one every night at 2, add this line with `crontab -e`:

```
0 2 * * * /path/to/slate/slate backup --keep 14
```

## Restoring

```shell
./slate restore backups/slate-20270101-020000.tar.gz
```

This replaces the whole store with the backup, including the version of Slate it was made with. Automatic updates then skip the version you had. Orders placed since then are lost, so make a new backup first if the store still works.

### Switching a restored store on

A restored store starts paused, because it has the same keys as the store it came from. You can sign in and look around, but nothing leaves it:

- It doesn't sync, and it calls no webhooks
- It sends no emails or text messages, and publishes no posts
- It takes no payments, makes no refunds and buys no shipping labels
- Imports, video conversions and all other background work wait
- New images stay on the server instead of going to your [bucket](images.md)

When it replaces your real store, make sure that the old one is off, then switch everything on:

```shell
./slate resume
```

Or select **Switch everything on** at the top of the admin, as an owner. That page also lists the work that has been waiting. The old store may have done some of it after the backup was made. Look for campaigns and posts that were planned since then, and cancel the ones that already went out. Reminders about abandoned carts from the last day can go out a second time.

In a hurry, `./slate restore <file> --live` skips the pause. A backup of a paused store stays paused even then.

A backup from a version of Slate that can't pause is only restored with `--live`. Don't do that for a copy while the real store runs.

If you copy a store in another way than with `./slate restore`, such as with a snapshot of the server, it isn't paused. Run `./slate pause` in the copy right after it starts, or start it without internet access first.

### Trying a restore

Restore a backup on another machine once, before you need it. Leave that copy paused. Delete it afterwards, because it holds your customers' details.

## Moving to another server

1. [Install Slate](install.md) on the new server, with the same domain.
2. Stop the old store with `./slate stop`, after a last backup.
3. Copy the backup to the new server and restore it there.
4. Point the domain at the new server.
5. Run `./slate resume` on the new server. Until then it is [paused](#switching-a-restored-store-on).
