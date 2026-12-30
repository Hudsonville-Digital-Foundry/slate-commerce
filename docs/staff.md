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
| Staff, [stores](stores.md), modules, API keys, webhooks, [AI assistants](assistants.md), the site, the [system monitor](monitor.md), and [updates](updating.md#updating-from-the-admin) | Yes | | |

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

Be careful with **Set up email**, because links to choose a new password go out by email, and with **Manage API keys and webhooks**. An API key can read and change a lot of your store, whatever the role of the person who made it.

## Limiting someone to certain stores

If you run [several stores](stores.md), everyone works on all of them until you say otherwise. To change that, choose **Edit** next to someone under **Staff**, take the tick off **All stores**, and tick the ones they work on.

From then on, they only see the orders, repairs, trade-ins, consignments, subscriptions, discounts, marketing, and website pages of those stores. Their totals on Home, their reports, and their alerts leave the other stores out too.

A few things to know:

- **Your stores still share some things.** That goes for products, stock, locations, customers, store credit, companies, price lists, tax rates, parts, and reviews. If someone's role lets them change those, the change counts in every store. A customer's page only lists the orders from the stores that person works on.
- **Some work is about every store**, so they can't do it, whatever their role says: sync, modules, email, staff, API keys and webhooks, the stores themselves, the system monitor, and updates.
- **Owners always work on every store.**
- **You can't delete a store** while it's the only one someone works on. Give them another one first.

## Inviting someone

1. Choose **Add staff**, and fill in their name, email address, and role.
2. Choose **Send invitation**. They get an email with a link to choose their own password, and then they're in.

The link works once, for 7 days. Until they've used it, the list says when you invited them. If the email got lost or the link ran out, choose **Invite again**, which also stops the old link.

You can still choose a password for someone yourself. If your store [can't send emails yet](emails.md#sending-them), that's the only way.

## Learning the ropes

The first time someone signs in, Slate welcomes them and offers a tour. It's part walkthrough and part training: they do the real steps of their job in a practice store, with a small guide in the corner that tells them what to do next.

Say you've hired someone to pack orders. An order comes in, and they open it, pick a box, type what the scale says, buy a label, print it, and send the order off. The label is a pretend one, and so are the customer and the money.

Everyone gets the lessons that fit their role:

| Lesson | Who gets it |
| --- | --- |
| Look around | Everyone |
| Pack and send an order | People who can send orders |
| Correct your stock | People who can count stock |
| Refund an order | People who can give refunds |
| Add a product | People who can edit products |
| Take a trade-in | People who take trade-ins, if the module is on |
| Take in a repair | People who work on repairs, if the module is on |
| Add someone to your team | People who manage staff |

- **Nothing in the practice store is real.** It only exists in the browser. Your stock, your reports, and the systems you sync with don't notice, no emails or texts go out, and nothing gets printed or paid for.
- **You can stop whenever you like.** Select **Pause**, and later **Go on with the tour** at the bottom of the menu. In the same browser, you're back where you were. On another device, the lesson starts from the top.
- **You can do it again.** The button stays at the bottom of the menu after you finish, for a slow afternoon or a new season.

The first screen has three buttons. **Start the tour** opens the first lesson, **Skip for now** asks again the next time you sign in, and **Dismiss** closes it for good. After an update, the same screen shows [what's new](updating.md#seeing-whats-new).

Parts of Slate that don't have a lesson yet, such as events, consignment, and marketing, get a line in **Look around**.

## Passwords

Passwords need at least 12 characters. To change yours, select your name at the bottom of the menu. Slate signs you out everywhere else, which is handy if you left yourself signed in on the computer at the counter.

If you forgot yours, choose **Forgot your password?** where you sign in, and Slate emails you a link that works for an hour. An owner, or someone else who manages staff, can also choose a new one for you under **Staff**.

## A second step when you sign in

Passwords get reused, guessed, and typed into fake sign-in pages. With a second step, Slate also asks for a code, so a stolen password isn't enough to get in. Everyone turns it on for themselves, and we'd start with the owners. After that, you can [ask everyone for one](#asking-everyone-for-a-second-step).

1. Select your name at the bottom of the menu, and find **Second step when you sign in**.
2. Choose **Use an authenticator app**, and enter your password.
3. Scan the QR code with an app such as 1Password, Google Authenticator, or Microsoft Authenticator.
4. Enter the code that the app shows, and choose **Turn it on**.
5. Slate shows ten backup codes. Put them in your password manager, or print them and keep them somewhere safe. You won't see them again.

Slate signs you out everywhere else when you turn it on. If you ticked **Keep me signed in**, that computer doesn't ask for a code every day.

### Codes by text

If your store has a [text service](texts.md), you can get your codes by text instead, or next to the app. An app is safer. People have been tricked out of their phone number, and whoever gets your number gets your texts. Texts also need a signal and a text service that's up. Still, a text beats having no second step.

Codes come from your first store's number, and from its [second number](texts.md#a-second-number) if it has one. If you text STOP to that number, you won't get codes from it anymore.

### Asking everyone for a second step

Once your own second step is on, you can make it a rule for the whole shop. Only an owner can do this.

1. Open **Staff**, and find **Second step for everyone** below the list.
2. Select **Ask everyone**, and enter your password.

Whoever doesn't have a second step yet sets it up on the next page they open, even if they're signed in already. They can't get to anything else in the admin until they're done, so don't do this with a line at the counter. New people set theirs up right after they choose their password.

The card shows who still has to do it. Until they do, someone with their stolen password could sign in and set up a second step in their name, so get everyone through it on the same day.

While the rule is on, nobody can turn theirs off, but they can switch to another app or phone. If someone loses their phone, you can still help them [as described below](#if-you-lose-your-phone), and Slate asks them to set up a new one. The rule is for people who sign in to the admin, so [API keys](admin-api.md#keys) work as before.

### If you lose your phone

- **Use a backup code** where Slate asks for your code. Each one works once. You can make ten new ones under your name, and the old ones stop working.
- **Ask an owner**, or someone else who manages staff. Under **Staff**, they choose **Turn off second step** next to your name. They should make sure it's really you who's asking.
- **On the server**, this turns it off for anyone:

```shell
./slate staff:reset-second-step --email you@example.com
```

A new password doesn't get around the second step. Slate asks for a code after you've chosen one too.

## Alerts

Slate can email you when something happens in the store. Select your name at the bottom of the menu, and tick what you want to hear about:

| Alert | When you get it |
| :-- | :-- |
| New orders | Someone's online order is paid, or they order now and [pay later](wholesale.md#paying-later) |
| Low stock | A variant drops from more than 3 to 3 or fewer, counting all your locations |
| Repairs | A colleague takes in a [repair](repairs.md), or a customer answers an estimate |
| Wholesale applications | A business [applies for an account](wholesale.md#applications) |
| Sync stopped | A system you [sync with](sync-monitoring.md#an-email-when-a-sync-stops) hasn't worked for 15 minutes, or needs you to sign in again. You'll hear when it's back, too. |
| Backup problems | A [backup](backups.md) wasn't made, or a copy didn't reach the place you chose |

Everyone chooses their own. Owners start with **New orders**, **Sync stopped**, and **Backup problems**, and everyone else starts with nothing until they tick something.

- You only see the alerts that go with your role. If your role changes, alerts about things you can't see anymore stop.
- Slate doesn't email you about an order you entered or a repair you took in yourself. You were there.
- Low stock waits about 15 minutes, so ten things that run low in a busy moment come in one email. Something you only ever had 3 or fewer of, such as a single card, never sets it off.
- Orders from Square, eBay, Etsy, and other systems you sync with don't set off an alert for new orders. Those systems have their own.
- You get alerts about all the [stores](stores.md) you work on, and each says which store it's about. Your stores share their stock, so low stock goes to everyone who asked for it.

These emails are part of your work, so unsubscribing from the store's marketing doesn't stop them, even if you shop there with the same address.

## If nobody can sign in

If it's only the code that's missing, [turn off the second step](#if-you-lose-your-phone) on the server. Otherwise, create a new owner there:

```shell
./slate staff:create
```

In a [demo store](trying-slate.md), run `docker compose exec slate ./slate staff:create`. Add `--role manager` or `--role fulfillment` for the other built-in roles. To give someone a role you made, do it in the admin.

## Software

Software that connects to your store uses an [API key](admin-api.md#keys) instead of a staff account.
