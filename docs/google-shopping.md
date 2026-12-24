# Listing products on Google

The Google Shopping module publishes a feed of your active products at `/feeds/google.xml`, which Google Merchant Center fetches.

> [!NOTE]
> The feed follows Google's format, but hasn't been through a real Merchant Center account yet.

## Connecting

1. In Slate, open **Modules**, then **Google Shopping**, and switch it on.
2. Check **Product page address**. It should match your storefront, such as `/products/{handle}`. Slate replaces `{handle}` with each product's handle.
3. In Merchant Center, add `https://your-store/feeds/google.xml` as a scheduled fetch.

## What Google gets

- Each variant is listed on its own, grouped by product, with its price, sale price, weight, images, and stock. Its own image goes first, if it has one.
- Products without an image are left out, because Google rejects them.
- The vendor is sent as the brand. A barcode is sent when it has 8, 12, 13, or 14 digits.
- Everything is listed as new.

## Stock that sells while Google isn't looking

Google's copy of the feed can be a day old. Set **Units to hold back** to list a product as out of stock on Google while you still have a few left. It doesn't change what your own shop sells.
