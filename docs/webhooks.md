# Webhooks

Slate can call an address of yours when something happens, so that you don't have to keep asking. An owner adds addresses under **System**, then **API and webhooks**. They have to start with `https://` and be reachable from the internet. The signing secret is shown once.

## Events

| Event | When | `data` |
| :-- | :-- | :-- |
| `product.created`, `product.updated` | A product was saved | `product_id`, `handle`, `status` |
| `product.deleted` | A product was deleted | `product_id`, `handle`, `variant_ids` |
| `inventory.changed` | Stock was sold, held, counted, or moved | `movement_id`, `variant_id`, `location_id`, `on_hand_delta`, `committed_delta`, `on_hand`, `available`, `kind`, `reason`, `source`, `order_id` |
| `order.placed` | A shopper went on to the payment | `order_id`, `store_id`, `number`, `source`, `status`, `total`, `currency` |
| `order.paid` | The payment was confirmed | The same |
| `order.canceled` | The order wasn't paid, staff canceled it, or all of it was refunded before it was sent | The same |
| `order.fulfilled` | Items were sent | `order_id`, `number`, `fulfillment_id` |
| `order.refunded` | Money went back | `order_id`, `number`, `refund_id`, `amount`, `currency` |
| `repair.received`, `repair.estimated`, `repair.ready` | A [repair](repairs.md) was taken in, has an estimate to approve, or can be picked up. `notify` says whether Slate emails the customer. | `repair_id`, `number`, `status`, `notify` |
| `collection.created`, `collection.updated`, `collection.deleted` | Staff saved or deleted a [collection](products.md#collections), or picked its products by hand. A product that its rules find or lose is only in the product's own events. | `collection_id`, `store_id`, `handle` |
| `article.published` | A [page, post](website.md), [event](events.md), or [guide](repair-guides.md#share-a-guide-with-your-customers) became public, changed for the public, or moved to another address | `article_id`, `store_id`, `kind`, `handle` |
| `article.unpublished` | It was taken offline or deleted | The same |

Orders that were imported, or copied from other systems, cause no order events.

For an article, `kind` is `post`, `page`, `event`, or `guide`. For stock, it says what changed it: `reserved`, `released`, `sent`, `returned`, `sold`, `counted`, `adjusted`, `received`, or `transferred`. `reason` is what a person or another system wrote with it, and can be empty.

A request looks like this:

```json
{
  "id": 1042,
  "topic": "order.paid",
  "occurred_at": "2026-12-22T18:04:11Z",
  "data": { "order_id": 17, "store_id": 1, "number": "1017", "source": "online", "status": "open", "total": 6112, "currency": "USD" }
}
```

The data is short on purpose. Read the rest from the [admin API](admin-api.md), which has the record as it is now.

## Answering

Answer with a 2xx status within 10 seconds, and do slow work afterwards. Otherwise Slate tries again, seven more times over about 35 hours. A redirect counts as a failure.

**Events that haven't arrived**, on the same page of the admin, lists what is waiting or was given up on, and why. **Try now** sends one again.

An event can arrive twice or out of order. Use its `id` to skip repeats, and read the current record from the API when the order matters.

## Checking the signature

Anyone can send a request to your address, so check that it came from Slate. Requests are signed the [Standard Webhooks](https://www.standardwebhooks.com) way, with the headers `webhook-id`, `webhook-timestamp`, and `webhook-signature`. Its libraries do the work:

```ts
import { Webhook } from 'standardwebhooks';

const event = new Webhook(process.env.SLATE_WEBHOOK_SECRET).verify(rawBody, request.headers);
```

Pass on the body exactly as it arrived, before anything parses it.
