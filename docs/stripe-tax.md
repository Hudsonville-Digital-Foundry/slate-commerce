# Sales tax with Stripe Tax

The Stripe Tax module works out the sales tax on every order from the full address: the state, the county, the city, and any special district. It knows which goods are exempt where, and it keeps the records that you file with. You need a Stripe account for it, but shoppers can pay with any service, such as [PayPal](paypal.md).

> [!WARNING]
> Slate has only been tested against a simulated Stripe Tax. Go through [Trying it](#trying-it) before you rely on it.

If [your prices include tax](checkout.md#prices-that-include-tax), Stripe works out how much of each price is tax, and the price stays what it is.

## What it costs

Stripe charges for each paid order that Slate reports, and for calculations beyond the ten that come with each. In December 2026 that was $0.50 for an order and $0.05 for an extra calculation. An order costs the same when no tax is due on it. See [the Stripe Tax prices](https://stripe.com/tax/pricing) for today's.

Slate asks for a calculation once a shopper has entered a complete ZIP code, and again when the address, the cart, or the delivery changes.

## Connecting

1. In Stripe, open **Tax** and enter your business address and the usual tax code of what you sell, such as **General - Tangible Goods**.
2. Under **Registrations**, add every state where you are registered to collect tax. Stripe charges **no tax** anywhere else, so don't leave one out. Registering with a state is up to you: ask an accountant where you have to.
3. In Slate, open **Modules**, then **Stripe Tax**. Paste your secret key and switch the module on. Slate checks that Stripe Tax is set up and has at least one registration. A restricted key needs write access to everything under Tax.
4. Keep a rate under **Settings**, then **Tax**, for each state where you collect tax. See [When Stripe doesn't answer](#when-stripe-doesnt-answer).

## Food, clothing and other special goods

Many states don't tax groceries, and some don't tax clothing. Open such a product and choose its **Tax code**: type a word such as *clothing* to search the list that Stripe keeps. A product without a code counts as your usual kind of goods.

Turn off **Charge tax** on a variant that is never taxed anywhere, such as a gift card.

## Filing

Slate reports an order to Stripe once it is paid, and each refund when it is made. An order that a business [pays later](wholesale.md#paying-later) is reported when it is placed, and taken back if you cancel it before it was paid. Download the reports in Stripe under **Tax**, and file with them. Slate doesn't file for you.

A refund is spread over what is left of the order's items, delivery, and tax, because Slate doesn't ask which of them it is for.

Orders that shoppers never pay for aren't reported. Neither are orders from before you switched the module on, and orders from [other systems](sync.md).

## When Stripe doesn't answer

Slate then uses your own rates under **Settings**, so that you don't miss a sale. The order says that it needs attention once it is paid. Check its tax, and add it to your tax reports yourself, because Stripe doesn't know about it.

Without any rates of your own, shoppers are asked to try again in a few minutes.

## Businesses that don't pay tax

Mark the [business account](wholesale.md#sales-tax) as exempt. Slate tells Stripe with each of its orders, so the sale is in your reports without tax.

## Trying it

1. In a Stripe sandbox, set up Tax and add a registration, for example for Michigan.
2. Use the sandbox's key, which starts with `sk_test_`, in the module.
3. Check out with an address in that state and one in another state. Compare the tax with what you expect.
4. Pay, and look for the order in Stripe under **Tax**, then **Transactions**. Refund part of it and check that the refund shows up too.

Stripe doesn't promise that a sandbox has the latest rates, and it allows 1,000 calculations a day there.

## Going live

Registrations in a sandbox don't count for real orders. Set up Tax and add your registrations again in live mode, then replace the key in the module. Slate checks both again. While a store in production has a test key, **Home** warns you.

## Switching it off

Your own rates take over at once. Slate also stops reporting refunds of orders that Stripe worked out the tax for, so add those in Stripe yourself.
