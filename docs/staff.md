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
| Staff, [stores](stores.md), modules, API keys, webhooks, the site, the [system monitor](monitor.md), and [updates](updating.md#updating-from-the-admin) | Yes | | |

## Inviting someone

1. Choose **Add staff**, and fill in their name, email address, and role.
2. Choose **Send invitation**. They get an email with a link to choose their own password, and then they're in.

The link works once, for 7 days. Until they've used it, the list says when you invited them. If the email got lost or the link ran out, choose **Invite again**, which also stops the old link.

You can still choose a password for someone yourself. If your store [can't send emails yet](emails.md#sending-them), that's the only way.

## Passwords

Passwords need at least 12 characters. To change yours, select your name at the bottom of the menu. Slate signs you out everywhere else, which is handy if you left yourself signed in on the computer at the counter.

If you forgot yours, choose **Forgot your password?** where you sign in, and Slate emails you a link that works for an hour. An owner can also choose a new one for you under **Staff**.

## Alerts

Slate can email you when something happens in the store. Select your name at the bottom of the menu, and tick what you want to hear about:

| Alert | When you get it |
| :-- | :-- |
| New orders | Someone's online order is paid, or they order now and [pay later](wholesale.md#paying-later) |
| Low stock | A variant drops from more than 3 to 3 or fewer, counting all your locations |
| Repairs | A colleague takes in a [repair](repairs.md), or a customer answers an estimate |
| Wholesale applications | A business [applies for an account](wholesale.md#applications). Only for owners and managers. |

Everyone chooses their own. Owners start with **New orders**, and everyone else starts with nothing until they tick something.

- Slate doesn't email you about an order you entered or a repair you took in yourself. You were there.
- Low stock waits about 15 minutes, so ten things that run low in a busy moment come in one email. Something you only ever had 3 or fewer of, such as a single card, never sets it off.
- Orders from Square, eBay, Etsy, and other systems you sync with don't set off an alert for new orders. Those systems have their own.
- You get alerts about all of your [stores](stores.md), and each says which store it's about.

These emails are part of your work, so unsubscribing from the store's marketing doesn't stop them, even if you shop there with the same address.

## If nobody can sign in

Create a new owner on the server:

```shell
./slate staff:create
```

In a [demo store](trying-slate.md), run `docker compose exec slate ./slate staff:create`. Add `--role manager` or `--role fulfillment` for the other roles.

## Software

Software that connects to your store uses an [API key](admin-api.md#keys) instead of a staff account.
