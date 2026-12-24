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

- **Approve** opens an account with the price list and the [days to pay](#paying-later) that you choose. Slate emails the person, with your message in it, and they can sign in and order right away. A certificate number that they entered only counts after you check it and turn on **Doesn't pay sales tax**.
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

## Paying later

An account pays at the checkout, unless you set **Days to pay** on it, such as 30. Then its people can choose to pay later at the checkout, and the order is placed right away. They can still pay at once if they like.

- The items are held, and you can send them before you have the money.
- Slate emails the customer what they owe and by when, with a link to pay online.
- When a check or a bank transfer comes in, open the order and choose **Mark as paid**. Add a reference, such as the number of the check, to find it later.
- **Send reminder** emails the customer the amount and the link again. Slate doesn't send reminders by itself.

**Home** says how many orders are overdue. Find them under **Orders** with the payment filter. An order is overdue a day after the date it was due.

An order is paid in full or not at all, so wait for the whole amount before you mark it. There is no limit to what an account can owe you. Changing the days counts for new orders only.

## Purchase order numbers

Someone who orders for an account can enter a PO number at the checkout. It is on the order, in the emails, and you can search **Orders** for it.

## Entering an order yourself

Choose **Enter an order** under **Orders**, on an account or on a customer, for someone who orders by phone or email.

1. Choose who it is for. Add a new business under **Wholesale** first.
2. Find the products and enter the quantities. Each has the customer's own price, unless you type an agreed price. Case quantities and the smallest order don't apply to you.
3. Check the address, and enter what you charge for the delivery.
4. Choose **Place order**. The customer gets an email.

An account with days to pay has that long. Everyone else gets a link to pay, and you can send the order once they have paid. The items stay held until then, so cancel the order if they don't. This works for customers without a business account too.

## Orders

Orders of an account are listed on its page. They work like all other [orders](orders.md).

An account that has ordered can't be deleted. Remove its people instead. They stay customers, and pay the usual prices from then on.

## In your storefront

The [Astro starter](../templates/astro) shows an account's prices, cases and larger quantities after someone signs in. It also has the application form, at `/wholesale`, with a link at the bottom of every page. Build the site again after you turn the form on or change its text. With your own storefront, [ask for the prices](storefront-api.md#prices-of-a-business-account) and [send applications](storefront-api.md#applications-for-a-business-account) yourself.

The [WordPress plugin](wordpress.md) still shows the usual prices to everyone, and has no application form. The cart and the checkout have the right prices.

## Not there yet

- Paying an order in parts, a limit to what an account can owe, and invoices as a PDF
- Reminders that go out by themselves, and orders that repeat
- Products that only some accounts can see, and carts with a mixed case
