# Several stores

Say you own a game shop, and you also sell craft sodas under another name. You don't need a second Slate for that. One installation can run both, each with its own address and website, and you look after them in one admin.

They do have to belong to the same company. Payments go to one account, and your stores share their products, stock, and customers. You can [limit someone to certain stores](staff.md#limiting-someone-to-certain-stores), but they'll still see what the stores share if their role lets them. If you're setting up Slate for somebody else's business, give them an installation of their own.

## What each store has

| Its own | Shared by all |
| :-- | :-- |
| Name, address, and the sender of its emails | Payment accounts and other modules |
| The products it sells | Stock, locations, and boxes |
| [Prices](#prices), if you want | The products themselves |
| Collections and discount codes | [Price lists and business accounts](wholesale.md) |
| Delivery rates, and whether [prices include tax](checkout.md#prices-that-include-tax) | Tax rates |
| Orders and carts | Customers, their sign-in, and their [store credit](store-credit.md) |
| [Applications](wholesale.md#applications) for a business account, and their form | [Staff](staff.md), unless you limit someone to certain stores |
| Site, pages, blog, and redirects | |
| Connections to Shopify, Lightspeed, WooCommerce, and other systems | Currency |
| [Rewards](rewards.md) and the points customers have | |
| [Text messages](texts.md#several-stores), their phone number, and who agreed to them | |
| Trade-ins and the rates you set for certain items, consignment, repairs, and lots of singles | |
| [Marketing](#marketing): subscribers, campaigns, automatic emails, and social media accounts | |

Product handles, collection handles, and discount codes can't be used twice, even in different stores. If the game shop has a `SUMMER` code, the soda shop needs another one. Orders share one series of numbers.

Your customers sign in with the same email address everywhere, and see only the orders of the store they're in.

## Adding a store

1. Point its domain at your server.
2. Add the domain to `SLATE_DOMAIN` in [Slate's settings](configuration.md), with a comma between them, and run `./slate restart`. If another web server sits in front of Slate, have it pass the new domain on too, with its `Host` header.

   ```ini
   SLATE_DOMAIN=shop.example.com, sodas.example.com
   ```

3. In the admin under **Settings**, then **Stores**, choose **Add store**. Only owners can.
4. Add delivery rates for it under **Settings**. Until you do, it can't send anything.
5. Choose its products: on a product's page, under **Sold in**. You can sell the same product in several stores. They all take it from the same stock.
6. [Deploy its site](hosting.md), or point a storefront that you host elsewhere at the new address.

## Your first store

The installer asked for the name of your first store. To change it, open **Settings**, then **Stores**, and choose **Edit**. That's also where you say where its site is, if you [host that somewhere else](hosting.md#hosting-it-somewhere-else), and where answers to its emails go.

Once you've saved it there, Slate stops reading `APP_NAME` and `STOREFRONT_URL` in the [settings on the server](configuration.md), so there's one place to look. Its address stays on the server, because Slate and its HTTPS certificate need it before anything else runs. [Changing the address](configuration.md#changing-the-address) explains how.

## Prices

A product costs the same in every store until you say otherwise. To charge something else in one of them:

1. Under **Wholesale**, then **Price lists**, make a [price list](wholesale.md#price-lists) for the store. Take a percentage off everything, or set prices for the products that differ.
2. Turn on **Discount codes work with these prices** if you want to use codes there.
3. Under **Stores**, edit the store and choose the list under **Prices**.

Anyone who shops there now sees and pays those prices. A business account with a price list of its own still gets that one, so the public can buy a bottle at your public price while the shops you supply order cases at theirs.

Leave case sizes and smallest quantities off a list for the public. The cart sticks to them, but a storefront only tells shoppers about them after they sign in to a business account.

Your first store always has the products' own prices, and so does everything that Slate [sends to other systems](sync.md).

## Working on one of them

Once you have a second store, the menu of the admin starts with the one you're working on. Collections, discounts, delivery rates, redirects, imports, rewards, marketing, text messages, the site, and new sync connections are about that store. Orders, products, trade-ins, consignment, repairs, and the home page show all stores, and you can filter them.

What you add belongs to the store you're working on. That goes for a new product, for an [order you enter](wholesale.md#entering-an-order-yourself), and for a repair or trade-in that you take in at the counter. You can change where a product is sold, but a repair stays with its store.

## Emails

Order emails, repair updates, and sign-in codes carry the name and address of the store they're about. You can give each store its own sender under **Stores**, once your email provider has confirmed that domain. Until then they come from the address you chose under **Email**, with the store's name.

## Marketing

Someone who wants news about board games didn't ask for news about sodas. So people say yes to each store's [marketing emails](marketing.md) separately, and unsubscribing from one doesn't touch the other. A customer's page shows where they stand with each store.

A new store starts with no subscribers, and with its automatic emails switched off. Choose it in the menu, open **Marketing**, then **Settings**, and fill in its postal address before you send anything. Its campaigns, segments, sign-up form, stock alerts, and [social media accounts](social-media.md) are its own too. Emails show the store's name, sender, and prices.

Two things count everywhere. When an email bounces for good, or someone marks one as spam, all your stores stop writing to that address. And you only [connect SendGrid or Resend](marketing.md#bounces-and-complaints) once, unless you give [marketing its own account](marketing.md#keeping-receipts-apart-from-marketing).

## Syncing with other systems

Each [connection](sync.md) belongs to one store. Slate only sends it the products that store sells, and the orders it copies belong to that store. Products that come in from it are sold there too. So your game shop can follow Lightspeed while the soda shop isn't connected to anything. The same goes for [eBay](ebay.md) and [Etsy](etsy.md): you can list what the connection's store sells.

To connect an account for another store, choose that store in the menu before you add the connection.

## For developers

A storefront uses the [storefront API](storefront-api.md) at its own store's address, which is how Slate knows which store it's for. It gets only that store's products, prices, collections, and delivery rates.

The [admin API](admin-api.md#several-stores) reaches every store with one key, and so do [webhooks](webhooks.md). Webhook addresses at Stripe, PayPal, and Square stay those of your first store.

On the server, `./slate stores:list` shows the number of each store. `site:deploy`, `import:shopify`, and `import:woocommerce` take one, such as `./slate site:deploy dist --store 2`.

## Deleting a store

You can delete a store as long as nothing belongs to it. Once it has had an order it stays, because the order has to. Take its products and site away instead.

After you add a second store, [`./slate rollback`](updating.md#going-back) refuses to go back to a version that only knows one.
