# Selling with Square

The Square module keeps products and stock in step between your online store and Square Point of Sale, and lists sales made in person next to online orders.

> [!NOTE]
> This has been tested against a simulated Square, not a real account yet. Start with a Square sandbox.

Coming from Square, without a store in Slate yet? Start with [Moving from Square](moving-from-square.md).

## Connecting

1. Create an application in the [Square Developer Console](https://developer.squareup.com/apps) and copy its sandbox access token.
2. In Slate, open **Modules**, then **Square**. Paste the token and choose whose stock counts are right today.
3. For changes within seconds, add a webhook subscription in Square for `inventory.count.updated`, `order.updated`, and `refund.created`, with the **Notification URL** that the module's settings show, and paste its signature key. Without it, Slate checks every two minutes.
4. Set **Environment** to `production` when you use your real account's token.

Your Square locations appear under **Settings**. Your store and your Square account must use the same currency.

## Which side wins

- **Products** are managed in Slate and sent to Square. Items that only exist in Square are imported once, as drafts. Items on both sides are matched by SKU.
- **Stock** changes go both ways. A sale on either side, a refund with restock, or a recount is passed on as it happens.
- **[Bundles](bundles.md)** get their count from Slate, because it depends on what's in them. A sale of one in Square takes its contents from your stock, and a count of one that you enter in Square is ignored.
- **Sales in person** appear under **Orders**, marked as Square.

## Refunds and tips

Give a refund in Square, the way you always do. It shows up on the order in Slate a couple of minutes later, with the reason, and comes off your sales. If you picked the items in Square, the order also says which ones came back. Stock follows whatever you chose in Square, so nothing goes back on the shelf twice.

When someone swaps one thing for another, you'll see the refund on the first order and a new order for what they took home.

Tips aren't sales, so Slate leaves them out of the total and shows them on their own line. If you give a tip back, that line stays as it was.

Two kinds of refund stay in Square only: those for something you sold before you connected the two, and those where nobody looked up the sale.

## Things to set up in Square

- **Sales tax.** Slate doesn't send your tax rates. Add them in Square, and switch them on for your items there. Slate leaves them alone when it updates an item.
- **Products you make to order.** A sale in Square never starts a [3D print](bambuddy.md), because the customer walks out with the product. If you still have to make it, [enter the order](wholesale.md#entering-an-order-yourself) in Slate instead. Your customer gets a link to pay.

## Comparing the counts

Every hour Slate compares the counts on both sides. It doesn't overwrite a difference. It lists it on the module's page, because only a person can count the shelf.

Connect the two while the shop is closed. A sale during the first connection can be counted twice, and would show up as a difference.
