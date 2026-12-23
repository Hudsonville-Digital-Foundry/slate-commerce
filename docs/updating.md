# Updates and backups

These commands work in the `slate` folder of an [installed release](install.md#installing-a-release). If you run Slate [from source](install.md#from-source), back up the database, the `storage` folder and `APP_KEY` yourself.

## Updating

```shell
./slate update            # to the latest version
./slate update v0.2.0     # to this one
```

This makes a backup first and downloads the new version while the store keeps running. When the database can't be updated, the store stays on the old version. You can't update to an older version. Restore a backup instead.

`./slate status` shows the version you have. What changed is on the [releases page](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/releases).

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

This replaces the whole store with the backup, including the version of Slate it was made with. Orders placed since then are lost, so make a new backup first if the store still works.

Try a restore on another machine once, before you need it.

## Moving to another server

1. [Install Slate](install.md) on the new server, with the same domain.
2. Stop the old store with `./slate stop`, after a last backup.
3. Copy the backup to the new server and restore it there.
4. Point the domain at the new server.
