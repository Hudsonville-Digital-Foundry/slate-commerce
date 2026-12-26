# Wholesale

Sell to other businesses at their own prices, from the same products and the same stock. A business account is a company with one or more people who order for it. When they are signed in to your shop, they see and pay the account's prices. Everyone else sees the usual ones.

## Setting it up

First, an owner switches on **Wholesale** under **Modules**. Then:

1. Open **Wholesale**, then **Price lists**, and add a list for most of your accounts, such as "Wholesale" with 30 percent off.
2. Go back to **Wholesale** and add an account for each business, with that price list.
3. On the account, add the email address of everyone who orders. Slate doesn't email them, so tell them to [sign in](customers.md#accounts) to your shop with that address.

You don't have to add everyone yourself, because businesses can also [apply for an account](#applications) in your shop.

> [!IMPORTANT]
> If you switch **Wholesale** off, businesses pay what everyone else pays until you switch it back on. They also pay sales tax, and they pay at the checkout. Their accounts and price lists stay as they are. A price list that you gave to a [whole store](stores.md) keeps working.

## Applications

The application form is off until you want it. To turn it on:

1. Open **Wholesale**, then **Applications**, then **Form settings**.
2. Turn on **Businesses can apply in your shop**, and write the text that goes above the form.
3. Say who gets an email when someone applies.
4. Choose the price list that you give most new accounts. You can still pick another one each time.

The form asks for the business, who you'll be dealing with, and their address. There's also room for a website, a resale certificate number, and a message, if they want to add them. Filling in the form doesn't open an account or show anyone your wholesale prices. That only happens when you say yes.

When an application comes in, open it and decide:

- **Approve** opens an account with the price list and the [days to pay](#paying-later) you choose. Slate emails them the good news, along with your message if you wrote one, and they can sign in and order right away. If they gave you a certificate number, check it first. They pay sales tax until you turn on **Doesn't pay sales tax**.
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

Turn on **Doesn't pay sales tax** for a business that gave you a valid certificate, such as a resale certificate, and enter its number. Their orders have no tax, and each order keeps the number. If [your prices include tax](checkout.md#prices-that-include-tax), they still pay the full price, so give them a price list with what they should pay. With [Stripe Tax](stripe-tax.md), the sale is still in your reports, as exempt.

The exemption counts for every state that you deliver to. If a certificate is only valid in some, don't use it for a business with addresses elsewhere. Ask your accountant when you aren't sure.

## Paying later

Accounts pay at the checkout, unless you set **Days to pay** on one, such as 30. Then its people can choose to pay later, and you get the order right away. They can still pay at once if they like.

- Slate holds the items, and you can send them before you have the money.
- The customer gets an email that says what they owe and by when, with a link to pay online.
- When a check or a bank transfer comes in, open the order and choose **Mark as paid**. Add a reference, such as the number of the check, so that you can find it later.
- If you're still waiting, choose **Send reminder** to email them the amount and the link again. Slate won't send reminders by itself.

**Home** tells you how many orders are overdue, which they are a day after the date they were due. To see them, open **Orders** and choose **Overdue** in the payment filter.

An order is paid in full or not at all, so wait until you have the whole amount before you mark it. [Store credit](store-credit.md) can't go toward an order that's paid later. Slate doesn't limit how much an account can owe you, so keep an eye on that yourself. When you change the days, it counts for new orders only.

## Purchase order numbers

Someone who orders for an account can type in their PO number at the checkout. You'll see it on the order, they'll see it in their emails, and you can search **Orders** for it.

## Entering an order yourself

When someone calls or emails you their order, choose **Enter an order** under **Orders**, or on the page of the account or the customer.

1. Choose who it's for. If the business is new, add it under **Wholesale** first.
2. Find the products and enter the quantities. You'll see the customer's own prices, and you can type another one that you agreed on. Case quantities and the smallest order don't apply to you.
3. Check the address, and enter what you charge for the delivery.
4. Choose **Place order**. The customer gets an email.

If the account has days to pay, they have that long. Everyone else gets a link to pay, and you can send the order once they have. If you have [several stores](stores.md), the order is from the one you're working on, with its prices and its name on the emails.

Slate holds the items until then, so cancel the order if the money never comes. This works for any customer with an email address, not only for businesses.

## Orders

You'll find everything an account ordered on its page. These work like all your other [orders](orders.md).

An account that has ordered can't be deleted. Remove its people instead. They stay customers, and pay the usual prices from then on.

## In your storefront

The [Astro starter](../templates/astro) shows an account's prices, cases, and larger quantities after someone signs in. It also has the application form, at `/wholesale`, with a link at the bottom of every page. After you turn the form on or change its text, build the site again so that your shop shows it. With your own storefront, [ask for the prices](storefront-api.md#prices-of-a-business-account) and [send applications](storefront-api.md#applications-for-a-business-account) yourself.

The [WordPress plugin](wordpress.md) still shows the usual prices to everyone, and has no application form. The cart and the checkout have the right prices.

## Not there yet

- Paying an order in parts, a limit to what an account can owe, and invoices as a PDF
- Reminders that go out by themselves, and orders that repeat
- Products that only some accounts can see, and carts with a mixed case
