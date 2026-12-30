# Checkout, delivery, and tax

Slate hosts the checkout, whichever storefront you use. The shopper fills in an address, and another one for the bill if they need it, picks a delivery option, enters a discount code if they have one, and continues to the payment page of the service they chose, such as [Stripe](stripe.md) or [PayPal](paypal.md). They don't need an account. For those who [signed in](customers.md#accounts), the email address and a saved address are filled in. If you've switched on [texts about orders](texts.md#orders-repairs-and-codes), a shopper can check a box to get those.

The checkout can have your logo, colors, and fonts, so it looks like the rest of your site. [Branding your checkout](website.md#branding-your-checkout) shows you how.

The server works out every price, so the total on the page is the total that is charged.

## Delivery

Add delivery rates under **Settings**, then **Delivery**. A rate has a name, a price, the countries and states it applies to, and the smallest order it is offered for.

### Where you deliver

To sell in one country only, fill in that country on every rate, such as `US`. The checkout then offers just that country, and an order to any other address isn't taken. A rate without countries is for the whole world, so one that you forgot is enough to let everyone order. This is about what you ship. Anyone can still buy a [download](products.md#selling-downloads), wherever they live.

Some places cost more to reach. Give them a rate of their own under **States or provinces**, for example:

| Name | Price | Countries | States or provinces |
| :-- | :-- | :-- | :-- |
| Standard | $6 | `US` | |
| Hawaii and Alaska | $18 | `US` | `HI, AK` |

Shoppers in Hawaii and Alaska now see the $18 rate and none of the ones for the whole country. That goes for free delivery too, so if they should get it, add a free rate for their states with its own smallest order. If a state's rates have a smallest order or a weight that doesn't fit, shoppers there can't order, so check that they cover everything you sell.

The codes for the US also include its territories, such as `PR` for Puerto Rico, and `AA`, `AE`, and `AP` for the military. They pay your usual US price until you give them another one.

### Places you don't deliver to

If you'd rather not ship somewhere at all, you don't have to list every state you do ship to. Fill in the country, and put the ones to skip under **Don't deliver to**. For the lower 48 states and Washington, D.C., that's:

| Name | Price | Countries | Don't deliver to |
| :-- | :-- | :-- | :-- |
| Standard | $6 | `US` | `AK, HI, PR, GU, VI, AS, MP, AA, AE, AP` |

Only want to skip Alaska and Hawaii? Then `AK, HI` is enough, and you'll still ship to the territories and the military.

The field goes with one rate. If you have a few for the same country, such as standard, express, and free delivery, fill it in on each of them. When no rate is left for an address, the checkout says that you don't deliver there. A rate that names the state under **States or provinces** still works, so you can leave Hawaii out of your express rate and give it a slower one.

If you [go back to an older version](updating.md) of Slate that doesn't know this field, it offers those rates to the whole country again.

### By weight and order size

To charge by weight, set **Smallest weight** and **Largest weight** on each rate, for example one rate up to 1 lb and another from there. Slate adds up the weights of the [variants](products.md#variants) in the cart. One without a weight counts as zero.

For free delivery on larger orders, add a rate with a price of zero and set **Smallest order**. The amount is compared after discounts. The cheapest rate is chosen until the shopper picks another.

A shopper whose address has no rate can't order, so check that every country you sell to has one. Staff who [enter an order](orders.md#entering-an-order) fill in the delivery price themselves. A [module](modules.md) can add rates of its own, such as local delivery.

## Tax

Slate can work out the tax in one of two ways:

- **[Stripe Tax](stripe-tax.md)** works out the exact tax for each address, down to the city and the district, and knows which goods are exempt. Stripe charges for it.
- **Your own rates**, which are free. Add them under **Settings**, then **Tax**, each for a country or for one state or province. They suit you if you collect tax in a few places with one rate each.

With your own rates:

- Every rate that matches the address is added. A state rate and a country rate add up.
- **Also tax delivery** applies the rate to the delivery price too.
- Each order keeps the name, the place, and the rate of every tax, so you can report them apart.
- Variants with **Charge tax** turned off are left out.

> [!NOTE]
> Slate doesn't know tax law. Check with an accountant where you have to collect tax, and your rates if you enter them yourself.

### Prices that include tax

In the US, shoppers expect tax to be added at checkout, and that's how Slate starts out. In most of Europe, and in the UK and Australia, the price on the shelf already has the tax in it. If that's your shop, open **Settings**, then **Tax**, and set **Your prices** to **Include tax**.

From then on, shoppers pay the price they see. With a rate of 20%, a mug for 12.00 stays 12.00, and Slate works out that 2.00 of it is tax. The checkout and the order both show that part.

- It goes for everything the store sells: products, delivery, event tickets, and repairs. Price lists and prices you agree on with a business include tax too.
- Slate doesn't change your prices when you switch. If you entered them without tax, raise them first.
- The price is the same for everyone. Someone in a country with another rate pays the same, and a different part of it is tax. Where you have no rate, none of it is.
- A business that [doesn't pay tax](wholesale.md#sales-tax) pays the full price too, with no tax in it. Give it a price list with lower prices if it should pay less.
- Orders you already have keep their tax as it was, and so do repairs you've already taken in.
- Each [store](stores.md) has its own setting. They share the tax rates.

If you [go back to an older version](updating.md) of Slate that doesn't know this setting, it adds the tax on top again.

## Discount codes

An order takes one code, typed at the checkout or in the cart. See [Discount codes](discounts.md).

## After the payment

The shopper comes back to a page with their order. The [emails](emails.md) link to the same page, where they can follow the delivery later. An order whose total is zero, such as with a code for 100% off, skips the payment.

If the shopper leaves without paying, their items are [held for 35 minutes](inventory.md#how-stock-is-kept-from-selling-twice) and then go back on sale. An open cart is kept for 60 days, and Slate can [remind them of it](marketing.md#abandoned-carts).
