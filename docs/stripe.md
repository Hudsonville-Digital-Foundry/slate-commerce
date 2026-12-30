# Taking payments with Stripe

The Stripe module sends shoppers to a payment page that Stripe hosts. Card numbers never reach your server.

> [!WARNING]
> Slate has taken one real payment, with a credit card through Link, and refunded it. Typing in a card by hand, declined cards, 3D Secure, and partial refunds have only been tried in Stripe's test mode, and nobody has tried paying by bank or Klarna. Go through [Trying it](#trying-it) with a test key before you use a live one.

## Connecting

1. In the Stripe dashboard, switch to test mode or a sandbox and copy the secret key. It starts with `sk_test_`. A restricted key works too, with write access to Checkout Sessions and Refunds. For [subscriptions](subscriptions.md), also give it write access to Customers, Payment Intents, Payment Methods, and Setup Intents.
2. In Slate, open **Modules**, then **Stripe**. Paste the key and switch the module on.
3. In Stripe, add a webhook for the `checkout.session` events, with the **Endpoint URL** that the module's settings show. When Stripe asks for the payload format, choose **Snapshot**. Stripe recommends **Thin**, but Slate can't read those. Paste the webhook's signing secret into the module.

The webhook confirms an order within seconds even when the shopper closes the page. Without it, which only a test key allows, an order is confirmed when the shopper returns to your store, or after 35 minutes.

## Trying it

Go through the checkout and pay with one of [Stripe's test cards](https://docs.stripe.com/testing), such as `4242 4242 4242 4242` with any future date and any security code. The order shows as paid in the admin.

Refund it from the order's page. The refund appears in Stripe as well.

## Going live

A live key takes real money. It only works when `APP_ENV` is `production` and `APP_URL` starts with `https://`, so a copy of your store on your own computer can't charge anyone.

1. Finish activating your account in Stripe.
2. In live mode in Stripe, add the webhook again. It has its own signing secret.
3. In Slate, open **Modules**, then **Stripe**. Replace the key and the signing secret together, then save. Slate asks Stripe whether the key works.
4. Place a small order with your own card, check that it shows as paid in both places, then refund it.

Orders that were still waiting for a test payment are canceled, and their stock is for sale again. Orders paid in test mode can't be refunded once the live key is in, because no money was taken.

While a store in production has a test key, **Home** warns that shoppers can order without paying.

## Good to know

- Shoppers can pay by card or with Link, Stripe's one-click checkout. Link can also offer them their bank or Klarna when Stripe thinks it suits the order. Stripe confirms all of these right away, so the order shows as paid. Slate leaves out methods that take days to settle, because they'd hold your stock for as long.
- Don't want Klarna? Turn off **Pay later with Klarna** in your [Link settings](https://dashboard.stripe.com/settings/link) at Stripe. Bank payments come with Link, so the only way to lose those is to turn Link off in your [payment methods](https://dashboard.stripe.com/settings/payment_methods).
- When there's a subscription in the cart, shoppers only see cards, because that's what Slate can charge again for the next order.
- Your key and signing secret are stored encrypted with `APP_KEY`, and the admin doesn't show them again.
- **Test payments** is a separate module for trying the checkout without Stripe. It can't be switched on in production.
