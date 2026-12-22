# Staff and roles

Give everyone their own account under **Staff**. Each account has one of three roles.

| | Owner | Manager | Fulfillment |
| :-- | :-: | :-: | :-: |
| See and send orders, count stock | Yes | Yes | Yes |
| Refund and cancel orders | Yes | Yes | |
| Products, collections, customers and discounts | Yes | Yes | |
| Delivery, tax and locations | Yes | Yes | |
| Import from Shopify | Yes | Yes | |
| Staff, modules, API keys, webhooks and the site | Yes | | |

Passwords need at least 12 characters. Owners set them, and can set a new one for someone who forgot theirs.

If nobody can sign in, create a new owner on the server:

```shell
docker compose exec slate ./slate staff:create
```

Without Docker, run `./slate staff:create`. Add `--role manager` or `--role fulfillment` for the other roles.

Software that connects to your store uses an [API key](api.md#admin-api-keys) instead of a staff account.
