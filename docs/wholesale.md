# Wholesale

Sell to other businesses at their own prices, from the same products and the same stock. A business account is a company with one or more people who order for it. When they are signed in to your shop, they see and pay the account's prices. Everyone else sees the usual ones.

## Setting it up

1. Open **Wholesale**, then **Price lists**, and add a list for most of your accounts, such as "Wholesale" with 30 percent off.
2. Go back to **Wholesale** and add an account for each business, with that price list.
3. On the account, add the email address of everyone who orders. Slate doesn't email them, so tell them to [sign in](customers.md#accounts) to your shop with that address.

Businesses can also [apply for an account](#applications) themselves.

## Applications

Open **Wholesale**, **Applications**, then **Form settings** to let businesses apply in your shop. Write the text that stands above the form, say who gets an email about a new application, and choose the price list that new accounts usually get.

The form asks for the business, a person, an address, and if they want a website, the number of a resale certificate and a message. Applying gives nobody an account or a look at your wholesale prices.

- **Approve** opens an account with the price list that you choose. Slate emails the person, with your message in it, and they can sign in and order right away. A certificate number that they entered only counts after you check it and turn on **Doesn't pay sales tax**.
- **Decline** emails them too, unless you turn that off, such as for spam. You can still approve it later.

Someone who already buys for an account can't get a second one. To let another person order for a business that has an account, add them on its page.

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

A list can follow another list, but not one that already follows a third.

## Sales tax

Turn on **Doesn't pay sales tax** for a business that gave you a valid certificate, such as a resale certificate, and enter its number. Their orders have no tax, and each order keeps the number. With [Stripe Tax](stripe-tax.md), the sale is still in your reports, as exempt.

The exemption counts for every state that you deliver to. If a certificate is only valid in some, don't use it for a business with addresses elsewhere. Ask your accountant when you aren't sure.

## Orders

Orders of an account are listed on its page. They work like all other [orders](orders.md), and the business pays at the checkout.

An account that has ordered can't be deleted. Remove its people instead. They stay customers, and pay the usual prices from then on.

## In your storefront

The [Astro starter](../templates/astro) shows an account's prices, cases, and larger quantities after someone signs in. It also has the application form, at `/wholesale`, with a link at the bottom of every page. Build the site again after you turn the form on or change its text. With your own storefront, [ask for the prices](storefront-api.md#prices-of-a-business-account) and [send applications](storefront-api.md#applications-for-a-business-account) yourself.

The [WordPress plugin](wordpress.md) still shows the usual prices to everyone, and has no application form. The cart and the checkout have the right prices.

## Not there yet

- Paying later, such as within 30 days, and purchase order numbers
- Orders that staff enter for a business
- Products that only some accounts can see, and carts with a mixed case
