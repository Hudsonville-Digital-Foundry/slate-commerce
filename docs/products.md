# Products and collections

Add products in the admin under **Products**, bring them in from [the system you use now](moving.md), or use the [admin API](admin-api.md).

## Products

| Field | What it does |
| :-- | :-- |
| Status | Shoppers only see **Active** products. **Draft** is for products you are still working on, and **Archived** for ones you have stopped selling. |
| Description | Shown on the product's page. HTML is allowed. |
| Images | JPEG, PNG, WebP, GIF or AVIF, up to 10 MB each. The first is the main one. Describe what each shows, for shoppers who use a screen reader. |
| Vendor, type and tags | For your storefront to sort and filter by. Google Shopping uses the vendor as the brand. |
| Handle | The last part of the product's address. |
| Search title and description | What a search engine shows, when it should differ from the product's own. |

## Variants

A product can have up to three options, such as size and color. Each combination you sell is a variant with its own price, SKU, barcode and stock.

- **Price before a sale** is shown as the old price. Set the price itself to what shoppers pay now.
- **Count stock** keeps a count and stops sales at zero. Turn it off for things that never run out.
- **Needs delivery** asks the shopper for a delivery option. Turn it off for a service or a download.
- **Charge tax** applies your [tax rates](checkout.md#tax).

Give every variant a SKU. Imports, [Square](square.md) and [sync](sync.md) match products by it.

## Collections

Collections group products, such as Summer or Gifts. Create them under **Collections**, then add products on each product's own page. Deleting a collection keeps its products.

## Prices

Enter prices without tax. Every price is in the store's one currency.

## Seeing changes in your shop

A static storefront shows new products after it is built again. See [Showing new products](hosting.md#showing-new-products) for how to rebuild when products change.
