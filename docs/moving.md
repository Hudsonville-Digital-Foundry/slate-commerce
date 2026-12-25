# Planning your move

You can set up Slate next to the store you have now, fill it, and only switch when you are happy with it. Nothing on these pages changes your old store unless you ask for that.

> [!WARNING]
> Slate isn't ready for live stores yet, and imports and sync have only been tested against simulated stores. Use these guides for a trial move, and read [what's ready](status.md) before you plan a date.

## Choose your guide

| You sell with | Guide | How your data gets here |
| :-- | :-- | :-- |
| Shopify | [Moving from Shopify](shopify.md) | CSV files that you export |
| WooCommerce | [Moving from WooCommerce](woocommerce.md) | Slate reads your store |
| Lightspeed Retail R-Series | [Moving from Lightspeed](lightspeed.md) | Sync, for as long as you want |
| Square | [Moving from Square](moving-from-square.md) | The Square module, which keeps both in step |
| Something else | [Importing from other systems](csv-files.md) | CSV files that you make |

## What comes along

| | Shopify | WooCommerce | Lightspeed | Square |
| :-- | :-: | :-: | :-: | :-: |
| Products, variants, and prices | Yes | Yes | Yes | Yes |
| Product images | Yes | Yes | Yes | |
| Weights and images per variant | Yes | Yes | | |
| Files of digital products | | Partly | | |
| Stock | Yes | Yes | Yes | Yes |
| Collections | Partly | Yes | | |
| Customers | Yes | Yes | Buyers | |
| Past orders | Yes | Yes | Yes | |
| Discount codes | | Yes | | |
| Redirects | Yes | | | |

"Buyers" are customers with an email address on a sale. No guide covers passwords, gift cards, subscriptions, reviews, or your theme. The [WooCommerce import](woocommerce.md) does bring reviews. Customers don't need their old password, because Slate [emails them a code](customers.md#accounts) to sign in.

## Import once, or keep both in step

An import copies what is there at that moment. [Sync](sync.md) keeps Shopify, Lightspeed, or WooCommerce connected, so that a sale in one place lowers the stock in the other.

- **You leave the old system behind:** import, check, import once more on the day you switch.
- **You keep it for a while, or for your shop floor:** connect it with sync.
- **You come from Shopify or WooCommerce and want both:** import first, then connect. An import keeps the addresses of your products, while products that sync adds get new ones made from their titles. Sync recognizes imported products by their SKU, and imported orders too.

## The steps

1. **[Install Slate](install.md)** on a server, at an address that isn't your shop's yet, such as `store.example.com`. The currency has to be the one you sell in now.
2. **Give every variant a SKU** in your old store, each a different one. Slate matches products by it.
3. **Bring your data** with your platform's guide. Read the notes that Slate lists afterwards.
4. **Copy the images** with `./slate images:copy` if the guide says so. Until then your old platform still serves them.
5. **[Set up your store](setup.md):** delivery, tax, payments, and email don't come along.
6. **Build your [storefront](storefronts.md)**, or connect [your WordPress site](wordpress.md).
7. **Add [redirects](redirects.md)** so that old links and search results keep working.
8. **Place a test order** from the product page to the refund.

## The day you switch

Pick a quiet hour.

1. Stop taking orders in the old store.
2. Import products and stock once more, or check under **Sync** that nothing is waiting. Importing again replaces changes that you made to the same products in Slate.
3. Count a few products by hand and compare.
4. Make a [backup](updating.md#backups).
5. Point your domain at the new site. If Slate's own address changes too, see [Changing the address](configuration.md#changing-the-address).
6. Open a few old links and place a real, small order.

Send or refund the orders that are still open in the old system there. Slate can't send or refund orders that it copied from a system you sync with, and it can't refund imported ones.

Keep the old store for some weeks before you close it. Then nothing is lost if you missed something.
