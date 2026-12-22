# Stock and locations

Slate counts each variant at each place you keep it, and keeps a record of every change.

## Locations

Add a shop, a back room or a warehouse under **Settings**, then **Locations**.

- **Order** decides where online orders take their stock from. Slate uses the lowest number first, and moves on when that location doesn't have enough.
- **Sell this stock online** decides whether shoppers on your site can buy what is there. Turn it off for stock that is only sold in person.

## Changing a count

Open **Inventory**, find the product by name or SKU, and select the number at a location. Enter the units on the shelf, including any that are promised to an order but not sent yet, and a reason such as Counted or Damaged.

Select the product to see everything that changed its stock: orders, returns, counts and sales on other channels.

## How stock is kept from selling twice

When a shopper continues to payment, Slate holds the items for 35 minutes. Nobody else can buy them in that time. If the shopper doesn't pay, the order is canceled and the stock goes back on sale.

Holding happens in the database, so two shoppers who want the last one can't both get it. [Square](square.md) hears about held stock too, usually within seconds. A sale at the counter in that moment can still overlap with one online, because nothing can hold what is on the shelf.

## Low stock

**Home** shows how many variants have 3 or fewer left.
