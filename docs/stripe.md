# Taking payments with Stripe

The Stripe module sends shoppers to a payment page that Stripe hosts. Card numbers never reach your server.

> [!WARNING]
> Slate accepts Stripe test keys only for now, and refuses live ones. It has been tested against a simulated Stripe, not a real account yet.

## Connecting

1. In the Stripe dashboard, switch to test mode or a sandbox and copy the secret key. It starts with `sk_test_`. A restricted test key works too.
2. In Slate, open **Modules**, then **Stripe**. Paste the key and switch the module on.
3. In Stripe, add a webhook for the `checkout.session` events, with the address `https://your-store/api/webhooks/payments/stripe`. Paste its signing secret into the module.

The webhook confirms an order within seconds even when the shopper closes the page. Without it, an order is confirmed when the shopper returns to your store, or after 35 minutes.

## Trying it

Go through the checkout and pay with one of [Stripe's test cards](https://docs.stripe.com/testing), such as `4242 4242 4242 4242` with any future date and any security code. The order shows as paid in the admin.

Refund it from the order's page. The refund appears in Stripe as well.

## Good to know

- Only cards are offered. Slower methods can take days to settle and would hold your stock for as long.
- Your key and signing secret are stored encrypted with `APP_KEY`, and the admin doesn't show them again.
- **Test payments** is a separate module for trying the checkout without Stripe. It can't be switched on in production.
