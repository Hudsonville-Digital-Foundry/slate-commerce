# Updates and backups

These commands work in the `slate` folder of an [installed release](install.md#installing-a-release). If you run Slate [from source](install.md#from-source), back up the database, the `storage` folder, and `APP_KEY` yourself.

## Updating

```shell
./slate update            # to the latest version
./slate update v0.2.0     # to this one
```

Owners can also do it in the admin, under [Updates](#updating-from-the-admin).

Your store stays open during an update:

1. Slate makes a backup, `backups/before-v0.2.0.tar.gz`. It keeps the last three of these.
2. It downloads the new version and updates the database.
3. The new version starts next to the old one, and has to show the sign-in page.
4. New visitors go to the new version. The old one finishes what it is busy with, for up to 30 seconds, and stops. An import or a sync that is cut off goes on in the new version.

When the new version doesn't work, visitors never see it and the old one keeps running. The server needs enough memory to run Slate twice for a moment.

A version that brings a newer Postgres or Caddy restarts those, which interrupts the store for a few seconds.

`./slate status` shows the version you have. Your staff see [what's new](#seeing-whats-new) in the admin, and the [releases page](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/releases) lists every change.

### Updating from the admin

**Updates**, under **System** in the admin, shows owners which version they have and whether a newer one is out. Home mentions a new one too. It says beforehand whether your store stays open or closes for a few minutes, and whether you can go back.

Choose **Install**, and the server starts within a minute. It does exactly what `./slate update` does. You can follow it on the page or do something else in the meantime. If it doesn't work, the page says why, and `updates.log` on the server says more. You can switch [automatic updates](#automatic-updates) on and off there too.

The installer sets this up. If you installed Slate before this page existed, update once with `./slate update`, then run:

```shell
./slate admin-updates on
```

To keep updates out of the admin, run `./slate admin-updates off`. The admin can't make [backups](backups.md) then either.

Slate itself can't touch your server. It leaves a note in the folder `updater/requests`, and the server's cron looks there every minute. All it accepts is a newer published version of Slate, automatic updates on or off, or a new backup. So someone who gets into your admin can't install anything else.

Once a day, Slate asks GitHub which versions are out. GitHub sees your server's address, and nothing about your store. To stop that, set `UPDATE_CHECK=false` in [`.env`](configuration.md). A [paused](#switching-a-restored-store-on) store doesn't ask either.

### Seeing what's new

The first time you open the admin after an update, Slate shows you what changed. If you've been away for a while, you get everything since your last visit, even if that was five updates ago. Select **Dismiss**, and it stays away until the next update. **Skip for now** brings it back the next time you sign in, and **Start the tour** takes you to the [practice store](staff.md#learning-the-ropes).

Everyone on your staff gets their own list, about the things they can use. Someone who only packs orders won't read about tax settings. New people get a welcome instead, since all of Slate is new to them.

To read it again, select **What's new** at the bottom of the menu.

### New major versions

A new major version, such as from v1 to v2, closes the store for a few minutes, because the old version can't work with the new database. Slate only installs one when you start it yourself, so pick a quiet hour.

Until it is done, visitors see a page that says the store is back in a moment. It opens the store again by itself. Storefronts on other websites stay up, and shoppers there are told to try again in a few minutes when they change their cart or check out. Search engines and payment providers are told to come back later.

The backup is made after the store closes, so it has every order. If the new version doesn't work, Slate puts the old one back from it and opens the store again.

### Automatic updates

```shell
./slate updates on
./slate updates off
```

The installer asks whether you want these. When they are on, the server's cron looks for a new version every night between 3 and 4, and installs it in the same way. What happened is in `updates.log`.

Major versions wait until you install them yourself. So does a version that didn't work, or that you went back from: automatic updates skip it and wait for the next one.

### Test versions

Before some releases there's a test version to try, such as v0.1.0-beta.1. Until v0.1.0 is out, every version is one. You only get one if you ask for it by name, so automatic updates never install one. This installs one on an empty server. [The releases page](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/releases) has the newest at the top:

```shell
curl -fsSL https://github.com/Hudsonville-Digital-Foundry/slate-commerce/releases/download/v0.1.0-beta.14/install.sh | sh
```

Its database can still change before the release. That's why every update *from* a test version works like a [new major version](#new-major-versions): it closes the store for a few minutes, waits until you start it yourself, and can't be undone with `./slate rollback`. Your products and orders come along. While you have a test version, **Updates** in the admin also tells you about newer ones. To go from one to the next on the server, name it:

```shell
./slate update v0.1.0-beta.14
```

### Going back

```shell
./slate rollback
```

This undoes the last update, also without interrupting the store. Orders and changes since the update stay. You can go back one version, and not from a new major version. With [several stores](stores.md), you can't go back to a version that only knows one. To go back further, [restore a backup](#restoring), which loses what came after it.

## Backups

```shell
./slate backup              # saves to backups/
./slate backup --keep 14    # and deletes all but the newest 14
```

A backup is one file with the database, product images, the files you sell, your site, the settings, and `APP_KEY`. Anyone who has it can read your customers' details and your keys. Copy it to another place, because a backup on the same server is lost with the server. Images in a [bucket](images.md#backups) aren't part of it.

[Planning your backups](backups.md) helps you decide how often, where to keep copies, and how to protect them.

You don't have to run this yourself. In the admin, under **System**, then **Backups**, you choose when Slate makes one and which storage buckets get a copy. A backup that you start on the server with `./slate backup` goes to those places too. The ones that an update makes first stay on the server.

## Restoring

```shell
./slate restore backups/slate-20270101-020000.tar.gz
```

For a copy that Slate encrypted, whose name ends in `.age`, it asks for your [recovery key](backups.md#your-recovery-key).

This replaces the whole store with the backup, including the version of Slate it was made with. Automatic updates then skip the version you had. Orders placed since then are lost, so make a new backup first if the store still works.

### Switching a restored store on

A restored store starts out paused, because it has the same keys as the store it came from. You can sign in and look around, but nothing leaves it:

- It doesn't sync with your other systems or call webhooks.
- It doesn't send emails or texts, or publish posts.
- It doesn't take payments, make refunds, or buy shipping labels.
- Imports, video conversions, and all other background work wait.
- New images stay on the server instead of going to your [bucket](images.md).

If it's replacing your real store, make sure the old one is off, then switch everything on:

```shell
./slate resume
```

You can also do this in the admin, if you're an owner: select **Switch everything on** at the top. That page lists the work that's been waiting, and it's worth a look first. Your old store kept going after the backup was made, so a campaign, text, or post on that list may have gone out already. Cancel the ones that did. Reminders about abandoned carts from the last day can still go out a second time.

If you know the restored store is the real one, `./slate restore <file> --live` skips the pause. A backup of a paused store stays paused even then.

Two copies need more care:

- **A backup from a version of Slate that can't pause** only restores with `--live`, and then it starts with everything on. Don't do that while your real store is running.
- **A copy you made another way**, such as from a snapshot of the server, isn't paused. Start it without internet access and run `./slate pause` before you connect it.

Try a restore on another machine once, before you need it. [Rehearsing a restore](backups.md#rehearsing-a-restore) takes you through it.

## Moving to another server

1. [Install Slate](install.md) on the new server, with the same domain.
2. Stop the old store with `./slate stop`, after a last backup.
3. Copy the backup to the new server and restore it there. If you use an encrypted copy, have your [recovery key](backups.md#your-recovery-key) at hand.
4. Point the domain at the new server.
5. Run `./slate resume` on the new server. Until you do, it stays [paused](#switching-a-restored-store-on).
