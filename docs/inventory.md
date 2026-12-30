# Stock and locations

Slate counts each variant at each place you keep it, and keeps a record of every change.

## Locations

Add a shop, a back room, or a warehouse under **Settings**, then **Locations**.

- **Order** decides where online orders take their stock from. Slate uses the lowest number first, and moves on when that location doesn't have enough.
- **Sell this stock online** decides whether shoppers on your site can buy what is there. Turn it off for stock that is only sold in person.

You can delete a location once it is empty and nothing there is promised to an order. The history of its stock stays. What comes back later from an order that left from there is added to your first location.

## Bundles

A [bundle](bundles.md) isn't on the **Inventory** page, because it has no stock of its own. Selling one takes the stock of everything that's in it.

## Changing a count

Open **Products**, then **Inventory**, find the product by name or SKU, and select the number at a location. Enter the units on the shelf, including any that are promised to an order or a [repair](repair-parts.md), and a reason if you like, such as Damaged.

Select the product to see everything that changed its stock: orders, returns, counts, and sales on other channels, with the order and the member of staff.

## Selling what you make yourself

Say you print model kits when someone orders one, but you also made 20 for a train show and came home with 6. You can sell those 6 first, and go back to making them to order once they're gone.

1. Open the product, and in its variant, turn on **Count stock** and **Make more when it runs out**.
2. Enter what's on your shelf under **Products**, then **Inventory**. If you don't have any, leave it at 0.

From then on, every order takes what you have. If someone orders 3 and you have 1, that one is held for them and the other 2 are made to order. The order says so, and so do the checkout and the confirmation email, because your customer may have to wait a little longer. With [Bambuddy](bambuddy.md) or [Printago](printago.md), only those 2 are printed.

- **If an order is canceled**, or nobody pays for it, what it took from your shelf is for sale again. Prints that haven't started leave the queue. If something was already printed, add it under **Inventory**, and the next order gets it.
- **If something comes back** and you put it in stock with a refund, it's on your shelf, even if you made it for that order.
- **Stock you add later** goes to new orders. An order that's already waiting for a print keeps waiting for it. To send that order one from your shelf instead, choose **Don't print** on the order, send it, and lower the count by one.
- **Other places you sell**, such as Square, Shopify, and Etsy, only hear about what's on your shelf. They stop selling at zero.

These products don't show up as low stock, since they never sell out.

## How stock is kept from selling twice

When a shopper continues to payment, Slate holds the items for 35 minutes. Nobody else can buy them in that time. If the shopper doesn't pay, the order is canceled and the stock goes back on sale.

Holding happens in the database, so two shoppers who want the last one can't both get it. [Square](square.md) hears about held stock too, usually within seconds. A sale at the counter in that moment can still overlap with one online, because nothing can hold what is on the shelf.

## Showing shoppers how many are left

Shoppers always see whether something is in stock. If you'd like them to see that you're down to the last two, open **Website**, then **Settings**, and look for **Show how many are left**. You can show the number always, or only when there are a few left, and you decide how many a few is.

It counts what's in stock online right now, so not what is held for someone who is paying, or what is in a location that only sells in person. With [several stores](stores.md), each one has its own choice. A site that someone built for you has to use the number, so ask them if nothing changes.

## Low stock

**Home** shows how many variants have 3 or fewer left. Slate can also email you when something gets that low. Turn that on under [your alerts](staff.md#alerts).
