# Products and collections

Add products in the admin under **Products**, bring them in from [the system you use now](moving.md), or use the [admin API](admin-api.md).

## Products

| Field | What it does |
| :-- | :-- |
| Status | Shoppers only see **Active** products. **Draft** is for products you are still working on, and **Archived** for ones you have stopped selling. |
| Description | Shown on the product's page. HTML is allowed. |
| Images and videos | The product's [gallery](#images-and-videos) |
| Vendor, type, and tags | For your storefront to sort and filter by. Google Shopping uses the vendor as the brand. |
| Handle | The last part of the product's address. |
| Search title and description | What a search engine shows, when it should differ from the product's own. |

## Images and videos

A gallery mixes these in any order. Shoppers see the first one first. Describe what each shows, for shoppers who use a screen reader.

| | |
| :-- | :-- |
| Images and animations | JPEG, PNG, WebP, GIF, or AVIF, up to 10 MB each |
| Videos | MP4, WebM, or MOV, up to 500 MB, and 10 minutes each |
| YouTube and Vimeo | The link to the video. Your shop loads nothing from them until a shopper clicks to play. |

- **Slate prepares the files.** It makes [smaller versions of images](images.md), and [converts videos and GIFs](images.md#videos-and-animations) in the background. You can save the product and leave the page meanwhile. Shoppers see a video once it's ready.
- **Play by itself, without sound** repeats a short video, like an animation. The file is usually much smaller than a GIF. Shoppers who asked their device for less motion get a play button instead.
- **Choose cover** picks the image that shows until a video plays. Without it, Slate takes one from the video, or the one that YouTube, or Vimeo has.
- The first image is also the one in lists of products, in the cart, and on Google Shopping. If a product has only videos, their covers are used.

## Variants

A product can have up to three options, such as size and color. Each combination you sell is a variant with its own price, SKU, barcode, and stock.

- **Price before a sale** is shown as the old price. Set the price itself to what shoppers pay now.
- **Count stock** keeps a count and stops sales at zero. Turn it off for things that never run out.
- **Needs delivery** asks the shopper for a delivery option. Turn it off for a service or a download.
- **Weight** is for [delivery rates](checkout.md#delivery) that depend on it. Enter it in grams, kilograms, ounces, or pounds. Slate rounds it to whole grams.
- **Image** picks which of the product's images shows this variant. Your storefront switches to it when a shopper chooses the variant, and the cart and Google Shopping use it too.
- **Charge tax** applies your [tax rates](checkout.md#tax).

Give every variant a SKU. Imports, [Square](square.md), and [sync](sync.md) match products by it.

## Selling downloads

Under **Files to download**, add the files that shoppers get when they buy a variant, up to 1 GB each. Turn off **Needs delivery** when that's all they get, or leave it on to add a file to something you send, such as a pattern with a kit.

Shoppers find their files on the page of their order as soon as they have paid, and the email about the order links to them. Slate marks a variant that is only a download as sent, so there's nothing for you to do.

- **Replace** gives the new version to everyone who bought the file before.
- Files that you add later also go to everyone who bought the variant.
- Whoever bought a file keeps it when you remove it or delete the product.
- A full refund ends the access. After a partial refund, it ends for the items that you put back in stock.

> [!NOTE]
> Anyone who has the address of an order's page can download its files. Slate doesn't limit how often or for how long, and doesn't add copy protection.

## Collections

Collections group products, such as Summer or Gifts. Create them under **Collections**, then add products on each product's own page. Deleting a collection keeps its products.

## Prices

Enter prices without tax. Every price is in the store's one currency.

## Seeing changes in your shop

A static storefront shows new products after it is built again. See [Showing new products](hosting.md#showing-new-products) for how to rebuild when products change.
