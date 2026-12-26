# Rules, stock, and orders

[Sync](sync.md) follows rules that you set for each part of a product. At first every part goes both ways, with Slate as the source of truth. Owners change this in the admin under **Sync**, **Rules**.

## Choosing a rule

Each of these has a rule of its own: stock, SKU, barcode, price, compare-at price, cost, title, description, vendor, product type, tags, images, videos, and status.

- **One way**: the source of truth decides. A change anywhere else is put back.
- **Both ways**: a change anywhere goes everywhere. If two systems change the same field at the same time, the source of truth wins.
- **Don't sync**: every system keeps its own.

For example, to manage prices in Lightspeed and everything else in Slate, set **Price** to one way with Lightspeed as the source of truth.

## What each system can do

Not every system has every field. The **Rules** page shows where each one is sent.

| | Slate | Shopify | Lightspeed | WooCommerce | eBay | Etsy |
| :-- | :-- | :-- | :-- | :-- | :-- | :-- |
| Read and written | Everything except cost | Everything except videos | Title, vendor, SKU, barcode, price, cost, stock | Everything except cost and product type | | |
| Only read | | Videos | Product type, tags, images | Product type | Stock that was sold | Stock that was sold |
| Only written | | | | | Description, images, price, stock | Description, images, price, stock |

Videos are only copied from Shopify to Slate, including those that Shopify shows from YouTube and Vimeo. Slate copies the files and converts them. Videos that you add in Slate stay there. If you connected Shopify before Slate had videos, choose a rule for them under **Rules**.

## Stock

Stock that syncs both ways adds up. If Shopify and Lightspeed each sell one, two come off everywhere. The first counts come from the source of truth.

Shopify only accepts a new count if the old one is still what Slate expects. Lightspeed, WooCommerce, eBay, and Etsy can't do that, so Slate reads the count right before it writes. A sale in the fraction of a second between the two could be lost, so recount busy items from time to time.

In WooCommerce, variations can share one count that is kept on their product. That stock isn't synced. Switch on **Manage stock** for each variation to sync it.

[Bundles](bundles.md) are the exception. Their count depends on what's in them, so it always comes from Slate, whatever the rule says.

## Orders

Orders from Shopify, WooCommerce, eBay, and Etsy and sales from Lightspeed are copied into Slate, old ones included. A long history arrives in parts. Every order says which system it came from, its number there and, where the system tells, the shop or app that took it. In **Orders** you can filter by system, search by either number, and open an order in the system it came from.

- **Stock isn't changed by a copied order.** The system that sold the item already counted it, and that count is what syncs.
- **Nobody is told.** Slate sends no emails or webhooks about copied orders.
- **Send and refund an order where it was placed.** Slate follows what happens to it there. It can't send or refund a copied order itself.
- **Orders only come in.** Slate doesn't add its own orders to your other systems.
- **Returns in Lightspeed** are sales of their own there, so they arrive as orders with a negative total.
- **Orders you imported earlier** are recognized and followed from then on, not copied twice.

### Orders that another tool copied

If another tool already copies orders between your systems, such as Shopify orders into Lightspeed, each of them would appear in Slate twice. Select **Stop copying orders** on one of the two connections. Orders that were already copied stay.

## Adding missing products

Slate gets every product. Another system only gets new products when you turn on **Add missing products** for it. They start as drafts where the system has drafts. A product needs a SKU that no other product has. In Lightspeed, Slate can add single items, but not a product with variants. Create its matrix there, and Slate matches the items by SKU.
