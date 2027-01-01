# Building a storefront

A storefront is any website that uses Slate's [storefront API](storefront-api.md). It shows products and keeps a cart, then sends the shopper to the checkout that Slate hosts.

| You want | Use |
| :-- | :-- |
| A shop to start from | The [Astro starter](../templates/astro) |
| Your own site in Astro, Next.js, TanStack Start, or anything else in JavaScript | The [SDK](../packages/storefront) |
| A WordPress site | The [plugin](wordpress.md) |
| Another language | The [storefront API](storefront-api.md) directly |

## How the parts work together

1. Your site asks Slate for products and collections, and shows them the way you like.
2. When a shopper adds something, the site starts a cart in Slate and remembers its token.
3. The cart has a `checkout_url`. Send the shopper there to pay.
4. Slate takes the payment, shows the order, and sends the emails. **Continue shopping** leads back to your site.

Prices and stock are always checked by Slate, so nothing that happens in the browser can change what a shopper pays.

## What a shop needs

- A page for each product, at an address that ends in its handle. `/products/{handle}` matches the [usual redirects](redirects.md#moving-to-slate) and the [product feeds](google-shopping.md).
- A page for each collection, such as `/collections/{handle}`
- Your [pages and blog](website.md), at `/pages/{handle}` and `/blog/{handle}`, your [events](events.md), at `/events/{handle}`, and any [guides](repair-guides.md#share-a-guide-with-your-customers) you share, at `/guides/{handle}`
- A cart
- A 404 page

You don't need a checkout or an order page, because Slate has both. An account page and reviews are up to you. The storefront API has [what they need](storefront-api.md#accounts), and shoppers can order without either.

## Previews

When staff choose [**Preview**](products.md#previewing-a-product) for a product that shoppers can't see, Slate opens the product's usual address on your site and adds `slate_preview` to it, such as `/products/stoneware-mug?slate_preview=eyJpdiI6...`. Pass that on when you ask Slate for the product:

```ts
const preview = url.searchParams.get('slate_preview') ?? undefined;
const product = await slate.products.get(handle, { preview });
```

`product.preview` is then `true`. Say on the page that it's a preview, and turn off the button that adds it to the cart, because Slate won't sell it yet. If your site keeps pages in a cache, leave the ones with `slate_preview` out, and keep search engines away from them with `noindex`.

A static site has no page for a product it wasn't built with, so it needs one page that gets the product in the browser. The [Astro starter](../templates/astro) has that at `/preview`, and its other pages send visitors with a `slate_preview` there.

Slate finds the address with **Product page address** under **Website**, then **Settings**. Change it there if your products aren't at `/products/{handle}`.

## When the store is down

If your site is hosted [somewhere else](hosting.md#hosting-it-somewhere-else), it stays up when your Slate server is down, and shoppers can still look around. Tell them that they can't check out for the moment, so nobody fills a cart and gets stuck. The [Astro starter](../templates/astro) does this already. It shows a line under the menu, hides the button to the checkout, and puts everything back once the store answers. In a site of your own, `createStatus` in the [SDK](../packages/storefront#when-the-store-is-down) tells you when to do the same.

A site without the SDK can ask for `/api/storefront/store` now and then. No answer, or one with a status of 500 or more, means that the store is down.

## Next

- [The storefront API](storefront-api.md) walks through a cart with plain requests.
- [Hosting your storefront](hosting.md) puts the site online, on your Slate server or elsewhere.
