# Testing a deployed store

The tests in `tests/e2e` drive a real browser against a store that is already running, and pay on the page that Stripe hosts with test cards. Run them after you deploy, and after you change anything about payments. They don't cover Square or the product feeds.

If you're working on Slate itself, you don't need a deployed store. See [Testing a change to Slate](#testing-a-change-to-slate).

> [!WARNING]
> Use a store that you test with. The tests change its settings while they run, and the orders and customers they make stay behind.

## Before the first run

1. In the admin, open **Modules**, then **Stripe**. Paste a secret key that starts with `sk_test_` and switch it on. You can also put the key in `tests/e2e/.env` in step 4, and the tests do this for you.
2. In Stripe, add a webhook in the same test account for the `checkout.session` events, with the address `https://your-store/api/webhooks/payments/stripe` and **Snapshot** as the payload format. Paste its signing secret into the Stripe module too. Without a signing secret, the test for the webhook is skipped.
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
| `phone.spec.ts` | On a screen the size of a phone: the menu, the bar at the bottom, lists that fit, and what you see without internet |
| `accessibility.spec.ts` | Contrast, names of fields and buttons, and everything else that [axe](https://github.com/dequelabs/axe-core) can check by itself, in light and dark, on each kind of page in the admin, some of them on a phone, the checkout, and the shop. It can't tell whether a page makes sense with a screen reader. |

## What they leave behind

Each run adds a delivery rate, a tax rate, a discount code, an API key, and a few products, all with a name such as `E2EMXYQ9BXR`, and removes them at the end. The delivery and tax rates only apply to Antarctica, so other checkouts keep their prices. If you stop a run halfway, the next one removes its rates, code, and key, but you have to delete its products yourself.

Orders and customers can't be deleted, so those stay. The customers' addresses end in `@resend.dev`, which Resend accepts and drops. Other services may count them as bounces.

`tests/e2e/.env`, `.state`, `report`, and `results` can hold passwords, keys, and order details. Git ignores them. Look through a report before you share it.

## Testing a change to Slate

`tests/e2e/run.sh` starts a new demo store, runs the tests against it, and stops it again. You need Go, Node, and an empty Postgres database.

```shell
npm ci && npm ci --prefix packages/storefront && npm ci --prefix templates/astro
npm run build
npx playwright install chromium
DATABASE_URL=postgres://postgres@127.0.0.1/slate_e2e tests/e2e/run.sh            # everything
DATABASE_URL=postgres://postgres@127.0.0.1/slate_e2e tests/e2e/run.sh payment    # one file
```

Empty the database before you run it again. A stand-in takes Stripe's place, so you don't need an account, and nothing leaves your computer. GitHub runs the same script for every pull request.

### With the real Stripe

The stand-in only does what we think Stripe does. So before each release, GitHub also pays on Stripe's own page, in its test mode. That needs a key, which you add once:

1. In Stripe, make a sandbox that nothing else uses, and copy its secret key. It starts with `sk_test_`.
2. On GitHub, open the repository's **Settings**, then **Secrets and variables**, then **Actions**. Add a secret called `STRIPE_TEST_KEY` with that key. An organization's secret works too.
3. Open **Actions**, then **Store tests**, and choose **Run workflow** to see that it works.

You don't need to add a webhook. Stripe's own command line tool passes the events on. While there's no key, a release goes ahead without this test and shows a warning.

To do the same on your own computer, set `SLATE_E2E_STRIPE_KEY` when you start `run.sh`. That needs Docker too.
