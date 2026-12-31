# Keeping your store secure

When you host your own store, you're the one holding your customers' details. Nobody else can sell them, lose them, or lock you out of them. Nobody else is guarding them either, so this page goes through what Slate does for you and what's yours to do.

## What Slate does

| | |
| :-- | :-- |
| Card numbers | Never reach your server. Shoppers pay on a page that Stripe or PayPal hosts. |
| HTTPS | The installed release gets a certificate for your domain and renews it by itself |
| The database | Isn't reachable from outside the server |
| Keys of your modules and connections | Are encrypted in the database with `APP_KEY` |
| Staff | Have accounts of their own with [a role](staff.md) that says what they can see and do. They choose their own password, with a link that works once. Passwords need 12 characters. After five wrong ones for an account, or 20 tries from one connection, Slate makes that connection wait a moment. They can turn on a [second step](staff.md#a-second-step-when-you-sign-in), with a code from an app or by text, and an owner can [ask everyone for one](staff.md#asking-everyone-for-a-second-step). |
| Customers | [Sign in with a code by email](customers.md#accounts), or by text if they choose to, so there are no customer passwords to leak |
| Other software | Uses [API keys](admin-api.md#keys) with only the scopes you pick. A key is shown once. |
| Webhooks | Are [signed](webhooks.md#checking-the-signature), so the receiver can check that they came from your store |
| Addresses | Slate only answers to the address in `APP_URL` and its subdomains |
| Descriptions | Scripts and forms that someone put in a product or collection's description don't reach your site |
| Photos | What the camera wrote in an image, such as the place, [is removed](images.md#sizes) |

What Slate doesn't have yet:

- A record of what each member of staff changed

Slate hasn't had a security review by an outside party.

## The server

- **Sign in with SSH keys**, and turn off signing in with a password.
- **Close every port except 80, 443, and SSH.** Use your provider's firewall if it has one. Docker opens the ports of its containers past some firewalls on the server itself, such as ufw, so check from outside what is really open.
- **Install the system's security updates by themselves.** Debian and Ubuntu have `unattended-upgrades` for that.
- **Run nothing else on it** that you don't need. Every other program on the server can be a way in to the store.
- **Give few people access**, each with an account of their own. Anyone who can use Docker on the server can read everything in the store.

## Slate itself

- **Stay up to date.** Turn on [automatic updates](updating.md#automatic-updates), or watch the [releases page](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/releases) and update when a version fixes a security problem.
- **Guard `.env`.** It holds `APP_KEY` and the keys of your email and storage services. Never put it in a repository, a ticket, or a chat.
- **Have an uptime check**, so that you know when the store stops answering. See [Staying available](availability.md#know-when-it-happens).
- **Read the log with care.** It can name customers and addresses. Remove them from anything you share.

## People

- Give everyone an account of their own, with the lowest [role](staff.md) that lets them do their work. People who only pack orders need **Fulfillment**, and you can [make a role](staff.md#making-your-own-roles) that allows even less. With several stores, you can also [limit someone to certain ones](staff.md#limiting-someone-to-certain-stores).
- Keep the number of owners small. Owners can add staff, create API keys, and deploy a site.
- Turn on your [second step](staff.md#a-second-step-when-you-sign-in), and then [ask everyone for one](staff.md#asking-everyone-for-a-second-step). The list under **Staff** shows who has theirs on.
- Use a password manager, and a password that isn't used anywhere else.
- Remove the account on the day someone leaves.
- Delete API keys that nothing uses anymore, and make a new key for each piece of software, so that you can take one away without breaking the others.
- Disconnect [AI assistants](assistants.md) that nobody uses anymore, and let one make changes only if you need it to.

## Your storefront

A site that Slate hosts is served from the same address as the admin. A script on it runs next to the session of whoever is signed in to the admin in that browser.

- Only deploy sites you built or trust, and be as careful with the scripts you add to them: chat windows, trackers, and tag managers included.
- If you want that risk gone, [host the storefront somewhere else](hosting.md#hosting-it-somewhere-else), on an address of its own.
- Only let people publish the site if you'd trust them with everything, and be just as careful with the key that does it.
- Give the key that deploys your site only the `write_site` scope.

## Backups

A backup holds every customer's details and every key. Slate encrypts the copies it sends to other places, and the ones on the server are as open as the server is. Send copies to a private bucket that's only for them, with a key that can't delete anything, and limit who can reach them. See [Protect them like the store](backups.md#protect-them-like-the-store).

## Payments and the law

Because card numbers stay with Stripe or PayPal, most of the card industry's rules are theirs to meet. Some remain yours. Your payment provider tells you which form to fill in.

You are also the one responsible for your customers' personal data under the privacy laws of the places you sell to. We can give you the store, but we can't give you legal advice. Know where your server and your backups are, who can reach them, and how you would tell customers if someone got in.

## If someone got in

1. Take a backup as it is, for later study, then close what was used to get in.
2. Make new keys everywhere: at Stripe, PayPal, your email service, your storage service, and every system you sync with. Enter them in Slate.
3. Set new passwords for all staff, have them set up their second step again, delete all API keys, and disconnect all [AI assistants](assistants.md).
4. If the server itself was reached, don't clean it. Install a new one and [move the store](updating.md#moving-to-another-server) with a backup from before it happened, if you can tell when that was.
5. Find out what you have to report, and to whom.

`APP_KEY` can't be changed without entering the keys of your modules and connections again, because it is what encrypts them.

## Reporting a problem in Slate

If you find a security problem in Slate, please don't describe it in a public issue. Write to [security@hudsonvilledigital.com](mailto:security@hudsonvilledigital.com) with what you found and how to see it. [Our security policy](../SECURITY.md) says what happens next.
