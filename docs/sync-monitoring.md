# Following your syncs

**Sync** in the admin updates by itself while it is open. It shows the state of each connection, what is waiting, and what needs a person, with the reason that the other system gave.

- **Jobs** lists every time Slate read or sent something, with each value before and after. Jobs are kept for 30 days, and the history of a product for 90.
- **Products** compares every system side by side, field by field.

## What a connection's state means

| State | |
| :-- | :-- |
| Not set up yet | The sign-in or the settings aren't finished |
| Reading for the first time | Slate is copying what is there |
| Only reading | Slate changes nothing there until you select **Start sending** |
| In sync | Everything has arrived |
| Sending changes | Some changes are on their way |
| Changes held back | [Many products would change at once](#what-protects-you). Look at them, then approve. |
| Needs a person | The other system refused something |
| Not working | Slate can't reach the system or sign in |
| Paused | Someone paused it |

## When something goes wrong

When a system can't be reached, Slate tries again by itself, first after 30 seconds and later at most every six hours. Nothing is lost in the meantime. If a sign-in has expired, open the connection and sign in again.

Reading a big catalog for the first time can take a while. If you update or restart Slate halfway, or the connection drops, Slate picks up at the page where it stopped. This works for Shopify, WooCommerce, and Lightspeed. **Read everything now** always starts from the beginning.

- **A product was refused.** Open it from the list under **Needs a person**. Correct what the message says, then select **Try again now**.
- **A product appears twice**, once for each system. The SKUs differ or are missing. Select **Match by hand** on one of its variants and search for the other. This can't be undone.
- **One product should be left alone.** Open it and select **Leave this product alone**.
- **Something looks out of date.** Select **Check now** on the connection, or **Read everything now** in its settings.

## How fast it is

| System | Finds changes | Limits |
| :-- | :-- | :-- |
| Slate | Within seconds | |
| Shopify | Within seconds through notifications, and every minute | |
| WooCommerce | Within seconds through notifications, and every minute | |
| eBay | Every 30 seconds | |
| Etsy | Every minute | [A number of requests per day](etsy.md#selling-the-last-one) |
| Lightspeed | Every minute, because it has no notifications | About six changes a minute when many are waiting |

Because of Lightspeed's limit, a new price for 600 products takes well over an hour to arrive there. Stock goes first.

Notifications need a store that runs in production at an `https://` address. Everything is also read again every six hours, to find deleted products and anything that was missed.

## What protects you

- **Many changes at once are held back.** If more than 25 products and more than a tenth of a connection's products would change, Slate stops and asks. Stock goes on. Filling Slate's own catalog doesn't need approval.
- **Nothing is deleted.** A product that disappears from one system stays in the others.
- **A new stock rule or location stops sending** until you have looked at the new counts.
- **Two products with the same SKU aren't guessed at.** They are listed for a person to match. Matching by hand can't be undone, so check the products first.
- **A connection keeps to one account.** Signing in to another one is refused.
