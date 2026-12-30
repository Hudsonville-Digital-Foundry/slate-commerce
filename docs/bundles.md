# Bundles

A bundle is several products that you sell together as one, like a gift box with a mug, a bag of coffee, and a spoon. It has its own page, price, and SKU. It doesn't have its own stock, because you never really own a gift box until someone packs it. When you sell one, the mug, the coffee, and the spoon each come off your shelf.

A pack of the same thing works too. Put six of one soda in a bundle, and you can sell singles and six-packs from the same pile without counting them twice.

## Making a bundle

1. Add a product for the bundle under **Products**, with its own title, pictures, and price.
2. Choose **Make this a bundle** in its variant.
3. Find each product by name, SKU, or barcode, and enter how many go in one bundle.
4. Choose **Save**.

Slate shows what everything would cost separately, which helps when you're picking a price. The price is yours to set, and it doesn't change when the price of something in the bundle does.

Every variant can hold something else. That's how you'd sell a small and a large gift box from one page.

A few things can't go in a bundle:

- Another bundle. Add what's in it instead.
- Something on [consignment](consignment.md), because its owner is paid for that item's own price.

A product that still has stock can't become a bundle until you set that stock to 0. To turn a bundle back into a normal product, take everything out of it. You also have to take a product out of its bundles before you can delete it.

## How many you can sell

You can sell as many bundles as you can pack with what's on the shelf. With 10 mugs and 4 bags of coffee, that's 4 gift boxes. Sell a bag of coffee by itself, and it's 3. Bundles aren't on the **Inventory** page, since there's nothing to count.

- If you don't [count the stock](products.md#variants) of something in the bundle, it never holds the bundle back. The same goes for something that you [make when it runs out](inventory.md#selling-what-you-make-yourself).
- With several locations, one location has to have everything for a bundle. A mug in the shop and coffee in the warehouse don't make a gift box, because nobody can pack it.

Delivery and weight follow from what's inside too. If anything in the bundle needs delivery, the bundle does, and it weighs as much as those things together. Tax goes by the bundle's own **Charge tax** setting and tax code, for its whole price.

## Orders, refunds, and downloads

The order lists what goes in each bundle, so whoever packs it doesn't have to look it up. Your customer sees the same list at checkout and in their emails. It's kept with the order, so you can change the bundle later without changing what someone already bought.

- **Sending.** A bundle is sent as a whole. You can send one of the two that someone ordered, but not half of one.
- **Refunds.** When you put a bundle back in stock, everything in it goes back on the shelf. If only the mug came back, refund the amount without restocking, and add the mug under **Inventory**.
- **Downloads.** Shoppers get the files of everything in the bundle, and any that you add to the bundle itself.
- **3D printing.** [Bambuddy](bambuddy.md) or [Printago](printago.md) gets a print for each thing in the bundle that you print to order.

[Wholesale prices](wholesale.md) and discount codes treat a bundle like any other product. A price list with a percentage takes it off the bundle's price.

## Selling bundles in other places

[Square](square.md), Shopify, Lightspeed, WooCommerce, and the marketplaces see a bundle as an ordinary product. Slate tells them how many you can make right now, and works it out again whenever something in the bundle sells. When a bundle sells there, Slate takes its contents from your stock.

Slate always decides the count of a bundle, even when another system is in charge of the rest of your stock. A count of a bundle that someone changes in Square is ignored, and [sync](sync.md) puts back the right number.

> [!NOTE]
> This was tested with simulated accounts, not with real ones yet.

Imports don't bring over what's in a bundle from your old store. Bundles made in Shopify come in as products that aren't counted, and WooCommerce's are skipped. Add what's in them in Slate afterwards.

## On your site

The [Astro starter](../templates/astro) lists what's in a bundle on its page and in the cart. A site that someone built for you gets the list from the [storefront API](storefront-api.md), in each variant's `bundle`. The [WordPress plugin](wordpress.md) sells bundles, but doesn't show what's in them, so mention it in the description.

## What bundles can't do yet

Shoppers can't put their own bundle together, like picking any six sodas. Slate also doesn't split a bundle's price over its contents, so your sales show the bundle, not the mug.
