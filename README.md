# Slate

Slate is open-source commerce for a business that sells online, at the counter, and everywhere in between. It runs your online store and keeps your products, stock, and orders in step with your counter and the other places you sell. If you've used Shopify, it should feel familiar. It runs on a server you choose, so your data stays yours.

> [!WARNING]
> Slate is in early development and is not ready for live stores. It has never taken a real payment, and it is built on Laravel Go, which is itself still in beta.

## What it does today

- **Products and stock**: variants, collections, images, videos, several locations, and stock that can't be sold twice.
- **Checkout**: hosted by Slate, with flat shipping rates, fixed tax rates, discount codes, Stripe, and PayPal.
- **Orders**: fulfillment, [shipping labels](docs/shipping-labels.md), refunds, cancellation, and emails.
- **3D printing**: paid orders go to your print queue, through [Bambuddy](docs/bambuddy.md) for Bambu Lab printers or [Printago](docs/printago.md) for many other brands.
- **Wholesale**: [business accounts](docs/wholesale.md) with their own prices and case quantities, from the same stock.
- **Subscriptions**: [orders that repeat](docs/subscriptions.md) every week, every month, or as often as you like, on a card that Stripe keeps.
- **Marketing**: [campaigns, segments, and automatic emails](docs/marketing.md), and a [social media calendar](docs/social-media.md).
- **Customers**: accounts without passwords, saved addresses, order history, and [product reviews](docs/reviews.md) that you moderate. [Rewards](docs/rewards.md) give them points for what they buy.
- **At the counter**: [store credit](docs/store-credit.md), [trade-ins](docs/trade-ins.md), [consignment](docs/consignment.md), and [repairs](docs/repairs.md) with an online estimate.
- **Selling in person**: products, stock, and sales stay in step with [Square](docs/square.md) and [Lightspeed R-Series](docs/sync.md). Slate has no register of its own.
- **Sync**: run your store from Slate while you sell with [Shopify, Lightspeed R-Series, or WooCommerce](docs/sync.md). Products and stock stay in step, and their orders are copied in.
- **eBay**: [list products](docs/ebay.md) there, with price and stock kept in step and orders copied in.
- **Etsy**: [list products](docs/etsy.md) there too, in the same way.
- **Google Shopping**: a product feed that Google Merchant Center fetches.
- **Moving from Shopify**: imports [CSV exports](docs/shopify.md) of products, stock, customers, orders, blog posts, events, and pages.
- **Moving from WooCommerce**: imports [products, stock, customers, orders, coupons, and reviews](docs/woocommerce.md) from a running store.
- **Your own storefront**: a [JavaScript SDK](packages/storefront), an [Astro starter](templates/astro), and a built-in web server for static sites.
- **WordPress**: a [plugin](docs/wordpress.md) that sells your products on a WordPress site and shows your posts, events, and guides, with your own theme.
- **Website**: [pages, a blog, and repair guides](docs/website.md) that you write in the admin and show on any site through the API. Slate drafts the email and the social post about them.
- **Events**: [a calendar with free or paid tickets](docs/events.md), Apple Wallet and Google Wallet, and check-in with a phone that keeps working when the internet drops.
- **Modules**: payment services, sales channels, shipping, and tax plug in through [one small interface](docs/modules.md).

One installation runs one store, or [several](docs/stores.md) of the same company.

## Try it

You need Docker.

```shell
git clone https://github.com/Hudsonville-Digital-Foundry/slate-commerce.git
cd slate-commerce
cp .env.example .env
docker compose build
docker compose run --rm --no-deps slate key:generate --show   # put this in .env as APP_KEY
docker compose up -d
docker compose exec slate ./slate db:seed demo
```

Open <http://localhost:8000/admin> and sign in as `owner@example.com` with the password `password`. The demo store has products and test payments, so you can go through a whole order. To see a shop, build the [Astro starter](templates/astro). [Trying Slate](docs/trying-slate.md) has the steps.

To run a store on your server, see [Installing Slate](docs/install.md). The first release is coming soon.

## Documentation

The same pages are at <https://slate.hudsonvilledigital.com/docs/>, with search.

Start here:

