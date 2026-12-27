# Testing a deployed store

The tests in `tests/e2e` drive a real browser against a store that is already running, and pay on the page that Stripe hosts with test cards. Run them after you deploy, and after you change anything about payments. They don't cover Square or Google Shopping.

> [!WARNING]
> Use a store that you test with. The tests change its settings while they run, and the orders and customers they make stay behind.

## Before the first run

1. In the admin, open **Modules**, then **Stripe**. Paste a secret key that starts with `sk_test_` and switch it on.
2. In Stripe, add a webhook in the same test account for the `checkout.session` events, with the address `https://your-store/api/webhooks/payments/stripe`. Paste its signing secret into the Stripe module too. Without a signing secret, the test for the webhook is skipped.
3. On your own computer, get the tests ready. You need Node 22.18 or later.

   ```shell
   npm ci
   npx playwright install chromium
   cp tests/e2e/.env.example tests/e2e/.env
   ```

4. In `tests/e2e/.env`, fill in the store's address and someone with the owner role.

   The address has to be the store's `APP_URL`. To test a shop built from the [Astro starter](../templates/astro) as well, set `SLATE_E2E_SHOP_URL`.

## Running them

```shell
npm run e2e                                   # everything
npm run e2e -- payment                        # one file
npm run e2e -- -g "3D Secure"                 # one test
npm run e2e:headed                            # in a browser you can see
npx playwright show-report tests/e2e/report   # what happened, with screenshots
```

Stripe protects its payment page against automated browsers and may show a captcha. The tests don't try to get around it. Use `npm run e2e:headed` and answer it yourself: the tests wait up to four minutes for you.

## What they check

| File | Checks |
| :-- | :-- |
| `storefront.spec.ts` | Products for sale and drafts, carts, discount codes, and that stock can't be oversold |
| `admin.spec.ts` | Signing in, API keys, that a product added in the admin goes on sale, and that options make its variants |
| `payment.spec.ts` | Totals, paying, a declined card, 3D Secure, leaving Stripe and coming back, canceling, and Stripe's webhook |
| `orders.spec.ts` | Sending an order in two parcels, and refunding it in two parts |
| `shop.spec.ts` | From the shop's home page to the checkout |

## What they leave behind

Each run adds a delivery rate, a tax rate, a discount code, an API key, and a few products, all with a name such as `E2EMXYQ9BXR`, and removes them at the end. The delivery and tax rates only apply to Antarctica, so other checkouts keep their prices. If you stop a run halfway, the next one removes its rates, code, and key, but you have to delete its products yourself.

Orders and customers can't be deleted, so those stay. The customers' addresses end in `@resend.dev`, which Resend accepts and drops. Other services may count them as bounces.

`tests/e2e/.env`, `.state`, `report`, and `results` can hold passwords, keys, and order details. Git ignores them. Look through a report before you share it.
