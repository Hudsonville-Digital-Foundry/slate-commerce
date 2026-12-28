# Taking payments with PayPal

The PayPal module sends shoppers to PayPal to approve the payment. When they come back, or when PayPal's webhook arrives, Slate asks PayPal to take the money. It works on its own or next to [Stripe](stripe.md), and shoppers choose at checkout.

> [!WARNING]
> Slate has only been tested against a simulated PayPal. Go through [Trying it](#trying-it) in PayPal's sandbox before you go live.

You need a PayPal business account.

## Connecting

1. In the [PayPal Developer Dashboard](https://developer.paypal.com/dashboard/), switch to **Sandbox** and create an app. Copy its client ID and secret.
2. In the app, add a webhook with the **Webhook URL** that Slate shows under **Modules**, in PayPal's settings. Choose **Checkout order approved**, **Payment capture completed**, **Payment capture declined**, and **Payment capture denied**. Copy the webhook's ID.
3. In Slate, open **Modules**, then **PayPal**. Leave **Environment** on `sandbox`, paste the client ID, secret, and webhook ID, and switch the module on. Slate checks them with PayPal.

The webhook makes sure that shoppers who approve the payment and then close the page are still charged. Without it, which only the sandbox allows, their order is canceled after 35 minutes, and they aren't charged.

## Trying it

The dashboard lists sandbox accounts under **Testing tools**. Go through the checkout, choose **PayPal**, and sign in on PayPal's page with the personal sandbox account. The order shows as paid in the admin.

Then try it once more and close PayPal's page as soon as you have approved the payment. The order should show as paid within a minute, which proves that the webhook works. PayPal's webhook simulator can't be used for this, because its events aren't signed for your webhook.

Refund an order from its page. The refund appears in the business sandbox account as well.

## Going live

Live payments only work when `APP_ENV` is `production` and `APP_URL` starts with `https://`, so a copy of your store on your own computer can't charge anyone.

1. In the dashboard, switch to **Live**, create an app, and add the webhook again. The client ID, the secret, and the webhook ID are all different from the sandbox's.
2. In Slate, open **Modules**, then **PayPal**. Set **Environment** to `live` and replace all three together, then save.
3. Place a small order from another PayPal account, check that it shows as paid in both places, then refund it.

Orders that were still waiting for a sandbox payment are canceled, and their stock is for sale again. Orders paid in the sandbox can't be refunded once the store is live, because no money was taken.

While a store in production uses the sandbox, **Home** warns that shoppers can order without paying.

## Good to know

- Only methods that pay at once are accepted, so eChecks can't hold your stock for days.
- PayPal sometimes holds a payment for review, or until you accept a currency that your account doesn't have. The order then waits, with its stock, until PayPal decides. It can't be canceled in Slate until then. Look the payment up in PayPal.
- The delivery address is passed on to PayPal, which asks for it in its seller protection. If PayPal doesn't accept an address, the payment goes ahead without it.
- The order number is the **Custom ID** in PayPal's transaction details.
- PayPal can't be switched on in a store that sells in a currency it doesn't take. That includes Hungarian forints and Taiwan dollars, which PayPal only takes in whole amounts.
- Your secret is stored encrypted with `APP_KEY`, and the admin doesn't show it again.
