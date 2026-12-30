# Commands

Run these in the `slate` folder on your server. If you run Slate [from source](install.md#from-source), only the second table applies.

## Looking after the installation

| Command | |
| :-- | :-- |
| `./slate status` | What is running, and which version |
| `./slate logs` | Follow the log |
| `./slate start`, `stop` | Start or stop the store |
| `./slate restart` | Take over [changed settings](configuration.md) without interrupting the store |
| `./slate update` | Back up, then move to the [latest version](updating.md#updating) |
| `./slate updates on`, `off` | Install new versions [by itself](updating.md#automatic-updates), or don't |
| `./slate admin-updates on`, `off` | Let owners install new versions and set up [backups](backups.md) [in the admin](updating.md#updating-from-the-admin), or don't |
| `./slate rollback` | [Undo](updating.md#going-back) the last update |
| `./slate backup` | Save everything to a [file](updating.md#backups), and copy it to the places you chose in the admin |
| `./slate restore <file>` | Replace the store with a [backup](updating.md#restoring). It starts paused, unless you add `--live`. |
| `./slate exec <command>` | Run any command inside Slate's container |

## Looking after the store

| Command | |
| :-- | :-- |
| `./slate setup:link` | Get the link to make the first account of a new store. It works once, for 24 hours, and a new link replaces the one before. |
| `./slate staff:create` | Create someone who can sign in. Add `--role manager` or `--role fulfillment` for [another role](staff.md) than owner. |
| `./slate staff:reset-second-step` | Let someone sign in with only their password, when they [lost their phone](staff.md#if-you-lose-your-phone) |
| `./slate import:shopify <kind> <file>` | Import a [CSV file](shopify.md). The kind is `products`, `inventory`, `customers`, `orders`, `redirects`, [`posts`, `pages`](csv-files.md#blog-posts-and-pages), or [`singles`](csv-files.md#trading-cards). |
| `./slate import:woocommerce <address>` | Import a [WooCommerce store](woocommerce.md) |
| `./slate resume` | Switch everything on in a [restored store](updating.md#switching-a-restored-store-on) |
| `./slate pause` | Stop everything that reaches other services, and all background work |
| `./slate images:copy` | Copy the images of products, collections, pages, and posts from other websites into your store |
| `./slate images:process` | Make [smaller versions](images.md) of the images you have, remove camera data such as location, and move them and your videos to your bucket if you use one |
| `./slate site:deploy <folder>` | Make a [static site](hosting.md) live |
| `./slate storage:show` | Where [images and videos](images.md#using-a-bucket-and-a-cdn) go, and how many are where |
| `./slate stores:list` | Your [stores](stores.md) and their numbers. The commands to import and to deploy a site are for the first one, unless you add one such as `--store 2`. |
| `./slate list` | Every command there is. Add `--help` to one to read about it. |

## Files on your server

An installed release runs in a container, which can't see the files on your server. Put a file in the container first:

```shell
./slate exec sh -c 'cat > /tmp/products.csv' < products.csv
./slate import:shopify products /tmp/products.csv
```

For a file of up to 64 MB it is easier to upload it under **Import** in the admin. For a site, upload a zip under **Website**, then **Site files**, or [send it with an API key](hosting.md#deploying) instead of using `site:deploy`.
