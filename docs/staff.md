# Staff and roles

Give everyone their own account under **Staff**. Each account has one of three roles.

| | Owner | Manager | Fulfillment |
| :-- | :-: | :-: | :-: |
| See and send orders, buy shipping labels, count stock | Yes | Yes | Yes |
| Work with [trade-ins](trade-ins.md), [consigned items](consignment.md), and [repairs](repairs.md) | Yes | Yes | Yes |
| Order [parts](repair-parts.md), and write [repair guides](repair-guides.md) | Yes | Yes | Yes |
| Add parts and suppliers, and delete repair guides | Yes | Yes | |
| Set trade-in rates, pay consignment owners, and change store credit | Yes | Yes | |
| Refund and cancel orders | Yes | Yes | |
| Products, collections, customers, reviews, and discounts | Yes | Yes | |
| Delivery, tax, and locations | Yes | Yes | |
| Imports and redirects | Yes | Yes | |
| Follow sync, retry, and match products | Yes | Yes | |
| Set up sync | Yes | | |
| Staff, [stores](stores.md), modules, API keys, webhooks, the site, and the [system monitor](monitor.md) | Yes | | |

Passwords need at least 12 characters. Owners set them, and can set a new one for someone who forgot theirs.

If nobody can sign in, create a new owner on the server:

```shell
./slate staff:create
```

In a [demo store](trying-slate.md), run `docker compose exec slate ./slate staff:create`. Add `--role manager` or `--role fulfillment` for the other roles.

Software that connects to your store uses an [API key](admin-api.md#keys) instead of a staff account.
