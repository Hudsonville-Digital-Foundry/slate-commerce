# Moving from Square

Slate doesn't replace Square at the counter. It takes over your online store and your product list, and stays connected to Square Point of Sale. Items, stock, and sales in person then follow by themselves.

> [!NOTE]
> This has been tested against a simulated Square, not a real account yet. Go through it with a Square sandbox first.

## Before you connect

1. **Give every item variation a SKU in Square.** Slate matches by it.
2. **Start with an empty Slate** if Square has your products. When a product with the same SKU is active in both, Slate's name and price replace those in Square.
3. **Check the currency.** Both have to use the same one.

## Connecting

Follow [Selling with Square](square.md#connecting). For **Whose stock counts are right today?**, choose `square`. Connect while the shop is closed, because a sale during the first connection can be counted twice.

## What to expect

| In Square | In Slate |
| :-- | :-- |
| Items | Products, as drafts. Archived items are left out. |
| Item variations | Variants, with their price, SKU, and barcode |
| Locations | [Locations](inventory.md#locations) with the same names |
| Stock counts | The same |
| Sales from now on | [Orders](orders.md), marked as Square |

Not copied: images, categories, modifiers, customers, gift cards, loyalty points, and sales from before you connected.

To bring your customers, export them from Square and [import them as a CSV file](csv-files.md#customers).

## Getting products ready for the web

Your items are drafts, so nothing appears online by surprise. For each one you want to sell online:

1. Add images and a description.
2. Add it to [collections](products.md#collections).
3. Set the status to **Active**. For many products at once, use [this script](admin-api.md#making-many-drafts-active).

From then on, change names and prices in Slate, which sends them to Square.

## If you had a Square Online site

Slate doesn't copy it. Build a [storefront](storefronts.md), then add a [redirect](redirects.md) for each address that people link to. There is no ready-made set for Square. To add many, [import a CSV file](csv-files.md#redirects).
