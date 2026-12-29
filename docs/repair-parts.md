# Repair parts

There's nothing worse than opening up a console and finding out that the last drive went into someone else's. Slate keeps track of which parts you have, which repair needs them, and what's time to order. You'll find **Parts** under **Repairs** once an owner switches on **Repairs** under **Modules**.

## Adding a part

A part is a product like any other, so it has a price, a SKU, a barcode, and stock at each of your locations. Open **Parts** and choose **Add a part**. Then find something you already sell, or enter a new part. New parts start out as draft products, so shoppers won't see them. If you'd like to sell one too, publish it under **Products**.

It helps to fill in a few more things:

- **Supplier** and **Their SKU** are there for when you order it. You can add your suppliers on the same page.
- **Cost** is what you pay for one. Slate updates it when a delivery comes in.
- **Order more at** is how many you have left when Slate tells you it's time to order. Leave it empty for parts that you only buy when a repair needs one.
- **How many at a time** is how many Slate suggests you order.

To enter what's on your shelf now, [change the count](inventory.md#changing-a-count) under **Inventory**.

## Using parts on a repair

On the repair, find the part by its name, SKU, or barcode. You can use anything you sell, even if it isn't on your list of parts. If it's something you never keep, choose **Add a part you don't stock**.

| When the repair is | Its parts are |
| :-- | :-- |
| Received, Waiting for approval | Still free for others |
| Being repaired, Waiting for parts | Held, so nobody sells or uses them |
| Ready to pick up, Picked up | Taken out of your stock |
| Canceled | Back in your stock |

If a part didn't survive a repair that you canceled, lower the count yourself.

It's fine to put a part on a repair when you don't have it yet. The repair tells you how many are missing and how many are on order. When they come in, the oldest repair gets them first. Your list of repairs says **The parts are here** next to each waiting repair that you can get back to.

## Ordering

Choose **Order parts**. You'll see what your repairs are missing and what's running low, with how many to order. Anything that's already on its way is left out. Pick a supplier to see only what you buy from them, and change the list however you like.

Slate doesn't send the order for you. Place it with your supplier, then save it here so everyone in the shop knows it's coming.

## When a delivery arrives

1. Open the order under **Parts**, **Orders**.
2. Count what's in the box, and enter how many you got of each part.
3. Choose **Add to stock**.

If something's missing, the order stays open for the rest. If you know it won't show up, choose **The rest isn't coming**.

## Good to know

- Everyone on your staff can use, order, and receive parts. Only owners and managers can add parts and suppliers, or change what a part costs.
- If you [sync](sync.md) with a point of sale system, it hears about the parts that you use and receive, just like any other change to your stock. We haven't tried this with a real Lightspeed account yet.
