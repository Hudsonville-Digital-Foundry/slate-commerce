# Moving from WooCommerce

Slate reads your products, customers, orders, and coupons straight from your WooCommerce store. It changes nothing there, so you can try this while your store keeps selling. Read [Planning your move](moving.md) first for the whole path.

> [!NOTE]
> The importer follows WooCommerce's documented API, but was only tested against a simulated store. Check the result before you switch.

## Importing

Your WooCommerce store has to use HTTPS and the same currency as Slate.

1. In WordPress, open **WooCommerce**, **Settings**, **Advanced**, **REST API**, and add a key with **Read** permission for an administrator.
2. In Slate's admin, open **Import** and enter the store's address, the key, and its secret.
3. Choose what to import and start. It runs on the server, so you can leave the page. Slate forgets the key when it's done.

Or on the server:

```shell
./slate import:woocommerce https://www.example.com
./slate import:woocommerce --only=customers,orders https://www.example.com
```

The page lists what Slate skipped or couldn't copy exactly, and why.

## What to expect

| In WooCommerce | In Slate |
| :-- | :-- |
| Simple and variable products | Products with variants. Other types, such as grouped products, bundles, and subscriptions, are skipped. You can make the [bundles](bundles.md) again in Slate. |
| Categories and brands | Collections and vendors. A product is also in the collections of the categories above its own. |
| Slugs | Handles, so with the [WordPress plugin](wordpress.md) addresses stay the same. Underscores become hyphens, and Slate adds [redirects](redirects.md) for those addresses. |
| Sale prices | The price, with the regular price as the compare-at price. End dates aren't kept. |
| Stock | Stock at your first location. Products that can be backordered are sold without counting. |
| Images, also those of variations | Copied into Slate after everything else |
| Weights | Weights, in whole grams |
| Downloadable files | [Downloads](products.md#selling-downloads), when Slate can copy them. WooCommerce usually protects these files, so expect to upload some yourself. The import lists them, and the product shows which are missing. Limits on how often or how long customers can download aren't kept. |
| Drafts, private, and hidden products | Drafts |
| Orders | Orders for reference. They can't be refunded from Slate and don't change stock. They keep their billing address and all their coupons. Failed payments are left out. |
| Guests | Customers, made from their orders |
| Coupons | Discount codes. Those for some products or customers only are skipped, because Slate can't check that yet. |
| Reviews | [Reviews](reviews.md), when your store shows them and they have stars. Replies stay behind. |

Not imported: passwords, shipping rates, and tax rates. Customers [sign in with a code](customers.md#accounts) instead of a password, and find the orders you imported. Set up delivery and tax under **Settings**. Customers who bought a download in WooCommerce can't get it from Slate, so send them their files another way if they still need them.

Add the [usual redirects for WooCommerce](redirects.md) too, unless your storefront keeps WooCommerce's addresses.

If your prices include tax, open **Settings**, then **Tax**, and choose that [your prices include it](checkout.md#prices-that-include-tax). Do it before you open the shop, or Slate adds the tax a second time at checkout.

## Your shop and its addresses

You have two ways to go on:

- **Keep your WordPress site.** The [Slate plugin](wordpress.md) shows your products there with your own theme, and takes over WooCommerce's product and category addresses.
- **Build a new site** with a [storefront](storefronts.md). Then open **Website** and **Redirects**, choose **Coming from another platform?** and WooCommerce, so that [old links keep working](redirects.md).

If a slug had underscores, its address changed. The import's notes list those products, and each needs a redirect of its own.

## Switching over

You can import more than once. That brings products, stock, and order statuses up to date with WooCommerce, and replaces changes you made to the same products in Slate. So:

1. Import everything and set up your store in Slate.
2. When you're ready, stop taking orders in WooCommerce and import once more.
3. Send shoppers to Slate.

To run both for longer, use [sync](sync.md) instead of importing again. It matches products by SKU and also copies new orders. The importer skips orders that sync already copied.
