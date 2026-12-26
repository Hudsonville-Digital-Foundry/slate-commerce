# Subscriptions

Some things run out on a schedule: coffee, filaments, the monthly box. With subscriptions, your customers order once and get it again every week, every month, or however often you like. Slate places each order, charges the card they left, and tells them about it.

> [!IMPORTANT]
> The charges have only been tried with a pretend Stripe so far, not with real cards. [Try it](#trying-it) with test payments before you sell a subscription.

## Setting it up

1. An owner opens **Modules** and switches on **Subscriptions**.
2. Switch on [Stripe](stripe.md) too, if you haven't yet. Subscriptions need a way to pay that can keep a card, and for now that's Stripe. Shoppers don't see PayPal or paying later when they have a subscription in their cart.
3. Open **Subscriptions**, then **Plans**, and add one. A plan says how often an order comes, and what subscribers save, such as "Every month" with 10 percent off.
4. Open a product, and check the plans that it comes with under **Subscriptions**. Check **Only sell it as a subscription** if nobody should buy it just once.

The [Astro starter](storefronts.md) shows the plans on the product's page. If you built your own shop, see the [storefront API](storefront-api.md#subscriptions). The WordPress plugin can't sell subscriptions yet.

If you use a restricted key for Stripe, it needs a few more permissions. [The Stripe guide](stripe.md) has the list.

## What your customers see

At checkout, they see what each order costs, how often it comes, and when the next one is. They have to check a box to agree to it before they can pay. That first order also saves their card with Stripe. Slate never sees the number.

They can have a subscription and other things in the same cart, or a few subscriptions with different plans. Store credit can't pay for an order with a subscription in it, because Slate needs a card for the next ones. A discount code only counts for the first order.

Then they get an email with a link to their own page, where they can:

- skip the next order
- pause and resume
- send it to another address
- use another card
- cancel, without having to call you

The link is in every email about the subscription. Customers with an [account](customers.md#accounts) find it there too.

> [!NOTE]
> Many places have laws about orders that renew by themselves. They're usually about saying clearly what it costs, asking first, sending a reminder, and making it easy to cancel. Slate is built with those in mind, but it can't tell you what applies to your store. Check that before you start.

## When an order is due

On the day, Slate places the order and charges the card. It shows up under **Orders** like any other, and you send it the same way.

- **The price** of the products stays what the customer agreed to, even if you change it in your shop. Delivery and tax are worked out again each time, because those can change. If your prices include tax when they sign up, they still do on every order that follows.
- **The date** counts from the first order. Someone who starts on January 31 gets the next ones on February 28 and March 31.
- **A reminder** goes out a few days before, with the price and how to cancel. Choose how many days under **Modules**, then **Subscriptions**. For a yearly plan it's at least 20 days. Plans that repeat within two weeks don't get one, so that nobody hears from you all the time.

If your server was off for a while, each customer gets one order when it's back, not all the ones they missed.

## When something goes wrong

| What happened | What Slate does |
| :-- | :-- |
| The card is declined | Cancels that order, puts the stock back, and emails the customer. It tries again after 1, 3, and 5 more days. After that, it pauses the subscription until they give another card. |
| Something is sold out, or you don't sell it anymore | Doesn't charge anything. It emails the customer once that the order is late, and tries again every day. |
| You don't deliver to their address anymore | The same. They can change the address on their page. |
| Stripe doesn't answer | Keeps the order waiting and asks again every ten minutes. It checks what happened to the first charge, so nobody pays twice. |
| Your Stripe key stopped working | Tries again every day and doesn't bother the customer, because it isn't their fault. |

To see who's stuck, open **Subscriptions** and choose **Has a problem**. Each one says what's wrong and when Slate tries again.

## Helping a customer

Open the subscription to skip an order, pause, resume, or cancel it for them. They get an email each time. The history shows what happened and who did it.

You can't change someone's card, and you can't charge it for anything else. If they need to give another one, they do that from the link in their emails.

To give money back, [refund the order](orders.md) as usual. That doesn't cancel the subscription.

## Changing or ending a plan

When you change a plan, it only counts for new subscribers. Everyone else keeps the price and the schedule they agreed to. Turn off **Open to new subscribers** or delete the plan to stop selling it. Customers who have it keep getting their orders until they cancel, or you do.

> [!WARNING]
> If you switch the **Subscriptions** module off, Slate stops placing these orders and stops charging. Customers can still open their page and cancel. When you switch it back on, orders that were due in the meantime are placed right away, one for each customer.

## Trying it

1. On a store that isn't live, switch on **Test payments** under **Modules**.
2. Make a plan that repeats every day, and choose it on a product.
3. Subscribe to it in your shop. On the test payment page, you can also pay with a card that gets declined next time.
4. Come back tomorrow. You should have a second order, or an email about the declined card.

## What it doesn't do yet

- Take PayPal
- Let customers change what's in it, or how often it comes. They can cancel and start another one.
- Free trials, or a price that changes after a while
- Bring subscriptions over from Shopify or WooCommerce
