# Wholesale

Sell to other businesses at their own prices, from the same products and the same stock. A business account is a company with one or more people who order for it. When they are signed in to your shop, they see and pay the account's prices. Everyone else sees the usual ones.

## Setting it up

1. Open **Wholesale**, then **Price lists**, and add a list for most of your accounts, such as "Wholesale" with 30 percent off.
2. Go back to **Wholesale** and add an account for each business, with that price list.
3. On the account, add the email address of everyone who orders. Slate doesn't email them, so tell them to [sign in](customers.md#accounts) to your shop with that address.

You don't have to add everyone yourself, because businesses can also [apply for an account](#applications) in your shop.

## Applications

The application form is off until you want it. To turn it on:

1. Open **Wholesale**, then **Applications**, then **Form settings**.
2. Turn on **Businesses can apply in your shop**, and write the text that goes above the form.
3. Say who gets an email when someone applies.
4. Choose the price list that you give most new accounts. You can still pick another one each time.

The form asks for the business, who you'll be dealing with, and their address. There's also room for a website, a resale certificate number, and a message, if they want to add them. Filling in the form doesn't open an account or show anyone your wholesale prices. That only happens when you say yes.

When an application comes in, open it and decide:

- **Approve** opens an account with the price list you choose. Slate emails them the good news, along with your message if you wrote one, and they can sign in and order right away. If they gave you a certificate number, check it first. They pay sales tax until you turn on **Doesn't pay sales tax**.
- **Decline** emails them too. If it's spam, turn that email off first. You can still approve them later if you change your mind.

Each person can only buy for one account. If someone new at a business you already sell to wants to order, add them on that account's page instead.

## Price lists

| Field | What it does |
| :-- | :-- |
| Percent off | Comes off the usual price of every product that has no price of its own on the list |
| Smallest order | What the items of an order have to add up to |
| Discount codes work with these prices | Off for a new list, so that a code for shoppers doesn't come off a wholesale price too |

Add a product to a list to change more about it, for each variant:

- **Units in a case.** The quantity has to be a multiple of it. Stock and prices still count single units, so you can sell the same bottles one by one to everyone else.
- **Smallest quantity.** In units. It is rounded up to whole cases.
- **Prices.** What one unit costs from a quantity up, such as $1.80 from 1 and $1.50 from 240. When the smallest price starts at a larger quantity, the percentage applies below it.

A product isn't taken off your shop when it isn't on a list. It costs the usual price less the percentage.

## One business with its own deal

Open the account and choose **Give it its own prices**. That makes a price list that follows the one the account had. Change only what is different: a price on it wins, and a percentage comes off the prices of the other list. When you change the other list later, the account follows it for the rest.

You can also give a list to a whole [store](stores.md#prices), so that everyone who shops there pays its prices.

A list can follow another list, but not one that already follows a third.

## Sales tax

Turn on **Doesn't pay sales tax** for a business that gave you a valid certificate, such as a resale certificate, and enter its number. Their orders have no tax, and each order keeps the number. With [Stripe Tax](stripe-tax.md), the sale is still in your reports, as exempt.

The exemption counts for every state that you deliver to. If a certificate is only valid in some, don't use it for a business with addresses elsewhere. Ask your accountant when you aren't sure.

## Orders

Orders of an account are listed on its page. They work like all other [orders](orders.md), and the business pays at the checkout.

An account that has ordered can't be deleted. Remove its people instead. They stay customers, and pay the usual prices from then on.

## In your storefront

The [Astro starter](../templates/astro) shows an account's prices, cases, and larger quantities after someone signs in. It also has the application form, at `/wholesale`, with a link at the bottom of every page. After you turn the form on or change its text, build the site again so that your shop shows it. With your own storefront, [ask for the prices](storefront-api.md#prices-of-a-business-account) and [send applications](storefront-api.md#applications-for-a-business-account) yourself.

The [WordPress plugin](wordpress.md) still shows the usual prices to everyone, and has no application form. The cart and the checkout have the right prices.

## Not there yet

- Paying later, such as within 30 days, and purchase order numbers
- Orders that staff enter for a business
- Products that only some accounts can see, and carts with a mixed case
