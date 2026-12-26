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

- A page for each product, at an address that ends in its handle. `/products/{handle}` matches the [usual redirects](redirects.md#moving-to-slate) and the [Google feed](google-shopping.md).
- A page for each collection, such as `/collections/{handle}`
- Your [pages and blog](website.md), at `/pages/{handle}` and `/blog/{handle}`, your [events](events.md), at `/events/{handle}`, and any [guides](repair-guides.md#share-a-guide-with-your-customers) you share, at `/guides/{handle}`
- A cart
- A 404 page

You don't need a checkout or an order page, because Slate has both. An account page and reviews are up to you. The storefront API has [what they need](storefront-api.md#accounts), and shoppers can order without either.

## Next

- [The storefront API](storefront-api.md) walks through a cart with plain requests.
- [Hosting your storefront](hosting.md) puts the site online, on your Slate server or elsewhere.
