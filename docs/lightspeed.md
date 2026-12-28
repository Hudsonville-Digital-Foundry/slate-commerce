# Moving from Lightspeed

This is for Lightspeed Retail R-Series. Slate connects to your account and copies products, stock, and sales, then keeps following them. So there is no single import: you decide how long the two stay connected.

> [!WARNING]
> Slate has read the whole catalog of one real Lightspeed account, but it has only sent changes to a simulated one. Try it with your account while Slate may only read, which is how it starts.

## Decide what Lightspeed will do

- **Lightspeed stays at the counter.** Slate runs your online store and becomes the place where you manage products. Stock is shared. This is what most stores want.
- **You leave Lightspeed.** Slate has no till of its own. To sell in person, use [Square](square.md) with Slate.

## Before you connect

1. **Look at your SKUs.** Lightspeed has three numbers that can be yours: the custom SKU, the manufacturer SKU, and the system ID. Choose the one that is filled in everywhere and that your other systems use. If you never filled in the first two, choose the system ID. Slate can read it but not change it.
2. **Clean up.** Everything that isn't archived in Lightspeed arrives in Slate.
3. **Turn off other tools** that change stock in Lightspeed, such as another sync service, before Slate starts sending. Two of them would undo each other's work.

## Connecting

1. In Slate, open **Sync**, then choose **Add connection** and **Lightspeed R-Series**. Copy the **Redirect URI** you see there.
2. Register an API client with Lightspeed, and give it that redirect URI. Back in Slate, enter the client ID and secret, and choose which number is your SKU.
3. Select **Sign in to Lightspeed R-Series** and allow access.

Slate starts to read. Products and stock come first, then sales, oldest first. Years of sales arrive in parts, which can take a while. **Sync** shows how far it is.

Nothing changes in Lightspeed until you select **Start sending** on the connection's page. See [Setting up sync](sync.md) for that and for connecting more systems.

## What to expect

| In Lightspeed | In Slate |
| :-- | :-- |
| Items | Products. A matrix becomes one product with a variant for each of its items. |
| Default price and cost | The price. The cost is only for you and your [reports about profit](reports.md#profit-and-margin). It needs [a rule](sync-rules.md#cost). |
| Manufacturer | Vendor |
| Category | Product type |
| Tags and images | The same |
| Shops | [Locations](inventory.md#locations), when Slate has no stock yet |
| Stock | What can be sold: units on a layaway are left out |
| Non-inventory items | Products without a stock count |
| Sales | [Orders](sync-rules.md#orders), with the shop where they were made. Returns are orders with a negative total. |
| Customers | Those with an email address on a sale |

Not copied: customers who never bought anything, gift cards, layaways, work orders, purchase orders, vendors, and employees. To add the other customers, export them from Lightspeed and [import them as a CSV file](csv-files.md#customers).

## Getting products ready for the web

Products arrive as drafts, because an item for the till rarely has all that a shopper wants to see.

1. Write a description for each product, and check its title. Lightspeed's description is the title.
2. Create [collections](products.md#collections) and add products to them. Categories don't become collections.
3. Check whether the item needs delivery and tax. Slate assumes both.
4. Set the status to **Active**. For many products at once, use [this script](admin-api.md#making-many-drafts-active).

Then run `./slate images:copy`, so that your images no longer depend on Lightspeed.

## Leaving Lightspeed

When you stop using it, make sure nothing is waiting under **Sync**, then open the connection and choose **Disconnect**. Products, stock, customers, and the orders that were copied stay in Slate, and Lightspeed keeps everything it has.
