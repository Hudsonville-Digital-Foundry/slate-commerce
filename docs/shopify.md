# Moving from Shopify

Slate imports the CSV files that Shopify exports: products, stock, customers, past orders, and redirects. Read [Planning your move](moving.md) first for the whole path.

> [!NOTE]
> The importer follows Shopify's documented format, but hasn't been tried with a file from a real store. Check the result before you switch.

## Exporting from Shopify

| File | In Shopify |
| :-- | :-- |
| Products | Products, Export |
| Inventory | Products, Inventory, Export |
| Customers | Customers, Export |
| Orders | Orders, Export |
| Redirects | Content, Menus, View URL redirects, Export |

Choose all products, customers, and orders, and the plain CSV format. Shopify emails large exports.

## Importing into Slate

Open **Import** in the admin, choose what is in the file, and upload it. Go in this order, because stock needs its products and orders look for their customers:

1. Products
2. [Collections](#collections), if you have a file of them
3. Inventory
4. Customers
5. Orders
6. Redirects

Files up to 64 MB can be uploaded. On the server there is no limit:

```shell
./slate import:shopify products products.csv
./slate import:shopify collections collections.csv
./slate import:shopify inventory inventory.csv
./slate import:shopify customers customers.csv
./slate import:shopify orders orders.csv
./slate import:shopify redirects redirects.csv
```

With an [installed release](install.md), Slate runs in a container that doesn't see your files, so [copy them in first](commands.md#files-on-your-server).

Slate lists the rows it can't use, with the reason, and imports the rest. Correct the file and import it again: that updates what is there. Orders are the exception, because each is imported once.

Then copy the images of your products and collections. Until you do, Shopify still serves them, which stops when you close your store there:

```shell
./slate images:copy
```

## What to expect

| In Shopify | In Slate |
| :-- | :-- |
| Products and variants | The same, with their handles, tags, prices, costs, barcodes, weights, images per variant, and search titles |
| Active, draft, and archived | The same |
| Collections | With their rules, picture, order, and the products you picked by hand, but not from Shopify's own export. See [below](#collections). |
| Product metafields | Text on the product, which your storefront can read |
| Locations | Locations with the same names, made from the inventory file |
| Variants that keep selling when out of stock | Variants without a stock count |
| Customers | Customers with their address, note, tags, and whether they want marketing emails. Slate skips those without an email address. |
| Orders | Orders for reference. They can't be refunded from Slate and don't change stock. New orders carry on from the highest number. |

Not imported: passwords, gift cards, subscriptions, discount codes, and shipping and tax settings. If your prices in Shopify include tax, [tell Slate that](checkout.md#prices-that-include-tax) before you open. The files of digital products aren't in the export either, so [add them yourself](products.md#selling-downloads). Your theme can't be moved. See [Building a storefront](storefronts.md).

### Collections

Shopify has no export for collections, so there are two other ways to bring them. Either way, import your products first.

**Is your Shopify store [connected](sync.md)?** Open **Import** and choose **Copy collections**. Slate only reads them, so nothing changes in Shopify.

**Not connected?** The app [Matrixify](https://matrixify.app) can export **Collections** as CSV. Import that file under **Import** as **Collections**. Its older sheets, Smart Collections and Custom Collections, work too.

Slate copies the title, description, picture, order, search title, and address of each collection, its rules, and the products you picked by hand. From then on they fill themselves in Slate, just like they did in Shopify. Here is what's different:

| In Shopify | In Slate |
| :-- | :-- |
| Sorted by best selling, most relevant, or by hand | Newest first, because Slate doesn't have those orders yet |
| Rules about a metafield, category, or status | Not copied. Slate has no such rules. |
| Conditions that leave products out, or that mix "all" and "any" | Not copied when Slate's rules can't say the same |
| A single variant that you picked | The whole product |

When Slate can't copy a collection's rules, it still makes the collection and tells you why under **Latest imports**, so you know which ones to finish yourself. Copying again brings everything back in line with Shopify, which replaces what you changed about those collections in Slate.

If you only have a handful, you can skip all this. Add them under **Products**, then **Collections**, with the same handles as in Shopify, and their addresses stay the same.

> [!NOTE]
> Copying has been tried with a made-up store and a made-up file, and the questions Slate asks have been checked against a real Shopify store. The whole copy hasn't been run on a real store yet, so compare a few collections before you rely on it.

## Old links

Product addresses, `/products/...`, stay the same if your new site uses them too, as the [Astro starter](../templates/astro) does. For the rest, open **Website**, then **Redirects**, and choose **Coming from another platform?**. See [Keeping old links working](redirects.md).

## Blog posts and pages

Shopify itself can't export these. The app [Matrixify](https://matrixify.app) can: export **Blog Posts** and **Pages** as CSV, and import each file under **Import**. Then run `./slate images:copy`, so that their pictures don't depend on your Shopify store. Slate has one blog. If you had several in Shopify, each post gets the name of its old blog as a tag. If you used a blog for your events, include the metafields in the export: a post with a date in `event.date` becomes [an event](events.md#bring-your-events-from-shopify).

The usual redirects lead `/blogs/news/my-post` to `/blog/my-post`. Pages keep their address, `/pages/...`. See [Pages and your blog](website.md).

## Selling on both for a while

After the import, connect Shopify under [Sync](sync.md#shopify). Slate matches the products by SKU, and follows the orders it imported instead of copying them twice. New orders in Shopify then arrive in Slate, and stock stays in step.

When you're ready, stop selling in Shopify, wait until nothing is waiting under **Sync**, and disconnect it. Slate keeps everything it has.
