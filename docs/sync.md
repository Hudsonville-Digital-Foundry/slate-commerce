# Keeping other systems in sync

Slate can keep products and stock in step between Shopify, Lightspeed Retail R-Series, WooCommerce and Slate itself. Every system is a connection like any other. You decide which one is right about prices, which one about stock, and so on. You can also use it only between other systems, such as Shopify and Lightspeed, and leave Slate's own products out of it.

> [!WARNING]
> This has been tested against simulated accounts, not real ones yet. Try it with a development store or a few products first, and keep an eye on **Sync** for the first days. Don't let another sync service change the same stock at the same time.

## Setting it up

1. Open **Sync** and add each system. Slate reads it and matches its products with the others by SKU, then by barcode.
2. Under **Rules**, choose what to sync and which system is the source of truth.
3. Check the locations on each connection's page. Stock is shared between locations that stand for the same place.
4. Look at what would change, then select **Start sending** on each connection that Slate may change.

Until step 4 Slate only reads. Every system must use the same currency as your store. Owners set this up. Managers can follow it, retry products and match them by hand.

### Shopify

Create an app in Shopify's Dev Dashboard, in the same organization as the store. Give it these scopes, install it on the store, and copy its client ID and secret:

`read_products`, `write_products`, `read_inventory`, `write_inventory`, `read_locations`

### Lightspeed R-Series

Register an API client with Lightspeed. Its redirect URI is your store's address followed by `/admin/sync/authorized`. Add the connection with the client ID and secret, then select **Sign in to Lightspeed R-Series**.

Choose which number holds your SKU: the custom SKU, the manufacturer SKU or the system ID.

### WooCommerce

In WordPress, go to **WooCommerce > Settings > Advanced > REST API** and add a key with read and write permissions. The store's address has to start with `https://`.

### Slate

Add Slate as a connection if its own products should take part. It needs no settings.

## Rules

Each of these has a rule of its own: stock, SKU, barcode, price, compare-at price, cost, title, description, vendor, product type, tags, images and status.

- **One way**: the source of truth decides. A change anywhere else is put back.
- **Both ways**: a change anywhere goes everywhere. If two systems change the same field at the same time, the source of truth wins.
- **Don't sync**: every system keeps its own. This is how each field starts.

Not every system has every field. The **Rules** page shows where each one is sent.

| | Slate | Shopify | Lightspeed | WooCommerce |
| :-- | :-- | :-- | :-- | :-- |
| Read and written | Everything except cost | Everything | Title, vendor, SKU, barcode, price, cost, stock | Everything except cost and product type |
| Only read | | | Product type, tags, images | Product type |

### Stock

Stock that syncs both ways adds up. If Shopify and Lightspeed each sell one, two come off everywhere. The first counts come from the source of truth.

Shopify only accepts a new count if the old one is still what Slate expects. Lightspeed and WooCommerce can't do that, so Slate reads the count right before it writes. A sale in the fraction of a second between the two could be lost, so recount busy items from time to time.

In WooCommerce, variations can share one count that is kept on their product. That stock isn't synced. Switch on **Manage stock** for each variation to sync it.

Sales themselves aren't copied. An order stays in the system that took it, and only its effect on the stock travels.

## How fast it is

| System | Finds changes | Limits |
| :-- | :-- | :-- |
| Slate | Within seconds | |
| Shopify | Within seconds through notifications, and every minute | |
| WooCommerce | Within seconds through notifications, and every minute | |
| Lightspeed | Every minute, because it has no notifications | About six changes a minute when many are waiting |

Because of Lightspeed's limit, a new price for 600 products takes well over an hour to arrive there. Stock goes first.

Notifications need a store that runs in production at an `https://` address. Everything is also read again every six hours, to find deleted products and anything that was missed.

## Adding missing products

A connection only gets new products when you turn on **Add missing products** for it. They start as drafts where the system has drafts. A product needs a SKU that no other product has. In Lightspeed, Slate can add single items, but not a product with variants. Create its matrix there, and Slate matches the items by SKU.

## What protects you

- **Many changes at once are held back.** If more than 25 products and more than a tenth of a connection's products would change, Slate stops and asks. Stock goes on.
- **Nothing is deleted.** A product that disappears from one system stays in the others.
- **A new stock rule or location stops sending** until you have looked at the new counts.
- **Two products with the same SKU aren't guessed at.** They are listed for a person to match. Matching by hand can't be undone, so check the products first.
- **A connection keeps to one account.** Signing in to another one is refused.

## Following it

**Sync** updates by itself while it is open. It shows the state of each connection, what is waiting, and what needs a person, with the reason that the other system gave.

- **Jobs** lists every time Slate read or sent something, with each value before and after. Jobs are kept for 30 days, and the history of a product for 90.
- **Products** compares every system side by side, field by field.

When a system can't be reached, Slate tries again by itself, first after 30 seconds and later at most every six hours. Nothing is lost in the meantime. If a sign-in has expired, open the connection and sign in again.

## Connecting another system

A connection is a [module](modules.md) that registers a `connector.Connector`:

```go
func (m Module) Register(app *module.Registrar) error {
	app.Connector(m)

	return nil
}
```

It says which fields the system can read and write (`Traits`), and opens a `connector.Client` that reads products and counts, saves a product, and sets stock. Matching, rules, retries, limits on large changes, history and the admin pages come with the engine. Add `Authorizer` if owners have to sign in, and `Notifier` if the system can send notifications.

`modules/slate` is the smallest example, and `modules/woocommerce` one that talks to another server.
