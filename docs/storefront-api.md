# The storefront API

Everything a shop needs to show products and fill a cart. It needs no key, and browsers may call it from any site. Shoppers can also [sign in](#accounts) with it. Read [APIs](api.md) for what it shares with the admin API.

| Request | |
| :-- | :-- |
| `GET /store` | The store's name and currency, what a signup form should say, whether to offer stock alerts, and `account_url`, the address of [Slate's own account page](customers.md#where-customers-find-their-account) |
| `POST /signups` | Sign someone up for [marketing emails](marketing.md#a-storefront-of-your-own) |
| `POST /stock-alerts` | Email someone once when a variant is [back in stock](marketing.md#back-in-stock) |
| `POST /copy-alerts` | Email someone once when you get [a copy they'd like](marketing.md#new-copies) |
| `GET /products` | Active products |
| `GET /products/{handle}` | One product |
| `GET /products/{handle}/reviews` | Its published reviews |
| `POST /products/{handle}/reviews` | Review it, when signed in |
| `GET /collections` | Collections, 100 at a time |
| `GET /collections/{handle}` | One collection |
| `GET /posts`, `GET /posts/{handle}` | [Blog posts](#posts-pages-and-guides) |
| `GET /pages`, `GET /pages/{handle}` | [Pages](#posts-pages-and-guides) |
| `GET /guides`, `GET /guides/{handle}` | [Repair guides](#posts-pages-and-guides) that the store shares |
| `GET /events`, `GET /events/{handle}` | [Events](#events) |
| `POST /carts` | Start a cart |
| `GET /carts/{token}` | A cart with current prices |
| `POST /carts/{token}/items` | Add units of a variant |
| `PUT /carts/{token}/items` | Set how many units there are. 0 removes the line. |
| `PUT /carts/{token}/discount` | Apply a discount code, or remove it with an empty one |
| `PUT /carts/{token}/contact` | Remember who is shopping, for [abandoned cart emails](marketing.md) |
| `POST /carts/{token}/quote` | Price the cart for an address, without saving it |
| `PUT /carts/{token}/customer` | Tell the checkout who is signed in. `DELETE` makes it a guest's cart again. |
| `POST /account/sign-ins`, `POST /account/sessions` | [Sign in](#accounts) |
| `GET /account` and below | The account of whoever is signed in |
| `GET /redirects?path=/old/address` | Where an old address leads now, or 404 |

All of them start with `/api/storefront`.

## Listing products

```shell
curl 'https://shop.example.com/api/storefront/products?collection=kitchen&sort=price&per_page=12'
```

| Parameter | |
| :-- | :-- |
| `search` | Part of the title |
| `collection` | The handle of a collection |
| `tag` | A tag. Capitals, spaces, and hyphens make no difference. |
| `sort` | `newest`, `oldest`, `title`, `-title`, `price`, or `-price`. Without it, a collection comes in the order that staff chose for it, and everything else starts with the newest. |
| `per_page` | Up to 100. 24 if you leave it out. |
| `page` | From 1 |

A product has everything its page needs: images, videos, options, metafields, variants with their price, weight, and own image, `available`, which says whether it can be bought now, and `rating`, with the `average` and `count` of its published reviews.

Each variant also has `availability`, for telling shoppers how soon they'll get it: `in_stock`, `made_to_order`, or `sold_out`. When `made_to_order` is `true`, the store [makes more once the stock is gone](inventory.md#selling-what-you-make-yourself), so shoppers can order more than there are. Lines in the cart have a `made_quantity`, which is how many of them still have to be made.

Each variant has `units_left` too. It's `null` until the store [chooses to show it](inventory.md#showing-shoppers-how-many-are-left), and also when there are more left than the store wants to mention, when the next one is made to order, or when Slate doesn't count that variant. So show the number when there is one, and go by `available` for everything else.

A variant's `bundle` lists what's in a [bundle](bundles.md): the `title`, `variant_title`, and `quantity` of each thing, and the `handle` of its page, which is `null` when your store doesn't sell it by itself. It's empty for everything else. Lines in the cart have a `bundle` too.

`description_html` is HTML that your staff wrote. It can have headings from the second level down, lists, tables, and pictures. Pictures that were added in Slate have a `srcset`. Scripts, forms, and attributes such as `onclick` are taken out.

### Previews

`GET /products/{handle}?preview=...` also finds a product that shoppers can't see, with the token that [Slate adds to the address](storefronts.md#previews) when staff preview it. The answer has `preview: true`. The token is for one product in one store, and works for a week. After that, the answer is 404.

### Collections

`GET /collections` gives you what a menu or a page of tiles needs. Each collection has its `title`, `description_html`, `image`, which is `null` without a picture, `products_count`, which only counts what is for sale, and `seo_title` and `seo_description`, which can be empty. Ask for its products with `GET /products?collection=kitchen`. Leave `sort` out and they come in the collection's own order, which `sort` tells you.

Products and collections have `updated_at` for the dates in your sitemap. A product's doesn't change when its stock does.

### Posts, pages, and guides

`GET /posts`, `GET /pages`, and `GET /guides` list what is [published](website.md), the latest first. They take `page` and `per_page`, and posts also take `tag`. Drafts, scheduled posts, and changes that aren't published are never in an answer. Neither is the staff's side of a [repair guide](repair-guides.md#share-a-guide-with-your-customers), such as its note and its costs.

`body_html` is clean HTML without scripts. Its headings start at the second level, because your page shows `title` as the first. Its pictures have a `srcset`. A video is an `iframe` of YouTube or Vimeo, so give `iframe` a width and an aspect ratio in your styles.

### Events

`GET /events` lists the published [events](events.md) that aren't over, the next one first. It takes `page` and `per_page`. An event has everything a post has, and also:

| Field | |
| :-- | :-- |
| `place`, `address` | Where it is. Either can be empty, and an address can have several lines. |
| `time_zone` | Show its dates in this time zone, such as `America/Detroit` |
| `admission` | `open` when anyone can walk in, or `tickets` |
| `price`, `currency` | What a ticket costs in cents. 0 is free. Any tax is added at checkout, unless the store's `prices_include_tax` is true. |
| `repeats` | `weekly`, `fortnightly`, `monthly`, or `null` |
| `dates` | The dates that aren't over, or only the last one when all of them are |

Each date has `starts_at`, `ends_at`, which can be `null`, `canceled`, `seats_left`, which is `null` without a limit, and `tickets_url`. Link to that address for tickets. It's a page of Slate that takes care of the rest, and `null` when there are no tickets to get. `GET /events/{handle}` still finds an event that is over, because old links lead there.

### Trading cards

A [single card](singles.md) is a product with `card`, which has its game, set, number, rarity, and language. Each variant has `card` too, with the condition and finish, or the grader, grade, and certification number. Both are `null` for other products.

| Parameter | |
| :-- | :-- |
| `singles` | `only` for cards, or `none` to leave them out |
| `game`, `set` | As `GET /api/storefront/card-games` lists them, by `id` and by name |
| `condition` | `nm`, `lp`, `mp`, `hp`, `dmg`, or `graded`, for cards that have a copy like that in stock |
| `in_stock` | `true` for what can be bought now. Works for all products. |

### Copies that come and go

A variant with `one_of_a_kind` is a single thing, like a graded card or a used console, and `photos` shows that very copy. It leaves `variants` once it sells.

A product still has at least one variant when everything has sold, so check `available` before you offer it. `splitCopies(product)` in the [SDK](../packages/storefront) keeps the one-of-a-kind copies apart from the regular variants, so you can list them with their photos.

### Images

`url` is the image as it was uploaded, which can be large. `sources` has smaller WebP versions of it, each with its `width`, for the browser to choose from:

```html
<img
    src="https://shop.example.com/storage/products/mug.jpg"
    srcset="https://shop.example.com/storage/products/mug-400.webp 400w, https://shop.example.com/storage/products/mug-800.webp 800w"
    sizes="(min-width: 40rem) 20rem, 100vw"
    alt="A mug"
/>
```

`sources` is empty for an image on another website, and `width` and `height` are `null` when Slate doesn't know them. Use the addresses as they are, because they change when the store starts to use [a CDN](images.md).

### Videos

`images` has only pictures, for lists and carts. `media` has the whole gallery, in the order that the staff chose. Each item has an `alt`, and an `image`, which is the cover of a video or `null` when there is none. It is a video when one of these isn't `null`:

| | |
| :-- | :-- |
| `video` | A file. `sources` are from small to large, each with its `url`, `type`, `width`, and `height`. When `loops` is true, play it by itself, muted, and over and over. |
| `embed` | A video on YouTube or Vimeo. `url` is the address for an `<iframe>`. Load it when the shopper clicks the cover, so that the page is fast and those sites don't follow shoppers who don't watch. |

A video that is still being converted isn't in the list yet. The [SDK](../packages/storefront#galleries) and the Astro starter do all of this for you.

## From cart to checkout

1. Start a cart, and keep its `token` in the browser.

   ```shell
   curl -X POST https://shop.example.com/api/storefront/carts
   ```

2. Add a variant. The answer is the whole cart.

   ```shell
   curl -X POST -H 'Content-Type: application/json' -d '{"variant_id": 9, "quantity": 2}' \
     https://shop.example.com/api/storefront/carts/$TOKEN/items
   ```

3. Send the shopper to the cart's `checkout_url`.

When `completed` is true, the cart was ordered. Start a new one.

The token is a secret: whoever has it can change that cart. Carts are kept for 60 days.

### Personalized items

Send `properties` with an item to pass on what the shopper asks for, such as a name to engrave:

```json
{ "variant_id": 9, "quantity": 1, "properties": [{ "name": "Engraving", "value": "Ada" }] }
```

The checkout, the order, and the emails show them. The same variant with other properties is another line in the cart, so send a line's `properties` again when you change its quantity. A line can have up to 20. Slate doesn't check what is in them and doesn't change the price for them.

### Subscriptions

A product's `subscription_plans` are the ways to get it again and again. Send the `plan_id` of one with an item, and the shopper gets that price and that rhythm:

```json
{ "variant_id": 9, "quantity": 1, "plan_id": 2 }
```

The same variant with another plan is another line, so send the plan's ID again when you change a line. When `subscription_only` is true, an item without a `plan_id` is refused. The cart's `renewals` say what follows, and when. Slate's checkout asks for the agreement that a subscription needs, so you don't have to.

Signed-in customers find theirs at `/api/storefront/account/subscriptions`. Each has a `url`, where they skip, pause, change, or cancel it. See [Subscriptions](subscriptions.md).

### Problems

A cart can be fine to show but not to order. `problems` says why, with a message for the shopper:

```json
{ "problems": [{ "field": "cart", "message": "Everyday tee is out of stock. Remove it to continue." }] }
```

A discount code that doesn't work is explained there too, with the field `discount_code`.

### Showing delivery and tax early

Until there is an address, a cart's total has no delivery or tax. To show an estimate, ask for a quote:

```shell
curl -X POST -H 'Content-Type: application/json' -d '{"address": {"country": "US", "region": "MI"}}' \
  https://shop.example.com/api/storefront/carts/$TOKEN/quote
```

The answer has the `shipping_rates` for that address. The cheapest is used, unless you send a `shipping_rate_id`.

Send the `region` as a code when you have it. If the store has [other rates for some states](checkout.md#where-you-deliver) and you leave it out, there are no rates yet, and `problems` has one with the field `shipping_address.region`.

## Accounts

Customers sign in with a code from their email. A new email address makes a new customer, so there is no separate way to sign up.

1. Ask for a code. Keep the `token` from the answer.

   ```shell
   curl -X POST -H 'Content-Type: application/json' -d '{"email": "ada@example.com"}' \
     https://shop.example.com/api/storefront/account/sign-ins
   ```

2. Send the token back with the code that the shopper typed.

   ```shell
   curl -X POST -H 'Content-Type: application/json' -d '{"token": "'$SIGN_IN'", "code": "123456"}' \
     https://shop.example.com/api/storefront/account/sessions
   ```

3. Send the `token` of that answer with every request about the account, as `Authorization: Bearer $SESSION`.

| Request | |
| :-- | :-- |
| `GET /account` | Their details, addresses, and [store credit](store-credit.md) |
| `PUT /account` | Change their name, phone number, and `accepts_marketing`. Send all of them, since what you leave out becomes empty. |
| `POST /account/addresses` | Add an address |
| `PUT`, `DELETE /account/addresses/{id}` | Change or delete one |
| `GET /account/prices?products=12,15` | [What they pay](#prices-of-a-business-account) for up to 100 products |
| `GET /account/orders` | Their orders, newest first. `url` is the page of an order. `due_at` is set while a business still has to pay for one. `parcels` has what was sent, each with its `company`, tracking `number`, and a `url` to follow it. |
| `GET /account/repairs` | Their [repairs](repairs.md). `url` is the page where they answer an estimate and pay. |
| `GET /account/tickets` | Their [tickets](events.md), the latest event first |
| `GET /account/trade-ins` | Their [trade-ins](trade-ins.md), with what you offered and what they chose |
| `GET /account/consignments` | What you [sell for them](consignment.md). `owed` is what you owe them, and `payable` is what they can have now. |
| `GET /account/store-credit` | What was added to their [store credit](store-credit.md), and what they used |
| `GET /account/reviews` | Their reviews, also those that aren't published |
| `DELETE /account/reviews/{id}` | Delete one |
| `DELETE /account/sessions` | Sign out |

The answer is 401 when the session has ended. That happens after 90 days without a visit.

The session is a secret, like a password. Anyone who has it can read that customer's orders and addresses.

To have the checkout fill in the customer's details, send the same header when you start a cart, or call `PUT /carts/{token}/customer` once they sign in. After they sign out, call `DELETE` on the same address.

## Prices of a business account

Products have the prices that everyone pays, so that their answers can be cached. Someone who buys for a [business account](wholesale.md) can have others. Their `GET /account` has a `company`, or `null` for everyone else. When its `own_prices` is true, ask for the prices of the products on the page and show those instead:

```shell
curl -H "Authorization: Bearer $SESSION" \
  'https://shop.example.com/api/storefront/account/prices?products=12,15'
```

| Field | |
| :-- | :-- |
| `variant_id`, `product_id` | What the price is for |
| `minimum_quantity` | The least that the account can order |
| `case_quantity` | The quantity has to be a multiple of this. 1 means any quantity. |
| `price` | One unit, when ordering the minimum |
| `tiers` | One unit from each `quantity` up, the smallest first |

A cart of that customer has the right prices without this. When a quantity isn't allowed or the order is too small, its `problems` say so, and it can't be ordered.

## Applications for a business account

A business can apply for an [account](wholesale.md#applications) when `GET /store` has a `wholesale_text`. Show that text above your form, and send what they fill in:

```shell
curl -X POST -H 'Content-Type: application/json' \
  -d '{"name": "Corner Shop", "email": "ines@example.com", "tax_certificate": "MI-3372", "message": "Two cases a week",
       "address": {"first_name": "Ines", "last_name": "Moss", "address1": "4 Pier Rd", "city": "Holland", "region": "MI", "postal_code": "49423", "country": "US"}}' \
  https://shop.example.com/api/storefront/wholesale-applications
```

You get an empty answer with status 204, and Slate emails the person once your staff decide. The same email address can apply three times an hour.

## Reviews

```shell
curl 'https://shop.example.com/api/storefront/products/stoneware-mug/reviews?sort=highest'
```

`sort` is `newest`, `highest`, or `lowest`. There are 10 on a page, or up to 100 with `per_page`.

Customers write reviews as plain text, so escape it before you put it in a page. To send one, use a customer's session:

```shell
curl -X POST -H "Authorization: Bearer $SESSION" -H 'Content-Type: application/json' \
  -d '{"rating": 5, "title": "My favorite mug", "body": "It feels good in the hand.", "name": "Ada L."}' \
  https://shop.example.com/api/storefront/products/stoneware-mug/reviews
```

Only `rating` is required. The review appears once the staff [publish it](reviews.md). Another one from the same customer replaces it.
