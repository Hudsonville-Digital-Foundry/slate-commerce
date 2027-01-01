# Products and collections

Add products in the admin under **Products**, bring them in from [the system you use now](moving.md), or use the [admin API](admin-api.md).

## Products

| Field | What it does |
| :-- | :-- |
| Status | Shoppers only see **Active** products. **Draft** is for products you are still working on, and **Archived** for ones you have stopped selling. |
| [Description](#descriptions) | Shown on the product's page. |
| Images and videos | The product's [gallery](#images-and-videos) |
| Vendor, type, and tags | For your storefront to sort and filter by. Your [product feeds](google-shopping.md) use the vendor as the brand. |
| Condition | New, used, or refurbished, for your [product feeds](google-shopping.md#new-or-used). You can leave it to Slate. |
| Handle | The last part of the product's address. |
| Search title and description | What a search engine shows, when it should differ from the product's own. |

### Previewing a product

Want to see how a product looks before anyone else does? Save it and choose **Preview** at the top of its page. Your shop opens with the product in it, even while it's a draft or archived. You see what you saved last, so save again before you look at a change.

- The link works for a week, for anyone you send it to. That's handy when somebody else has to approve the photos. Choose **Preview** again for a new link.
- Shoppers don't come across it. The product isn't in your lists, your search, or your sitemap, and nobody can buy it from the preview.
- Once the product is active, the button says **View in shop** and opens the page that shoppers get.
- With [several stores](stores.md), you see it in the store you're working on, or in one that sells it if that store doesn't.

This works in the [Astro starter](../templates/astro) and the [WordPress plugin](wordpress.md). A site of your own needs [a few lines for it](storefronts.md#previews).

## Descriptions

Write a product's description the way you'd write a document. The buttons above the text give you headings, bold, lists, links, tables, and pictures, and the usual shortcuts work too, like Ctrl+B (or ⌘B on a Mac) for bold. You can also paste from Word, Google Docs, or another website. Your headings and lists come along, and the fonts and colors stay behind so the text matches your shop.

If you'd rather write HTML, choose the **HTML** button. It's also the way to edit a description that you brought from another system with styles or code of its own. The editor can't show those, and it tells you when a description has some. They stay as they are until you change the text in the editor.

Styles, videos, and embedded players show up in your shop. Scripts and forms don't, because your site and the admin can share an address, and a script in a description could then do things in the admin. If you need one, such as a size calculator, have it built into your site instead.

Pictures are handy for things like a size chart. Photos and videos of the product itself belong in the gallery below, where shoppers look for them first.

The descriptions of collections work the same way.

## Images and videos

A gallery mixes these in any order. Shoppers see the first one first. Describe what each shows, for shoppers who use a screen reader.

| | |
| :-- | :-- |
| Images and animations | JPEG, PNG, WebP, GIF, or AVIF, up to 10 MB each |
| Videos | MP4, WebM, or MOV, up to 500 MB and 10 minutes each |
| YouTube and Vimeo | The link to the video. Your shop loads nothing from them until a shopper clicks to play. |

- **Slate prepares the files.** It makes [smaller versions of images](images.md), and [converts videos and GIFs](images.md#videos-and-animations) in the background. You can save the product and leave the page meanwhile. Shoppers see a video once it's ready.
- **Play by itself, without sound** repeats a short video, like an animation. The file is usually much smaller than a GIF. Shoppers who asked their device for less motion get a play button instead.
- **Choose cover** picks the image that shows until a video plays. Without it, Slate takes one from the video, or the one that YouTube or Vimeo has.
- The first image is also the one in lists of products, in the cart, and in your [product feeds](google-shopping.md). If a product has only videos, their covers are used.

## Variants

A product can have up to three options, such as size and color. Each combination you sell is a variant with its own price, SKU, barcode, and stock.

Slate makes the variants for you:

1. Choose **Add option** and name it, such as Size.
2. Under **Values**, type `S, M, L` and press Enter.
3. Do the same for the next option, such as Color. You get a variant for every combination.
4. Set the prices and SKUs. **One price for all** and **Fill in** save you some typing, and the arrow on a variant shows the rest of what you can set.
5. Remove the combinations you don't sell, and choose **Save**.
6. Count your [stock](inventory.md) under **Products**, then **Inventory**. New variants start at zero.

When you change the options later:

- **A new value** makes only its own variants. The ones you have keep their stock and SKUs, and the ones you removed stay away. Each new variant copies its price and settings from the one that's most like it, so check those before you save.
- **A new option** gives its first value to the variants you already have, along with their stock. If you add Color to a shirt you sell in three sizes and type Red first, everything you have in stock counts as red.
- **To rename a value**, click it and type. Its variants keep their stock.
- **Removing a value** removes its variants and their stock when you save. Slate says which ones first. Changed your mind? Type the value again before you save, and they come back as they were.

Slate makes up to 250 variants for a product this way. It leaves [one-of-a-kind things](#things-that-are-one-of-a-kind) alone, and [trading cards](singles.md) get their variants from their conditions and finishes instead.

What you can set for each variant:

- **Price before a sale** is shown as the old price. Set the price itself to what shoppers pay now.
- **What it costs you** is for [reports about your profit](reports.md#profit-and-margin). See [below](#what-a-product-costs-you).
- **Count stock** keeps a count and stops sales at zero. Turn it off for things that never run out.
- **Make more when it runs out** is for things you make yourself. Orders use up your stock first, and the rest is made to order. See [Stock and locations](inventory.md#selling-what-you-make-yourself).
- **Needs delivery** asks the shopper for a delivery option. Turn it off for a service or a download.
- **Weight** is for [delivery rates](checkout.md#delivery) that depend on it. Enter it in grams, kilograms, ounces, or pounds. Slate rounds it to whole grams.
- **Image** picks which of the product's images shows this variant. Your storefront switches to it when a shopper chooses the variant, and the cart and your product feeds use it too.
- **Charge tax** applies your [tax rates](checkout.md#tax).
- **One of a kind** is for something there's only one of, like a graded card or a used console. See [below](#things-that-are-one-of-a-kind).

Give every variant a SKU. Imports, [Square](square.md), and [sync](sync.md) match products by it.

To sell several products together as one, make a [bundle](bundles.md).

### Things that are one of a kind

Some things you only ever have one of: a graded card, a signed comic, or the used console that came in this morning. Add a variant for each, turn on **One of a kind**, and give it 1 in stock under **Inventory**. You can add up to 12 photos of that very copy, so shoppers see the scratch on the lid before they buy it.

When it sells, it leaves your shop. Orders and reports remember it, and the product's page in the admin tucks it away behind **Show what sold**. If the order is canceled, or you put the item back in stock with a refund, it's back on sale.

The product's own page stays where it is, even when you've sold every copy. Links to it keep working, and so does its place in search engines.

In the Astro starter, copies get a list of their own on the page, each with its price and photos. Shoppers can also leave their address to [hear about the next one](marketing.md#new-copies).

Trade-ins and consignment don't turn this on for you, since they sometimes add to something you have several of. You can turn it on afterwards.

### What a product costs you

Fill in what you pay your supplier for one, and Slate can tell you what you make on it. Shoppers never see it, and neither do staff without the permission **See costs and profit**.

- You don't have to type them all. Costs come along in a [CSV file](csv-files.md#products), and [sync](sync-rules.md#cost) can keep them up to date from Lightspeed or Shopify.
- Leave it empty when you don't know. Zero means that you got it for free.
- A [bundle](bundles.md) costs as much as everything in it. If the box and the ribbon cost you something too, fill in a cost for the bundle itself.
- A new cost counts from the next sale on. Orders you already have keep the cost from the day they were placed.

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

Collections group products, such as Puzzles or Under $20, so your site can give each group a page. You add them under **Products**, then **Collections**. There are two ways to fill one, and you can use both at once.

**Rules** fill it for you. Say you add the rule "Tag is puzzles". Every product with that tag is in the collection from then on, including the ones you add next year. Take the tag off, and the product is out again. You never have to come back and tidy up.

**Picking by hand** is for the odd ones that no rule finds. Search for the product at the bottom of the collection's page, or tick the collection on the product's own page. What you pick stays until you take it out, whatever the rules say.

### Writing rules

A rule can look at a product's tags, title, type, vendor, price, compare-at price, stock, weight, or variant title. With more than one rule, you choose whether a product has to fit all of them or just one. **Count products** tells you how many fit before you save.

A few things that are good to know:

- Capitals never matter. For tags, spaces and hyphens don't either, so `Video Games`, `video games`, and `video-games` are the same tag.
- One rule can take several tags or words. "Tag is toys, pins, or posters" finds products with any of the three. "Tag isn't used or damaged" leaves out products with either one.
- When all rules have to fit, rules about price, stock, weight, and variant title look for one variant that fits them all. A shirt that is $15 in large and $30 in small isn't in "small and under $20".
- Prices are the ones on the product's page. Price lists for business accounts or another store make no difference.
- Stock is what you can sell online right now. Products whose stock you don't track never run out, and neither do the ones you make to order.

Do you add products before you know what they'll cost? Add the rule "Price is more than 0", and nobody finds them for free in the meantime.

### Order, picture, and search engines

Choose which order shoppers see first: newest, oldest, title, or price. They can still pick another one if your site lets them. A picture is optional, and so are the title and description for search engines.

Deleting a collection keeps its products.

## Prices

Enter prices without tax, unless you chose that [your prices include it](checkout.md#prices-that-include-tax). Every price is in the store's one currency.

## Seeing changes in your shop

A static storefront shows new products after it is built again. See [Showing new products](hosting.md#showing-new-products) for how to rebuild when products change.
