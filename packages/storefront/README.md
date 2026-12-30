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
const news = await slate.posts.list({ tag: 'News' }); // slate.pages, slate.events, and slate.guides work the same way

const medium = findVariant(tee, { Size: 'Medium' });
medium && formatMoney(medium.price, currency); // "$28.00"
```

To let staff [preview a product](../../docs/storefronts.md#previews) before shoppers can see it, pass on the `slate_preview` in your page's address: `slate.products.get('everyday-tee', { preview })`.

For a page that your site doesn't have, `slate.redirects.find('/old/address')` returns where it leads now, or `null`.

`srcset(image)` lists the smaller versions of an image, so that browsers download only what they need:

```tsx
<img src={image.url} srcSet={srcset(image)} sizes="(min-width: 40rem) 20rem, 100vw" alt={image.alt} />
```

### Galleries

`mediaOf(product)` lists the images and videos of a product, in the order that the staff chose. Render each one, all but the first hidden, and mark them for `createGallery`, which shows one at a time, plays videos that play by themselves, and loads YouTube and Vimeo only after a click:

```ts
import { createGallery } from '@slate-commerce/storefront';

const gallery = createGallery(document.querySelector('.gallery')!);
gallery.showImage(variant.image); // when a shopper chooses a variant
```

| Attribute | On |
| :-- | :-- |
| `data-slate-slide` | Every slide. An image has its `url` as the value. |
| `data-slate-loops` | A `<video>` that plays by itself. Give it `controls` too, for browsers that don't let it. |
| `data-slate-embed` | A `<button>` with the cover, and `embed.url` as the value |
| `data-slate-thumb` | The buttons that choose a slide, in the same order |

The Astro starter's [`Gallery.astro`](../../templates/astro/src/components/Gallery.astro) is a complete example.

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

To pass on what a shopper asks for, such as a name to engrave, add properties. Pass a line's own `properties` when you change or remove it, because the same variant with others is another line:

```ts
await cart.add(ring.id, 1, [{ name: 'Engraving', value: 'Ada' }]);
await cart.setQuantity(line.variant_id, 2, line.properties);
```

To sell a subscription, pass the ID of one of the product's `subscription_plans` after the properties. `planPrice` works out what the shopper pays each time. A line's plan belongs to it too, so pass that again when you change it:

```ts
const [plan] = coffee.subscription_plans;
planPrice(bag.price, plan);
await cart.add(bag.id, 1, [], plan.id);
await cart.setQuantity(line.variant_id, 2, line.properties, line.plan?.id);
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

## When the store is down

A site that you host somewhere else stays up when your Slate server doesn't. `createStatus` tells you about it, so that shoppers hear they can look around but can't check out right now:

```ts
import { createStatus } from '@slate-commerce/storefront';

const status = createStatus(slate);

status.subscribe(() => {
    notice.hidden = status.getState().open;
});
status.watch();
```

It asks Slate at most once a minute for each visitor, and every 30 seconds while the store is down. One failed request doesn't count, and neither does a visitor who is offline. Hide your link to the checkout while `open` is false, and load the cart again once it's back. When a request of your own fails, `await status.back()` tells you when to try it again. In React, use `useStatus(status)`.

## Accounts

`createAccount` signs customers in with a code from their email, and remembers them between visits. Give it the cart, so that the checkout knows who is ordering.

```ts
import { createAccount } from '@slate-commerce/storefront';

const account = createAccount(slate, { cart });

account.subscribe(() => render(account.getState())); // { account, ready, busy, error }
await account.load();

await account.requestCode('ada@example.com');
await account.signIn('123456');
```

`account.getState().account` is `null` for a guest. `update`, `saveAddress`, `deleteAddress`, and `signOut` change it. While someone is signed in, `slate.account.orders()` and `slate.account.reviews()` list what is theirs, and so do `subscriptions()`, `repairs()`, `tickets()`, `tradeIns()`, `consignments()`, and `storeCredit()`. If you'd rather not build an account page, link to the `account_url` of `slate.store()`, which is Slate's own. In React, use `useAccount(account)`.

Customers can get their code by text once they've confirmed a phone number. While someone is signed in, `slate.account.requestCodePhone(phone)` texts them a code, and `slate.account.confirmCodePhone(code)` saves the number. After that, `account.requestCode(email, { byText: true })` texts the code instead of emailing it. Offer that when `account.getState().canText` is true, and tell people to look at their email too, because the code goes there when it can't be texted.

Someone who buys for a business account can have other prices. When `account.company?.own_prices` is true, ask for them and show those instead. The cart and the checkout have them already.

A business can ask for such an account with `slate.applyForWholesale(...)`. Show a form for it when the store's `wholesale_text` isn't null.

```ts
const prices = await slate.account.prices([product.id]);
const own = withPrices(product, prices); // the same product, with other prices
const { minimum_quantity, case_quantity, tiers } = prices[0]; // sold by the case, and cheaper from a quantity up
```

## Reviews

```ts
const { data, average, stars, meta } = await slate.reviews.list('stoneware-mug', { sort: 'highest' });
await slate.reviews.submit('stoneware-mug', { rating: 5, title: 'My favorite mug' }); // when signed in
```

A new review isn't in the list until the staff publish it. What customers write is plain text, so never use it as HTML.
