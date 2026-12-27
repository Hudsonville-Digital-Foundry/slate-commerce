# Staff and roles

Give everyone their own account under **Staff**. Each account has a role, which says what that person can see and do. Slate comes with three, and you can [make your own](#making-your-own-roles) when none of them fits.

| | Owner | Manager | Fulfillment |
| :-- | :-: | :-: | :-: |
| See and send orders, buy shipping labels, and count stock | Yes | Yes | Yes |
| Work with [trade-ins](trade-ins.md), [consigned items](consignment.md), and [repairs](repairs.md) | Yes | Yes | Yes |
| Order [parts](repair-parts.md), and write [repair guides](repair-guides.md) | Yes | Yes | Yes |
| Add parts and suppliers, and delete repair guides | Yes | Yes | |
| Set trade-in rates, pay consignment owners, and change store credit | Yes | Yes | |
| Refund and cancel orders | Yes | Yes | |
| Products, collections, customers, reviews, and discounts | Yes | Yes | |
| Delivery, tax, and locations | Yes | Yes | |
| Imports and redirects | Yes | Yes | |
| Follow sync, retry, match products, and choose where they're sold | Yes | Yes | |
| Set up sync | Yes | | |
| Staff, [stores](stores.md), modules, API keys, webhooks, the site, the [system monitor](monitor.md), and [updates](updating.md#updating-from-the-admin) | Yes | | |

For the full list, open **Roles** under **Staff** and choose **What they can do** on a role. These three always stay as they are. Our other guides say things like "owners and managers can do this". That's about these three, and a role of your own can do it too if you tick it.

## Making your own roles

Say your bookkeeper needs to see every order and what you sold, but has no business changing a price.

1. Open **Staff**, then **Roles**.
2. Choose **Make a role**. If one of your roles is already close, choose **Copy** on that one instead.
3. Give it a name, such as Bookkeeper, and tick what these people can see and do. Seeing something and changing it are separate, so you can let someone look without letting them touch.
4. Choose **Save**. Then pick the role when you add someone, or choose **Edit** next to a person who's already there.

A person has one role. When you change a role, everyone who has it notices on the next page they open. You can delete a role once nobody has it anymore.

Some things to know:

- **What someone can't see isn't in their menu.** If they can look at a page but not change it, Slate says so at the top.
- **See sales figures** covers totals, such as the ones on Home. Someone who can see orders still sees what each order came to.
- **See costs and profit** covers [what your products cost you](products.md#what-a-product-costs-you), your [profit and margin](reports.md#profit-and-margin), and what you paid for a [lot of cards](singles.md#buying-and-selling-lots). People who work with trade-ins and repairs still see what you paid for a trade-in or a part, because they need it to do the work.
- **Parts of a module you've switched off aren't in the list.** Switch the module on, and they show up.
- **An update can bring something new to tick.** The three built-in roles get it by themselves. Your own roles don't, so have a look after an update that adds a feature.

### Letting someone else manage staff

Tick **Manage staff and roles** and that person can add people, change them, and make roles. They can't hand out anything they can't do themselves, and they can't change the account or role of someone who can do more than they can. So nobody can turn themselves into an owner.

Be careful with **Manage API keys and webhooks**. An API key can read and change a lot of your store, whatever the role of the person who made it.

## Limiting someone to certain stores

If you run [several stores](stores.md), everyone works on all of them until you say otherwise. To change that, choose **Edit** next to someone under **Staff**, take the tick off **All stores**, and tick the ones they work on.

From then on, they only see the orders, repairs, trade-ins, consignments, subscriptions, discounts, marketing, and website pages of those stores. Their totals on Home, their reports, and their alerts leave the other stores out too.

A few things to know:

- **Your stores still share some things.** That goes for products, stock, locations, customers, store credit, companies, price lists, tax rates, parts, and reviews. If someone's role lets them change those, the change counts in every store. A customer's page only lists the orders from the stores that person works on.
- **Some work is about every store**, so they can't do it, whatever their role says: sync, modules, staff, API keys and webhooks, the stores themselves, the system monitor, and updates.
- **Owners always work on every store.**
- **You can't delete a store** while it's the only one someone works on. Give them another one first.

## Inviting someone

1. Choose **Add staff**, and fill in their name, email address, and role.
2. Choose **Send invitation**. They get an email with a link to choose their own password, and then they're in.

The link works once, for 7 days. Until they've used it, the list says when you invited them. If the email got lost or the link ran out, choose **Invite again**, which also stops the old link.

You can still choose a password for someone yourself. If your store [can't send emails yet](emails.md#sending-them), that's the only way.

## Passwords

Passwords need at least 12 characters. To change yours, select your name at the bottom of the menu. Slate signs you out everywhere else, which is handy if you left yourself signed in on the computer at the counter.

If you forgot yours, choose **Forgot your password?** where you sign in, and Slate emails you a link that works for an hour. An owner, or someone else who manages staff, can also choose a new one for you under **Staff**.

## Alerts

Slate can email you when something happens in the store. Select your name at the bottom of the menu, and tick what you want to hear about:

| Alert | When you get it |
| :-- | :-- |
| New orders | Someone's online order is paid, or they order now and [pay later](wholesale.md#paying-later) |
| Low stock | A variant drops from more than 3 to 3 or fewer, counting all your locations |
| Repairs | A colleague takes in a [repair](repairs.md), or a customer answers an estimate |
| Wholesale applications | A business [applies for an account](wholesale.md#applications) |
| Sync stopped | A system you [sync with](sync-monitoring.md#an-email-when-a-sync-stops) hasn't worked for 15 minutes, or needs you to sign in again. You'll hear when it's back, too. |

Everyone chooses their own. Owners start with **New orders** and **Sync stopped**, and everyone else starts with nothing until they tick something.

- You only see the alerts that go with your role. If your role changes, alerts about things you can't see anymore stop.
- Slate doesn't email you about an order you entered or a repair you took in yourself. You were there.
- Low stock waits about 15 minutes, so ten things that run low in a busy moment come in one email. Something you only ever had 3 or fewer of, such as a single card, never sets it off.
- Orders from Square, eBay, Etsy, and other systems you sync with don't set off an alert for new orders. Those systems have their own.
- You get alerts about all the [stores](stores.md) you work on, and each says which store it's about. Your stores share their stock, so low stock goes to everyone who asked for it.

These emails are part of your work, so unsubscribing from the store's marketing doesn't stop them, even if you shop there with the same address.

## If nobody can sign in

Create a new owner on the server:

```shell
./slate staff:create
```

In a [demo store](trying-slate.md), run `docker compose exec slate ./slate staff:create`. Add `--role manager` or `--role fulfillment` for the other built-in roles. To give someone a role you made, do it in the admin.

## Software

Software that connects to your store uses an [API key](admin-api.md#keys) instead of a staff account.
