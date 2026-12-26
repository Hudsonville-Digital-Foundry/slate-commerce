# Selling with Square

The Square module keeps products and stock in step between your online store and Square Point of Sale, and lists sales made in person next to online orders.

> [!NOTE]
> This has been tested against a simulated Square, not a real account yet. Start with a Square sandbox.

Coming from Square, without a store in Slate yet? Start with [Moving from Square](moving-from-square.md).

## Connecting

1. Create an application in the [Square Developer Console](https://developer.squareup.com/apps) and copy its sandbox access token.
2. In Slate, open **Modules**, then **Square**. Paste the token and choose whose stock counts are right today.
3. For changes within seconds, add a webhook subscription in Square for `inventory.count.updated` and `order.updated`, with the address `https://your-store/api/webhooks/square`, and paste its signature key. Without it, Slate checks every two minutes.
4. Set **Environment** to `production` when you use your real account's token.

Your Square locations appear under **Settings**. Your store and your Square account must use the same currency.

## Which side wins

- **Products** are managed in Slate and sent to Square. Items that only exist in Square are imported once, as drafts. Items on both sides are matched by SKU.
- **Stock** changes go both ways. A sale on either side, a refund with restock, or a recount is passed on as it happens.
- **[Bundles](bundles.md)** get their count from Slate, because it depends on what's in them. A sale of one in Square takes its contents from your stock, and a count of one that you enter in Square is ignored.
- **Sales in person** appear under **Orders**, marked as Square. Refunds made in Square aren't imported yet.

Every hour Slate compares the counts on both sides. It doesn't overwrite a difference. It lists it on the module's page, because only a person can count the shelf.

Connect the two while the shop is closed. A sale during the first connection can be counted twice, and would show up as a difference.
