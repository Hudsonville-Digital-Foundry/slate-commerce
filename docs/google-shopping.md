# Listing products on Google, Facebook, Pinterest, and ChatGPT

The **Product feeds** module lists your active products for other places to pick up. Google, Meta (for Facebook and Instagram), Pinterest, and ChatGPT each fetch a feed in the format they read, and send shoppers back to your shop to buy.

> [!NOTE]
> The feeds follow what each platform asks for, but none of them has been through a real account yet. Check the first import for warnings.

## Connecting

1. In Slate, open **Modules**, then **Product feeds**.
2. Check **Product page address**. It should match your storefront, such as `/products/{handle}`. Slate replaces `{handle}` with each product's handle.
3. Do you sell things without a vendor? See [Brands](#brands).
4. Switch it on, and copy the address you need:

| For | Address |
| :-- | :-- |
| Google | `https://your-store/feeds/google.xml` |
| Facebook and Instagram | `https://your-store/feeds/meta.xml` |
| Pinterest | `https://your-store/feeds/pinterest.xml` |
| ChatGPT | `https://your-store/feeds/chatgpt.jsonl.gz` |

If you have [several stores](stores.md), each has its own feeds at its own address.

### Google

In Merchant Center, add the address as a scheduled fetch.

### Facebook and Instagram

In Meta's Commerce Manager, add a data source to your catalog and choose a scheduled feed. Meta fetches it every hour at most.

### Pinterest

With a business account, add the address as a data source for your catalog.

### ChatGPT

1. Claim your business with OpenAI and verify who you are. OpenAI explains how in its [onboarding guide](https://developers.openai.com/commerce/product-feeds/onboarding), and decides who gets in.
2. Choose the countries you sell to there, and enter the same ones in Slate under **Countries you sell to on ChatGPT**. OpenAI's usual setup is for the US. Ask them before you add others.
3. Give OpenAI the address as a hosted feed.

Shoppers find your products in ChatGPT and pay in your shop. Slate doesn't offer checkout inside ChatGPT.

## What's in the feeds

- Each variant is listed on its own, grouped by product, with its price, sale price, images, and stock. Its own image goes first, if it has one. All but ChatGPT also get its weight.
- Options called Color, Size, or Material are sent as just that.
- Products without an image or a price are left out, because the platforms don't take them.
- Your pictures go out the way you uploaded them. JPEG and PNG work everywhere, and Meta and ChatGPT don't ask for anything else.
- A barcode is sent when it's a real product number (a UPC, EAN, or ISBN). Slate leaves out ones with a typo and the ones your register printed itself.

### New or used

Each place wants to know whether something is new, used, or refurbished. Slate works it out like this:

1. What you choose under **Condition** on the product's page always counts.
2. Otherwise, Slate looks at an option called Condition. New, Sealed, and New in box are new. Anything else, such as Very Good or Like New, is used. Refurbished speaks for itself.
3. [Singles](singles.md) have that option already, so they're used, and so are graded cards. Google only calls something new while it's in its unopened packaging.
4. [Trade-ins](trade-ins.md) and [consignment](consignment.md) go by the condition you wrote down. If you left it empty, they're used.
5. Everything else is new.

So if you typed in a used console yourself, open it and choose **Used**. These places can turn down products, or a whole account, over a wrong condition.

### Brands

The vendor is sent as the brand. Facebook and Instagram want a brand or a barcode for everything, and ChatGPT always wants a brand.

If you make your products yourself, put your store's name under **Brand for products without a vendor**. If you don't, leave that empty and fill in the vendor on each product, because a wrong brand can get a product turned down.

## Stock that sells while nobody's looking

The copy that Google and the others have can be a day old. Set **Units to hold back** to list a product as out of stock there while you still have a few left. It doesn't change what your own shop sells.
