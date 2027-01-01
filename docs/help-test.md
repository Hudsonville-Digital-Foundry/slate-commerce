# Help test Slate

Slate is open source, and a lot of it is new. You can help without writing any code: try a part of it with a test account, and tell us what happened. A shop owner who has set up Stripe or listed on eBay before will notice things our tests can't.

Every part on this page already passes our own tests. Those tests talk to a stand-in that we built to behave like the real service, so nobody has tried these parts with a real account yet. That's where you come in.

## Before you start

- **Use a test store.** [Trying Slate](trying-slate.md) gives you a demo store on your own computer. Don't test on a store that takes real orders.
- **Use test keys or a sandbox.** Stripe, PayPal, Shippo, Square, and eBay all hand out test accounts for free, and no money moves in them. Each guide below says where to get one.
- **Keep real customers out of it.** Use made-up names and your own email address.

## Pick something to try

One of these is plenty. Pick the one closest to how you really sell.

| Try this | You need | Start here |
| --- | --- | --- |
| Renew a subscription with a card that Stripe saved | A free Stripe account and its test keys | [Subscriptions](subscriptions.md#trying-it) |
| Let Stripe Tax work out the tax on an order | A Stripe sandbox | [Stripe Tax](stripe-tax.md#trying-it) |
| Pay for an order with PayPal | A PayPal developer sandbox | [PayPal](paypal.md#trying-it) |
| Buy and print a shipping label | A Shippo test token | [Shipping labels](shipping-labels.md#trying-it) |
| Print an order on your 3D printer | A Bambu Lab printer and Bambuddy | [3D printing with Bambuddy](bambuddy.md#trying-it) |
| Print an order through Printago | A Commercial account at Printago with a SKU in it | [3D printing with Printago](printago.md#trying-it) |
| List a product on eBay | An eBay developer sandbox | [eBay](ebay.md) |
| List a product on Etsy | An Etsy shop of your own, since Etsy has no test site, and a product you don't mind experimenting with | [Etsy](etsy.md) |
| Keep stock in step with Square | A Square sandbox | [Square](square.md) |
| Sync with Shopify, Lightspeed R-Series, or WooCommerce | A development store, or a few products you can spare | [Sync](sync.md) |
| Move a store over | An export from Shopify, or a WooCommerce site | [Moving to Slate](moving.md) |
| Schedule a post to Facebook, Instagram, Threads, or Bluesky | An account you don't mind posting one test to | [Social media](social-media.md) |
| Look up trading cards and their prices | Nothing but a few card names | [Trading card singles](singles.md) |
| Sell a few cards on TCGplayer | A Level 4 seller account | [Selling on TCGplayer](tcgplayer.md) |
| List your products on Google, Facebook, Instagram, Pinterest, or ChatGPT | An account for businesses at one of them | [Product feeds](google-shopping.md) |
| Scan tickets at the door | A phone, and a friend who plays the guest | [Events and tickets](events.md#check-people-in) |
| Put a ticket in Apple Wallet or Google Wallet | An Apple developer account, or a Google issuer account | [Wallet tickets](wallet-tickets.md) |
| Sell on a WordPress site | A WordPress site for testing, with the theme and plugins you really use | [WordPress](wordpress.md) |
| Keep images in a bucket | A bucket at Amazon S3, Cloudflare R2, or a similar service | [Product images](images.md) |
| Install Slate on a real server | A small server and a domain name | [Installing Slate](install.md) |

[What's ready](status.md) lists exactly what each part has and hasn't been through.

## Tell us what happened

[Open an issue on GitHub](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/issues) and tell us:

1. What you tried, and which service you tried it with.
2. What you expected to happen.
3. What happened instead. A screenshot helps, and so does the exact wording of any error.
4. Where Slate was running: the demo on your computer, or a server.

"It worked" is worth an issue too. That's how a part moves off this list.

Leave keys, tokens, and passwords out of the issue, and blur them in screenshots. Test keys are still keys.

If you think you've found a security problem, please don't open an issue. Follow [Reporting a problem in Slate](security.md#reporting-a-problem-in-slate) instead.
