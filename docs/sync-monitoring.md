# Following your syncs

**Sync** in the admin updates by itself while it is open. It shows the state of each connection, what is waiting, and what needs a person, with the reason that the other system gave.

- **Jobs** lists every time Slate read or sent something, with each value before and after. Jobs are kept for 30 days, and the history of a product for 90.
- **Products** compares every system side by side, field by field.
- **Matches** lists products that are probably the same, and products that share a barcode or SKU with several others.
- **Comparison** shows how often a system had something else than your rules say, and for how long.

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

## Matching products by title

Slate matches products by SKU, then by barcode, and doesn't mind if one system leaves out the zeros that a barcode starts with. When two products have neither in common but their titles are the same, you'll find them under **Matches**. Capitals and punctuation don't count.

Tick the pairs that really are the same product and select **Match**. Pairs with the same price are ticked for you, so look those over too. For the ones that aren't the same, select **They're different products**, and Slate won't bring them up again.

Some products don't show up there, because their title says too little: when three or more products share it, when their barcodes differ, or when a product has several variants. Match those by hand from the product's page.

## Products that share a barcode

Plenty of different products have the same barcode: a new and a used copy of a game, or every issue of a comic. That's fine, and Slate doesn't bother you about products that only share one within the same system.

It does matter when you connect a second system, because Slate has to know which one is which. It looks at the title, and then at the price. If it still can't tell, the products are listed under **Matches**, **Choose which is which**, grouped by barcode. What you have in stock comes first, so you can leave the rest for a quiet afternoon.

For each product, pick the one that's the same, or **None of these**. When one title is clearly the closest, it's picked for you, so check it before you save.

Until you've chosen, Slate leaves such a product alone and doesn't add it to your other systems.

## Undoing a match

Open the product under **Sync**, **Products** and select **Undo a match**, then choose the one that's a different product. Slate won't match the two again.

Slate can't bring back what it already changed. If it sent a title, price, or stock count to the wrong product, correct that in the other system afterwards.

## Reading the comparison

Once a minute, Slate compares what each system has with what your rules say it should have. When you ring up a sale, the count on your website is behind for a moment. That's one difference, and it's over as soon as the new count arrives there, no matter whether Slate or another service sent it.

- **Gone within 15 minutes** is normal. Those were sales and edits on their way.
- **Took longer** and **Still different** are the ones to look at. They're listed below the table, the longest first. Open the product to see what each system has.

You can look at one connection, or at stock alone. Only products that are matched count, so go through **Matches** first. The page shows 14 days.

A new title or price can take longer while Slate reads a big catalog from start to finish, because those wait until it's done. Stock doesn't wait.

## When something goes wrong

When a system can't be reached, Slate tries again by itself, first after 30 seconds and later at most every six hours. Nothing is lost in the meantime. If a sign-in has expired, open the connection and sign in again.

Reading a big catalog for the first time can take a while. If you update or restart Slate halfway, or the connection drops, Slate picks up at the page where it stopped. This works for Shopify, WooCommerce, and Lightspeed. **Read everything now** always starts from the beginning.

- **A product was refused.** Open it from the list under **Needs a person**. Correct what the message says, then select **Try again now**.
- **A product appears twice**, once for each system. The SKUs differ or are missing. Look under **Matches**, or select **Match by hand** on one of its variants and search for the other. If Slate says that one connection has both, Slate itself has two copies. Delete one of them under **Products**, wait for the next full read, and match them then.
- **One product should be left alone.** Open it and select **Leave this product alone**.
- **Something looks out of date.** Select **Check now** on the connection, or **Read everything now** in its settings.

### An email when a sync stops

You don't have to keep an eye on this page. When a system hasn't worked for 15 minutes, Slate emails you what went wrong, and it emails you again once everything arrives. If a sign-in has expired, you hear right away, because Slate can't fix that by itself. A hiccup that's over in a few minutes doesn't send anything.

Owners get these emails unless they've picked their own alerts before. In that case, or if you're not an owner, select your name at the bottom of the menu and tick **Sync stopped**. You need a role that can see your syncs. See [Alerts](staff.md#alerts).

The emails come from Slate itself, so if your whole server is down, you won't get one.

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

Notifications need a store that runs in production at an `https://` address. Everything is also read again every six hours, to find deleted products and anything that was missed. For a big catalog that can take a long time, so with Shopify, WooCommerce, and Lightspeed, Slate stops in between to look for new sales and send new counts.

## What protects you

- **Many changes at once are held back.** If more than 25 products and more than a tenth of a connection's products would change, Slate stops and asks. Stock goes on. Filling Slate's own catalog doesn't need approval.
- **Nothing is deleted.** A product that disappears from one system stays in the others.
- **A new stock rule or location stops sending** until you have looked at the new counts.
- **Slate doesn't guess between products with the same SKU or barcode.** Unless the title and price say which one it is, they're listed for a person to match.
- **A connection keeps to one account.** Signing in to another one is refused.
