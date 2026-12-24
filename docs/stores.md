# Several stores

One installation can run several stores for one company, such as a game shop and a soda brand. Each has its own address and storefront, and you manage them together.

Run a separate installation for each company. Everyone who works in the admin can see every store, and payments go to one account.

## What each store has

| Its own | Shared by all |
| :-- | :-- |
| Name, address and the sender of its emails | Payment accounts and other modules |
| The products it sells | Stock, locations and boxes |
| Collections and discount codes | Prices and the products themselves |
| Delivery rates | Tax rates |
| Orders and carts | Customers and their sign-in |
| Site, pages, blog, and redirects | Staff |
| Connections to Shopify, Lightspeed, WooCommerce and other systems | Currency |

A few things have to be different in every store, because they are kept together: product and collection handles, and discount codes. Orders share one series of numbers.

A customer signs in with the same email address everywhere, and sees only the orders of the store they are in.

## Adding a store

1. Point its domain at your server.
2. Add the domain to `SLATE_DOMAIN` in [Slate's settings](configuration.md), with a comma between them, and run `./slate restart`. Behind another web server, let that one pass the domain on to Slate instead, with its `Host` header.

   ```ini
   SLATE_DOMAIN=shop.example.com, sodas.example.com
   ```

3. In the admin under **Stores**, choose **Add store**. Only owners can.
4. Add delivery rates for it under **Settings**. A store without one can't send anything.
5. Choose its products: on a product's page, under **Sold in**. A product can be in several stores, and sells from the same stock in each.
6. [Deploy its site](hosting.md), or point a storefront that you host elsewhere at the new address.

Your first store keeps its name and address in the [settings on the server](configuration.md).

## Working on one of them

With more than one store, the menu of the admin starts with the store you are working on. Collections, discounts, delivery rates, redirects, imports, the site and new sync connections are about that store. Orders, products and the home page show all stores, with a filter.

A new product is sold in the store you are working on, until you choose others.

## Emails

Order emails and sign-in codes carry the name and address of the store they are about. Give the store a sender of its own under **Stores**, once your email provider has confirmed that domain. Otherwise they come from `MAIL_FROM_ADDRESS`, with the store's name.

[Marketing emails](marketing.md), sign-up forms and stock alerts only work in the first store for now.

## Syncing with other systems

Each [connection](sync.md) belongs to one store. Slate only sends it the products which that store sells, and the orders it copies belong to that store. New products from it are sold there. The first store can follow Lightspeed while another store has no connection at all.

To connect an account for another store, choose that store in the menu before you add the connection.

## For developers

A storefront uses the [storefront API](storefront-api.md) at its own store's address, which is how Slate knows the store. It gets only that store's products, collections and delivery rates.

The [admin API](admin-api.md#several-stores) reaches every store with one key, and so do [webhooks](webhooks.md). Webhook addresses at Stripe, PayPal and Square stay those of your first store.

On the server, `./slate stores:list` shows the number of each store. `site:deploy`, `import:shopify` and `import:woocommerce` take one, such as `./slate site:deploy dist --store 2`.

## Deleting a store

You can delete a store while nothing belongs to it. One that had orders stays, because its orders do. Take its products and site away instead.

After you add a second store, [`./slate rollback`](updating.md#going-back) refuses to go back to a version that only knows one.
