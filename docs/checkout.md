# Checkout, delivery and tax

Slate hosts the checkout, whichever storefront you use. The shopper fills in an address, picks a delivery option, enters a discount code if they have one, and continues to the payment page of the service they chose, such as [Stripe](stripe.md) or [PayPal](paypal.md). They don't need an account.

The server works out every price, so the total on the page is the total that is charged.

## Delivery

Add delivery rates under **Settings**, then **Delivery**. A rate has a name, a price, the countries it applies to, and the smallest order it is offered for.

To charge by weight, set **Smallest weight** and **Largest weight** on each rate, for example one rate up to 1 lb and another from there. Slate adds up the weights of the [variants](products.md#variants) in the cart. One without a weight counts as zero.

For free delivery on larger orders, add a rate with a price of zero and set **Smallest order**. The amount is compared after discounts. The cheapest rate is chosen until the shopper picks another.

A shopper whose address has no rate can't order, so check that every country you sell to has one. A [module](modules.md) can add rates of its own, such as local delivery.

## Tax

Prices don't include tax. Add the rates that apply to you under **Settings**, then **Tax**, each for a country or for one state or province.

- Every rate that matches the address is added. A state rate and a country rate add up.
- **Also tax delivery** applies the rate to the delivery price too.
- Variants with **Charge tax** turned off are left out.

> [!NOTE]
> Slate doesn't know tax law. Check your rates with an accountant.

## Discount codes

Create codes under **Discounts**. A code takes off a percentage or an amount, or makes delivery free. You can limit it to orders over an amount, to a number of uses, or to a start and end time.

Capital letters don't matter when a shopper types a code. An order takes one code. Codes don't stack.
