# Rules, stock, and orders

[Sync](sync.md) follows rules that you set for each part of a product. At first every part goes both ways, with Slate as the source of truth. Owners change this in the admin under **Sync**, **Rules**.

## Choosing a rule

Each of these has a rule of its own: stock, SKU, barcode, price, compare-at price, cost, title, description, vendor, product type, tags, images, videos, and status.

For each one you choose a **source of truth**, which is the system that's right when two of them differ. Then you choose for every system which way the detail travels:

- **Both ways**: a change there goes everywhere, and it gets everyone else's changes.
- **Only from it**: a change there goes everywhere, but nothing is sent to it.
- **Only to it**: it gets everyone else's changes. When someone changes it there, Slate puts it back.
- **Don't sync**: it keeps its own.

If two systems change the same thing at the same time, the source of truth wins.

For example, say you price things in Lightspeed and write your descriptions in Shopify. Make Lightspeed the source of truth for **Price**, set it to **Only from it**, and set the others to **Only to it**. For **Description**, do the same with Shopify.

A product that's new to a system starts with everything Slate knows about it, including what you don't sync. From then on, your rules decide.

eBay and Etsy aren't in the table. They always get the stock of what you list there, and every sale there counts.

## When rules work against each other

With two or more systems connected, some choices don't go well together. The **Rules** page tells you while you're still choosing, before you save. These are the ones to look out for:

- **Stock goes only to a system that sells.** Its sales don't come off your stock, and Slate puts the old count back.
- **Stock comes only from a system.** It never hears what sold elsewhere, so it can sell something you don't have anymore.
- **A system doesn't sync stock** while the others do. It can sell something you've already sold.
- **A system can change a price or title everywhere, but never gets changes.** It keeps the old one until someone changes it there too.
- **The price and the compare-at price have different sources of truth.** A sale can show the wrong discount.

Slate can't see whether another service, such as SkuIQ, also keeps two of your systems in step. If one does, and stock comes from both systems, Slate counts every sale twice. Turn the other service off first, or let stock come only from the system where you count.

## What each system can do

Not every system has every field. The **Rules** page shows where each one is sent.

| | Slate | Shopify | Lightspeed | WooCommerce | eBay | Etsy |
| :-- | :-- | :-- | :-- | :-- | :-- | :-- |
| Read and written | Everything | Everything except videos | Title, vendor, SKU, barcode, price, cost, stock | Everything except cost and product type | | |
| Only read | | Videos | Product type, tags, images | Product type | Stock that was sold | Stock that was sold |
| Only written | | | | | Description, images, price, stock | Description, images, price, stock |

Videos are only copied from Shopify to Slate, including those that Shopify shows from YouTube and Vimeo. Slate copies the files and converts them. Videos that you add in Slate stay there. If you connected Shopify before Slate had videos, choose a rule for them under **Rules**.

## Cost

Lightspeed and Shopify keep what a product costs you, and so does [Slate](products.md#what-a-product-costs-you). If you connected your first system before Slate had costs, there's no rule for them yet. Choose one under **Rules**, usually with the system where you receive your orders as the source of truth.

An empty cost never replaces one that's known. Neither does a cost of 0, because that's what Lightspeed says about an item when nobody has filled it in.

## Stock

Sales add up in every system that stock comes from. If Shopify and Lightspeed each sell one, two come off everywhere. The first counts come from the source of truth.

Shopify only accepts a new count if the old one is still what Slate expects. Lightspeed, WooCommerce, eBay, and Etsy can't do that, so Slate reads the count right before it writes. A sale in the fraction of a second between the two could be lost, so recount busy items from time to time.

In WooCommerce, variations can share one count that is kept on their product. That stock isn't synced. Switch on **Manage stock** for each variation to sync it.

[Bundles](bundles.md) are the exception. Their count depends on what's in them, so it always comes from Slate, whatever the rule says.

## Orders

Orders from Shopify, WooCommerce, eBay, and Etsy and sales from Lightspeed are copied into Slate, old ones included. A long history arrives in parts. Every order says which system it came from, its number there and, where the system tells, the shop or app that took it. In **Orders** you can filter by any system you've set up or already have orders from, search by either number, and open an order in the system it came from.

- **Stock isn't changed by a copied order.** The system that sold the item already counted it, and that count is what syncs.
- **Nobody is told.** Slate sends no emails or webhooks about copied orders.
- **Send and refund an order where it was placed.** Slate follows what happens to it there. It can't send or refund a copied order itself.
- **Orders only come in.** Slate doesn't add its own orders to your other systems.
- **Returns in Lightspeed** are sales of their own there, so they arrive as orders with a negative total.
- **Orders you imported earlier** are recognized and followed from then on, not copied twice.

### Orders that another tool copied

If another tool already copies orders between your systems, such as Shopify orders into Lightspeed, each of them would appear in Slate twice. Select **Stop copying orders** on one of the two connections. Orders that were already copied stay.

## Choosing where products are sold

Slate gets every product. What your other systems get is up to you, and there are two ways to say it. They work well together: let a rule take care of what's new, and pick older products from a list.

### New products by themselves

Open a connection's page under **Sync** and look for **New products**. A system can get:

- **Nothing**, so that you choose each product yourself. This is how every connection starts.
- **New products that fit your rules.** When you add a game to your register and it has stock and a price, it can be on your website a few minutes later. You can also look at tags, types, vendors, and titles. **Count products** shows how many of the products you have now would fit.
- **Every product it doesn't have.** This includes everything you have already, so look at the number before you start sending.

"New" means that a product turned up after you switched the rule on. What you had before stays where it is. A new product that doesn't fit yet, because it's still on order for example, goes along as soon as it does. It stays when it stops fitting, so selling out doesn't take anything offline.

Under **How do products start there?** you decide whether products go up for sale right away or wait as drafts. In Shopify, also tick the sales channels they should be in. Without one, a product is active but shoppers can't see it. A system without drafts, such as Lightspeed, simply gets the product.

### Picking many at once

**Sync**, **Where it's sold** lists all your products and where each one is. Say you want everything from one vendor online:

1. Choose **Not there yet** and your online store, then the vendor, and select **Search**.
2. Tick the products, or tick the whole page and select **Choose all** to include the other pages.
3. Choose **Sell it there** for each system that should have them, and save.

**Don't sell it there** does the opposite. In Shopify and WooCommerce the product becomes a draft, so shoppers can't buy it, and it keeps its page, pictures, and stock count for when you want it back. Nothing changes in your other systems. Slate can't take a product offline in Lightspeed, so there it only keeps out products that aren't there yet.

What you choose here wins over the rules. **Forget our choice** leaves a product to the rules again. If someone puts a product back up for sale in Shopify itself, Slate goes along with that.

### When a product isn't added

- **Maybe there already.** The other system has a product with the same title, and the two aren't matched. Slate leaves it out, so you don't get doubles. If they're the same, match them under **Sync**, **Matches**. If they aren't, open the product and select **Add it anyway**.
- **Needs a SKU.** Every version needs a SKU that no other product has.
- **Deleted there.** Someone deleted it in that system, and Slate doesn't bring it back.

In Lightspeed, Slate can add single items, but not a product with variants. Create its matrix there, and Slate matches the items by SKU.

### Trying it with a few products

You don't have to let Slate loose on your whole store at once. Choose a few products under **Where it's sold**, then select **Only send the products you chose** on the connection's page. Slate sends the details and stock of those products, adds the ones that are missing, and leaves everything else in that system alone. When you like what you see, select **Send everything**.
