# The admin API

For software that manages the store, such as a warehouse, a bookkeeping tool, or a script of your own. Read [APIs](api.md) for what it shares with the storefront API.

## Keys

An owner creates keys in the admin under **System**, then **API and webhooks**. Pick only the scopes that the software needs. The key is shown once.

```shell
curl -H "Authorization: Bearer $SLATE_KEY" https://shop.example.com/api/admin/orders
```

Never put a key in a browser or in code that others can read. If one leaks, delete it, which stops it at once. The admin shows when each key was last used.

| Request | Scope | |
| :-- | :-- | :-- |
| `GET /products`, `GET /products/{id}` | `read_products` | Products of every status. Filter by `sku`, `handle`, `status`, or `store_id`. |
| `POST /products` | `write_products` | Create a product |
| `PUT /products/{id}` | `write_products` | Replace a product |
| `DELETE /products/{id}` | `write_products` | Delete a product |
| `POST /videos` | `write_products` | Upload a video, or add one from YouTube or Vimeo |
| `GET /videos/{id}` | `read_products` | How far a video is |
| `GET /inventory` | `read_inventory` | Stock by variant and location. Filter by `variant_id` or `location_id`. |
| `POST /inventory/adjustments` | `write_inventory` | Change stock by an amount |
| `GET /orders`, `GET /orders/{id}` | `read_orders` | Orders, oldest first. Filter by `status`, `payment_status`, `fulfillment_status`, `source`, or `store_id`. |
| `POST /orders/{id}/fulfillments` | `write_orders` | Record that items were sent, and email the customer |
| `POST /site/releases` | `write_site` | [Deploy a site](hosting.md#deploying), such as [from GitHub](deploying-from-github.md) |

All of them start with `/api/admin`. Customers, discounts, settings, and refunds aren't in the API yet.

## Several stores

A key works for [every store](stores.md) of the installation, at any of their addresses. Orders have a `store_id` and products have `store_ids`. The numbers are in the admin under **Settings**, then **Stores**, and the first store is 1.

The address matters for two requests: a new product without `store_ids` is sold in the store you send it to, and a site goes live there.

## Changing a product

`PUT` replaces the whole product, so read it first, change what you want, and send everything back.

- Send each variant's `id`. It then keeps its stock and its links to other systems. **Variants that you leave out are deleted.**
- `options` is a list of names when you send it, such as `["Size"]`. When you read a product, each option also lists its values.
- A variant's `cost` is what one costs you, in cents. Leave it out to keep what's there, or send `null` to clear it. Answers never include it.
- A variant's `bundle` is a list of what's in a [bundle](bundles.md), such as `[{"variant_id": 9, "quantity": 2}]`. Leave it out to keep what's there. An empty list makes it a normal product again.
- Leave `collection_ids` out to keep the collections, and `store_ids` to keep the stores.

## Adding a video

Send the file, then put the `url` of the answer in the product's `media`, where the gallery has pictures and videos alike:

```shell
curl -H "Authorization: Bearer $SLATE_KEY" -F video=@mug.mp4 https://shop.example.com/api/admin/videos
```

For YouTube or Vimeo, send `link` instead of `video`. Slate [converts the file in the background](images.md#videos-and-animations), and shoppers see it when its `status` is `ready`. You don't have to wait for that to save the product. Set `loops` on it to make it play by itself.

## Changing stock

Send the difference, not the new count, so that a sale at the same moment isn't lost:

```shell
curl -X POST -H "Authorization: Bearer $SLATE_KEY" -H 'Content-Type: application/json' \
  -d '{"key": "delivery-1042-mug", "variant_id": 9, "location_id": 1, "delta": 24, "reason": "Delivery 1042"}' \
  https://shop.example.com/api/admin/inventory/adjustments
```

`key` is something of your own that is unique to this change. If you don't get an answer, send the same request again: a key only counts once.

A [bundle](bundles.md) has no stock of its own, so change the stock of what's in it instead.

What can be sold is `on_hand` minus `committed`, the units that are promised to orders.

## Sending an order

```shell
curl -X POST -H "Authorization: Bearer $SLATE_KEY" -H 'Content-Type: application/json' \
  -d '{"tracking_company": "UPS", "service": "Ground", "tracking_number": "1Z999", "tracking_url": "https://www.ups.com/track?tracknum=1Z999"}' \
  https://shop.example.com/api/admin/orders/17/fulfillments
```

This sends everything that is left. To send a part, add `quantities` with units by the ID of the order's items, such as `{"41": 1}`. To hear about new orders, use the [webhook](webhooks.md) `order.paid` instead of asking again and again.

## Reading an order

- `status` says whether something is left to do: `open` orders were paid and have to be sent. `payment_status` and `fulfillment_status` say how far each part is.
- `payments`, `tax_lines`, and `discounts` list what the totals are made of. `rate_ppm` is the rate of a tax in millionths, so 60000 is 6%.
- `billing_address` is `null` when it is the same as `shipping_address`.
- The `options` of an item are what the variant was when it was ordered. Its `properties` are what the shopper asked for, such as a name to engrave.
- `source` is `online` for your own store, and the system it came from for others.

## Making many drafts active

Products from [Lightspeed](lightspeed.md) and [Square](moving-from-square.md) arrive as drafts, and the admin changes one at a time. This script makes **every** draft active. It needs `curl`, `jq`, and a key with `read_products` and `write_products`. Make a [backup](updating.md#backups) first.

```shell
#!/bin/sh
set -eu
api=https://store.example.com/api/admin/products
auth="Authorization: Bearer $SLATE_KEY"

while drafts=$(curl -fsS -H "$auth" "$api?status=draft") && [ "$(echo "$drafts" | jq '.data | length')" -gt 0 ]; do
    echo "$drafts" | jq -c '.data[] | .status = "active" | .options |= map(.name)' | while read -r product; do
        echo "$product" | jq -r .title
        echo "$product" | curl -fsS -X PUT -H "$auth" -H 'Content-Type: application/json' -d @- \
            "$api/$(echo "$product" | jq .id)" > /dev/null
    done
done
```

To leave some out, set those to **Archived** before you start.
