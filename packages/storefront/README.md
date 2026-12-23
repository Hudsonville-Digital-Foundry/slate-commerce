# Slate storefront SDK

Build a shop on [Slate](../../README.md) with any JavaScript framework. It has no dependencies, works in browsers and on servers, and has types for the whole storefront API.

It isn't published to npm yet. Build it with `npm install` in this folder, then add it to your project with `npm install ../path/to/packages/storefront`.

## Reading products

```ts
import { createClient, findVariant, formatMoney } from '@slate-commerce/storefront';

const slate = createClient({ url: 'https://shop.example.com' });

const { currency } = await slate.store();
const { data: mugs, meta } = await slate.products.list({ search: 'mug' });
const everything = await slate.products.all(); // for building a static site
const tee = await slate.products.get('everyday-tee');

const medium = findVariant(tee, { Size: 'Medium' });
medium && formatMoney(medium.price, currency); // "$28.00"
```

For a page that your site doesn't have, `slate.redirects.find('/old/address')` returns where it leads now, or `null`.

`srcset(image)` lists the smaller versions of an image, so that browsers download only what they need:

```tsx
<img src={image.url} srcSet={srcset(image)} sizes="(min-width: 40rem) 20rem, 100vw" alt={image.alt} />
```

Leave `url` out when Slate hosts your site. A failed call throws a `SlateError` with a `status` and, for invalid input, `errors` by field.

## The cart

`createCart` remembers the shopper's cart between visits, sends changes one at a time, and starts a new cart once the old one is ordered.

```ts
import { createCart } from '@slate-commerce/storefront';

const cart = createCart(slate);

cart.subscribe(() => render(cart.getState())); // { cart, busy, error }
await cart.load();
await cart.add(medium.id);
```

Send the shopper to `cart.getState().cart.checkout_url` to pay.

In React:

```tsx
import { useCart } from '@slate-commerce/storefront/react';

function CartLink() {
    const { cart: current } = useCart(cart);

    return <a href="/cart">Cart ({current?.lines.length ?? 0})</a>;
}
```

`cart` works in the browser only. Create it in a module that your client components share.
