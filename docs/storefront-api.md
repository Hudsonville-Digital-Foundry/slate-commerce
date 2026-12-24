# The storefront API

Everything a shop needs to show products and fill a cart. It needs no key, and browsers may call it from any site. Read [APIs](api.md) for what it shares with the admin API.

| Request | |
| :-- | :-- |
| `GET /store` | The store's name and currency, and what a signup form should say |
| `POST /signups` | Sign someone up for [marketing emails](marketing.md#a-storefront-of-your-own) |
| `GET /products` | Active products |
| `GET /products/{handle}` | One product |
| `GET /collections` | Collections, 100 at a time |
| `GET /collections/{handle}` | One collection |
| `POST /carts` | Start a cart |
| `GET /carts/{token}` | A cart with current prices |
| `POST /carts/{token}/items` | Add units of a variant |
| `PUT /carts/{token}/items` | Set how many units there are. 0 removes the line. |
| `PUT /carts/{token}/discount` | Apply a discount code, or remove it with an empty one |
| `PUT /carts/{token}/contact` | Remember who is shopping, for [abandoned cart emails](marketing.md) |
| `POST /carts/{token}/quote` | Price the cart for an address, without saving it |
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
| `tag` | A tag |
| `sort` | `newest`, `title`, `price` or `-price` |
| `per_page` | Up to 100. 24 if you leave it out. |
| `page` | From 1 |

A product has everything its page needs: images, videos, options, metafields, variants with their price, weight and own image, and `available`, which says whether it can be bought now. The number of units left isn't shown.

`description_html` is HTML that your staff wrote.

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
| `video` | A file. `sources` are from small to large, each with its `url`, `type`, `width` and `height`. When `loops` is true, play it by itself, muted and over and over. |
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

The checkout, the order and the emails show them. The same variant with other properties is another line in the cart, so send a line's `properties` again when you change its quantity. A line can have up to 20. Slate doesn't check what is in them and doesn't change the price for them.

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
