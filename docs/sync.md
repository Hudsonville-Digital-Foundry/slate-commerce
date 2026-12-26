# Setting up sync

Slate can be the one place where you run your store, whatever you sell with today. It keeps products and stock in step with Shopify, Lightspeed Retail R-Series, and WooCommerce, and copies their orders. It can also list products on [eBay](ebay.md) and [Etsy](etsy.md). Slate leads unless you say otherwise: you can make another system the source of truth for prices, for stock, or for any other part.

> [!WARNING]
> This has been tested against simulated accounts, not real ones yet. Try it with a development store or a few products first, and keep an eye on **Sync** for the first days. Don't let another sync service change the same stock at the same time.

## Connecting your systems

1. Open **Sync** and add the system whose products and stock are right. Slate copies its products, stock, and locations into its own catalog, unless Slate has them already. Its orders follow.
2. Add your other systems. Slate matches their products by SKU, then by barcode.
3. Under **Rules**, check [which system is right about what](sync-rules.md). Everything starts syncing both ways, with Slate as the source of truth.
4. Check the locations on each connection's page. Stock is shared between locations that stand for the same place.
5. Look at what would change, then select **Start sending** on each connection that Slate may change.

Until step 5 Slate only reads from your other systems. Every system must use the same currency as your store. Owners set this up. Managers can follow it, retry products, and match them by hand.

## What each system needs

### Shopify

Create an app in Shopify's Dev Dashboard, in the same organization as the store. Give it these scopes, install it on the store, and copy its client ID and secret:

`read_products`, `write_products`, `read_inventory`, `write_inventory`, `read_locations`, `read_orders`, `read_all_orders`

Without `read_all_orders`, Shopify only gives the orders of the last 60 days. Shopify also protects customer data. In the Dev Dashboard, open the app's **API access requests** and ask for protected customer data with names, emails, phone numbers, and addresses. Shopify only gives those details to stores on the Grow plan or higher. On other plans, orders arrive without them.

### Lightspeed R-Series

Register an API client with Lightspeed. Its redirect URI is your store's address followed by `/admin/sync/authorized`. Add the connection with the client ID and secret, then select **Sign in to Lightspeed R-Series**.

See [Moving from Lightspeed](lightspeed.md) for how to prepare your items. Choose which number holds your SKU: the custom SKU, the manufacturer SKU, or the system ID.

### WooCommerce

In WordPress, go to **WooCommerce > Settings > Advanced > REST API** and add a key with read and write permissions. The store's address has to start with `https://`.

### eBay

eBay only gets the products that you list there, so it works a little differently. See [Selling on eBay](ebay.md).

### Etsy

Etsy works like eBay: it only gets the products that you list there. See [Selling on Etsy](etsy.md).

### Slate

Slate is added with your first connection. If Slate already has stock, no locations are added to it, so choose the matching ones yourself. To sync only between other systems, disconnect Slate and choose another source of truth under **Rules**. Orders are still copied.

## Coming from another sync service

If another service keeps your systems in step now, let it work until Slate has read everything:

1. Connect the same systems in Slate. It only reads at first, so the two don't get in each other's way.
2. Compare a few products under **Sync**, **Products**, and match by hand what Slate couldn't.
3. Turn the other service off, both for products and for orders.
4. Choose **Read everything now** on each connection's page, and wait until that is done.
5. Look at what would change, then select **Start sending**.

If the other service copied orders from one system into another, read [what to do with doubles](sync-rules.md#orders-that-another-tool-copied).

## Pausing and disconnecting

**Pause** stops a connection for a while. Slate catches up when you select **Go on syncing**.

**Disconnect** ends it. Both sides keep the products, stock, and orders they have. Rules that had this system as their source of truth are switched off, so look at **Rules** afterwards.

## Next

- [Rules, stock, and orders](sync-rules.md) says what goes where.
- [Following your syncs](sync-monitoring.md) says how fast changes arrive, and what to do when one doesn't.
