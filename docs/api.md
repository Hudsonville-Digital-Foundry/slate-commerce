# APIs and webhooks

Slate has two REST APIs, each with an OpenAPI description that your installation serves:

| API | For | Description |
| :-- | :-- | :-- |
| Storefront, `/api/storefront` | Shops, in browsers and on servers. Needs no key. | `/api/openapi/storefront.yaml` |
| Admin, `/api/admin` | Software that manages the store | `/api/openapi/admin.yaml` |

Amounts are whole numbers in the currency's smallest unit, so `1250` with USD is $12.50. Lists are paged with `page`. Invalid input is answered with status 422 and an `errors` object of messages by field.

## Admin API keys

Create a key in the admin under **API and webhooks** and pick the scopes it needs. It is shown once. Never put it in a browser.

```shell
curl -H "Authorization: Bearer $SLATE_KEY" https://shop.example.com/api/admin/orders
```

## Webhooks

Under **API and webhooks**, add an address and choose its events: `product.created`, `product.updated`, `product.deleted`, `inventory.changed`, `order.placed`, `order.paid`, `order.canceled`, `order.fulfilled` and `order.refunded`.

Slate posts JSON with an `id`, `topic`, `occurred_at` and `data`. Answer with a 2xx status within 10 seconds. Otherwise Slate tries again, seven more times over about 35 hours, and then lists the delivery as failed so that you can retry it.

An event can arrive twice or out of order. Use its `id` to skip repeats, and read the current record from the API when the order matters.

Requests are signed the [Standard Webhooks](https://www.standardwebhooks.com) way, so its libraries can verify them with the secret shown when you add the address.
