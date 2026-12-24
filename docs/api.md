# APIs

Slate has two REST APIs and sends webhooks:

| | For | Key |
| :-- | :-- | :-- |
| [Storefront API](storefront-api.md) at `/api/storefront` | Shops, in browsers and on servers | None |
| [Admin API](admin-api.md) at `/api/admin` | Software that manages the store | An API key |
| [Webhooks](webhooks.md) | Being told when something happens | A signing secret |

Building a shop in JavaScript? The [SDK](../packages/storefront) wraps the storefront API and keeps the cart for you.

## Reference

Your installation serves an OpenAPI description of each API, with every address, field, and answer. Load it into a tool such as Postman, or make a client from it:

- `/api/openapi/storefront.yaml`
- `/api/openapi/admin.yaml`

The same files are [in the repository](../openapi).

## What both have in common

- **Amounts** are whole numbers in the currency's smallest unit, so `1250` with USD is $12.50.
- **Lists** have a `data` array and a `meta` object with `page`, `last_page`, `per_page`, and `total`. Ask for more with `?page=2`.
- **Times** are in UTC, such as `2026-12-22T18:04:11Z`.
- **Errors** have a `message`. Invalid input is answered with status 422 and an `errors` object of messages by field:

  ```json
  { "message": "...", "errors": { "quantity": ["..."] } }
  ```

- **Limits** are per caller: 300 requests a minute for the storefront API and 600 for the admin API. Beyond that, Slate answers with status 429. The headers `X-RateLimit-Limit` and `X-RateLimit-Remaining` say where you are.

The APIs can still change between versions while Slate is in early development.
