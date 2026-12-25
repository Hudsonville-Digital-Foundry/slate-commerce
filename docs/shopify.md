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
2. Inventory
3. Customers
4. Orders
5. Redirects

Files up to 64 MB can be uploaded. On the server there is no limit:

```shell
./slate import:shopify products products.csv
./slate import:shopify inventory inventory.csv
./slate import:shopify customers customers.csv
./slate import:shopify orders orders.csv
./slate import:shopify redirects redirects.csv
```

With an [installed release](install.md), Slate runs in a container that doesn't see your files, so [copy them in first](commands.md#files-on-your-server).

Slate lists the rows it can't use, with the reason, and imports the rest. Correct the file and import it again: that updates what is there. Orders are the exception, because each is imported once.

Then copy the product images. Until you do, Shopify still serves them, which stops when you close your store there:

```shell
./slate images:copy
```

## What to expect

| In Shopify | In Slate |
| :-- | :-- |
| Products and variants | The same, with their handles, tags, prices, barcodes, weights, images per variant, and search titles |
| Active, draft, and archived | The same |
| Collections | Only if the file has a **Collection** column. See [below](#collections). |
| Product metafields | Text on the product, which your storefront can read |
| Locations | Locations with the same names, made from the inventory file |
| Variants that keep selling when out of stock | Variants without a stock count |
| Customers | Customers with their address, note, tags, and whether they want marketing emails. Slate skips those without an email address. |
| Orders | Orders for reference. They can't be refunded from Slate and don't change stock. New orders carry on from the highest number. |

Not imported: passwords, gift cards, subscriptions, discount codes, and shipping and tax settings. The files of digital products aren't in the export either, so [add them yourself](products.md#selling-downloads). Your theme can't be moved. See [Building a storefront](storefronts.md).

### Collections

Shopify's product export doesn't say which collections a product is in. You can create them under **Collections** and tick them on each product, or add a column called `Collection` to the products file before you import it. Each product can have one collection there. Slate creates the ones it doesn't have.

Collections keep their address if the handle is the same. Check it under **Collections**.

## Old links

Product addresses, `/products/...`, stay the same if your new site uses them too, as the [Astro starter](../templates/astro) does. For the rest, open **Redirects** and choose **Coming from another platform?**. See [Keeping old links working](redirects.md).

## Blog posts and pages

Shopify itself can't export these. The app [Matrixify](https://matrixify.app) can: export **Blog Posts** and **Pages** as CSV, and import each file under **Import**. Then run `./slate images:copy`, so that their pictures don't depend on your Shopify store. Slate has one blog. If you had several in Shopify, each post gets the name of its old blog as a tag. If you used a blog for your events, include the metafields in the export: a post with a date in `event.date` becomes [an event](events.md#bring-your-events-from-shopify).

The usual redirects lead `/blogs/news/my-post` to `/blog/my-post`. Pages keep their address, `/pages/...`. See [Pages and your blog](website.md).

## Selling on both for a while

After the import, connect Shopify under [Sync](sync.md#shopify). Slate matches the products by SKU, and follows the orders it imported instead of copying them twice. New orders in Shopify then arrive in Slate, and stock stays in step.

When you're ready, stop selling in Shopify, wait until nothing is waiting under **Sync**, and disconnect it. Slate keeps everything it has.
