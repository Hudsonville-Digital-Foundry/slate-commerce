# Checkout, delivery, and tax

Slate hosts the checkout, whichever storefront you use. The shopper fills in an address, and another one for the bill if they need it, picks a delivery option, enters a discount code if they have one, and continues to the payment page of the service they chose, such as [Stripe](stripe.md), or [PayPal](paypal.md). They don't need an account. For those who [signed in](customers.md#accounts), the email address and a saved address are filled in.

The server works out every price, so the total on the page is the total that is charged.

## Delivery

Add delivery rates under **Settings**, then **Delivery**. A rate has a name, a price, the countries it applies to, and the smallest order it is offered for.

To charge by weight, set **Smallest weight** and **Largest weight** on each rate, for example one rate up to 1 lb and another from there. Slate adds up the weights of the [variants](products.md#variants) in the cart. One without a weight counts as zero.

For free delivery on larger orders, add a rate with a price of zero and set **Smallest order**. The amount is compared after discounts. The cheapest rate is chosen until the shopper picks another.

A shopper whose address has no rate can't order, so check that every country you sell to has one. A [module](modules.md) can add rates of its own, such as local delivery.

## Tax

Prices don't include tax. It is added at the checkout, in one of two ways:

- **[Stripe Tax](stripe-tax.md)** works out the exact tax for each address, down to the city and the district, and knows which goods are exempt. Stripe charges for it.
- **Your own rates**, which are free. Add them under **Settings**, then **Tax**, each for a country, or for one state or province. They suit you if you collect tax in a few places with one rate each.

With your own rates:

- Every rate that matches the address is added. A state rate and a country rate add up.
- **Also tax delivery** applies the rate to the delivery price too.
- Each order keeps the name, the place, and the rate of every tax, so you can report them apart.
- Variants with **Charge tax** turned off are left out.

> [!NOTE]
> Slate doesn't know tax law. Check with an accountant where you have to collect tax, and your rates if you enter them yourself.

## Discount codes

An order takes one code, typed at the checkout or in the cart. See [Discount codes](discounts.md).

## After the payment

The shopper comes back to a page with their order. The [emails](emails.md) link to the same page, where they can follow the delivery later. An order whose total is zero, such as with a code for 100% off, skips the payment.

If the shopper leaves without paying, their items are [held for 35 minutes](inventory.md#how-stock-is-kept-from-selling-twice) and then go back on sale. An open cart is kept for 60 days, and Slate can [remind them of it](marketing.md#abandoned-carts).