- [What's ready](docs/status.md)
- [Help test Slate](docs/help-test.md), no code needed
- [Trying Slate](docs/trying-slate.md)
- [Installing Slate](docs/install.md)
- [Setting up your store](docs/setup.md)

Moving to Slate:

- [Planning your move](docs/moving.md)
- [Moving from Shopify](docs/shopify.md)
- [Moving from WooCommerce](docs/woocommerce.md)
- [Moving from Lightspeed](docs/lightspeed.md)
- [Moving from Square](docs/moving-from-square.md)
- [Importing from other systems](docs/csv-files.md)
- [Keeping old links working](docs/redirects.md)

Running your store:

- [Products and collections](docs/products.md)
- [Stock and locations](docs/inventory.md)
- [Trading card singles](docs/singles.md)
- [Selling on TCGplayer](docs/tcgplayer.md)
- [Orders](docs/orders.md)
- [Shipping labels](docs/shipping-labels.md)
- [3D printing with Bambuddy](docs/bambuddy.md)
- [3D printing with Printago](docs/printago.md)
- [Customers](docs/customers.md)
- [Rewards](docs/rewards.md)
- [Product reviews](docs/reviews.md)
- [Checkout, delivery, and tax](docs/checkout.md)
- [Discount codes](docs/discounts.md)
- [Wholesale](docs/wholesale.md)
- [Subscriptions](docs/subscriptions.md)
- [Store credit](docs/store-credit.md)
- [Trade-ins](docs/trade-ins.md)
- [Consignment](docs/consignment.md)
- [Repairs](docs/repairs.md)
- [Emails](docs/emails.md)
- [Marketing emails](docs/marketing.md)
- [Text messages](docs/texts.md)
- [Social media](docs/social-media.md)
- [Reports and dashboards](docs/reports.md)
- [Staff and roles](docs/staff.md)

Payments:

- [Taking payments with Stripe](docs/stripe.md)
- [Sales tax with Stripe Tax](docs/stripe-tax.md)
- [Taking payments with PayPal](docs/paypal.md)

Selling in more places:

- [Selling with Square](docs/square.md)
- [Listing products on Google](docs/google-shopping.md)
- [Selling on eBay](docs/ebay.md)
- [Selling on Etsy](docs/etsy.md)
- [Setting up sync](docs/sync.md)
- [Rules, stock, and orders](docs/sync-rules.md)
- [Following your syncs](docs/sync-monitoring.md)

Your shop:

- [Building a storefront](docs/storefronts.md)
- [Pages and your blog](docs/website.md)
- [Hosting your storefront](docs/hosting.md)
- [Astro starter for Slate](templates/astro)
- [Slate storefront SDK](packages/storefront)
- [Selling on WordPress](docs/wordpress.md)

Hosting Slate:

- [Hosting Slate on your own server](docs/self-hosting.md)
- [Hosting Slate in the cloud](docs/cloud-hosting.md)
- [Staying available](docs/availability.md)
- [Planning your backups](docs/backups.md)
- [Keeping your store secure](docs/security.md)

Looking after the server:

- [Updates and backups](docs/updating.md)
- [Settings on the server](docs/configuration.md)
- [Product images, videos, and CDNs](docs/images.md)
- [Commands](docs/commands.md)
- [Watching your server](docs/monitor.md)
- [When something is wrong](docs/troubleshooting.md)

Developers:

- [APIs](docs/api.md)
- [The storefront API](docs/storefront-api.md)
- [The admin API](docs/admin-api.md)
- [Webhooks](docs/webhooks.md)
- [Writing a module](docs/modules.md)
- [Writing a connector](docs/connectors.md)
- [Testing a deployed store](docs/e2e.md)

## Working on Slate

You need Go 1.27, Node 22, and PostgreSQL 16 or later.

```shell
cp .env.example .env            # then set DATABASE_URL
npm install
npm install --prefix packages/storefront
go run . key:generate
go run . migrate --seed         # with the demo store
npm run dev                     # http://localhost:8000
```

Before you open a pull request:

```shell
gofmt -l . && go vet ./... && go test ./...
npm run types:check && npm run check
npm test --prefix packages/storefront
```

`go test` uses the database in `DATABASE_URL` and undoes its changes. If you change `openapi/storefront.yaml`, run `npm run generate --prefix packages/storefront` too. The [WordPress plugin](packages/wordpress) has its own tests.

The website in `site/` shows these docs and has its own `package.json`. Run it with `npm install` and `npm run dev` in that folder. Every page in `docs/` needs a place in the sidebar in `site/astro.config.mjs`. `npm run build` checks that, and that every link between the pages leads somewhere.

## License

Slate is licensed under the [Apache License 2.0](LICENSE).

## Trademarks

Shopify is a trademark of Shopify Inc. Slate isn't affiliated with or endorsed by Shopify, or by any other company whose products it works with. Their names belong to their owners, and [Trademarks](docs/trademarks.md) lists whose is whose.
