# What's ready

Slate is in early development and isn't ready for live stores yet. This page says what you can rely on, what's new and still needs a real-world test, and what Slate doesn't do.

## Works today

- Products with variants, collections, and images, also for each variant
- [Galleries](products.md#images-and-videos) that mix images, animations, videos, and links to YouTube and Vimeo
- [Collections](products.md#collections) that fill themselves by rules, such as a tag or a price
- [Smaller versions of images](images.md) for phones
- Selling downloads, such as e-books and patterns
- [Bundles](bundles.md) of several products, with the stock taken from each
- Stock at several locations, held while a shopper pays
- Checkout with delivery rates by order size, country, state, and weight, fixed tax rates, discount codes, and a separate billing address
- Personalized items, such as a name to engrave, for storefronts that ask for one
- Orders: entering them for a customer, sending in one or more parcels, refunds, cancellation, and emails
- [Shipping labels](shipping-labels.md) that you buy, print, and void from an order
- [Customer accounts](customers.md#accounts) with a code by email instead of a password, saved addresses, and past orders
- [Store credit](store-credit.md) that customers spend at checkout
- [Trade-ins](trade-ins.md), [consignment](consignment.md), and [repairs](repairs.md), with an online estimate and payment
- [Repair parts](repair-parts.md) that repairs take from stock, with orders at suppliers, and [guides](repair-guides.md) for your staff that you can share with your customers
- [Trading card singles](singles.md) by condition and finish, with buy offers and scanning with a camera
- [Product reviews](reviews.md) that you publish and answer
- [Wholesale](wholesale.md) prices, case quantities, tax exemption, and paying later for business accounts, which businesses can apply for
- [Subscriptions](subscriptions.md) that place and pay for orders by themselves, with a page where customers skip, pause, or cancel
- [Marketing emails](marketing.md): campaigns, segments, abandoned carts, and other automatic emails
- [Rewards](rewards.md): points for orders online and in person, birthdays and friends, levels, and what customers get for their points
- [Text messages](texts.md) to customers who asked for them: marketing, news about their order or repair, and codes to sign in
- Imports of Shopify's CSV exports
- [Imports from a WooCommerce store](woocommerce.md)
- [Redirects](redirects.md) from your old store's addresses
- The storefront and admin APIs, webhooks, the JavaScript SDK, the Astro starter, and hosting for static sites
- [Selling on a WordPress site](wordpress.md) with your own theme
- [Events](events.md) that repeat, free and paid tickets, and check-in with a phone that keeps going when the internet drops
- [Several stores](stores.md) of one company in one installation
- Staff roles, [invitations by email](staff.md#inviting-someone), [alerts](staff.md#alerts) that each person chooses, and a [second step](staff.md#a-second-step-when-you-sign-in) when they sign in
- Modules that you switch on in the admin
- A [system monitor](monitor.md) for the server and the background work
- Updating without closing the store, from [the admin](updating.md#updating-from-the-admin), by hand, or [every night by itself](updating.md#automatic-updates), and going back, backing up, and restoring with one command each. Installing takes one command too, once the first release is out.

## New, and you can help test it

These parts pass our own tests, but those tests talk to simulated versions of the services, not real accounts. So nobody has tried them for real yet, and you shouldn't trust them with real money or real customers until someone has. You don't need to write code to help: [Help test Slate](help-test.md) says how to try one with a test account and tell us what happened.

- **Stripe.** Live keys are accepted, but Slate has never taken a real payment. [Try a test key first](stripe.md#trying-it).
- **Subscriptions.** Slate has never charged a saved card at Stripe itself. [Try them with test payments first](subscriptions.md#trying-it).
- **Stripe Tax.** It has never worked out the tax on a real order. [Try a sandbox first](stripe-tax.md#trying-it).
- **PayPal.** It has never run against PayPal itself. [Try the sandbox first](paypal.md#trying-it).
- **Shipping labels.** Slate has never bought one from Shippo itself. [Try a test token first](shipping-labels.md#trying-it).
- **3D printing.** Orders have gone to a real [Bambuddy](bambuddy.md) server, but with a pretend printer. [Start with one small print](bambuddy.md#trying-it). [Printago](printago.md) has never had an order from Slate at all, so [try that one](printago.md#trying-it) before you count on it.
- **Text messages.** Slate has never sent one through Twilio itself. [Start with your own phone](texts.md#setting-it-up).
- **Social media.** Posts have never gone to a real Facebook, Instagram, Threads, or Bluesky account. [Start with one post](social-media.md) on each.
- **Square.** Start with a Square sandbox.
- **Sync** with Shopify, Lightspeed R-Series, and WooCommerce. Start with a development store or a few products.
- **eBay.** Slate has never listed anything on eBay itself. [Try the sandbox first](ebay.md).
- **Etsy.** Slate has never listed anything on Etsy itself. Etsy has no test site, so [start with one product](etsy.md).
- **Images and videos in a bucket.** Tried with an S3-compatible server on the same machine, not with Amazon S3, Cloudflare R2, or a real CDN.
- **YouTube and Vimeo.** Links, their covers, and their players were tried without reaching the real sites.
- **Card catalogs and market prices.** Scryfall, TCGdex, JustTCG, and TCGplayer's file were tried with made-up answers. [Try a few cards first](singles.md).
- **Scanning cards.** Slate has never talked to TCGGraph itself, only to made-up answers, and the camera was tried with a video of invented cards. [Scan a few cards first](singles.md#scanning-cards) and check the printing of each.
- **Selling on TCGplayer.** Slate's file has never been uploaded to TCGplayer itself. [Start with a few cards](tcgplayer.md).
- **Tickets in wallets.** No ticket has been opened in Apple Wallet or Google Wallet itself. [Try one on your own phone first](wallet-tickets.md). The codes, and scanning them, don't depend on it.
- **Ticket scanning.** We tried it in a desktop browser with a pretend camera, not with real phones at a real door. [Run through it once](events.md#check-people-in) before your event.
- **Google Shopping.** The feed hasn't been through Merchant Center yet.
- **WooCommerce imports.** The importer has only read a simulated store. It may not be able to copy the files of downloadable products.
- **WordPress.** The plugin hasn't been tried with popular themes, page builders, caching plugins, or SEO plugins, or on a live site. That includes the new pages for posts, events, and guides.
- **Shopify imports.** The test files follow Shopify's documented format, but didn't come from a real store.
- **A real server.** Installing, updating, and going back were tested in containers on one machine. The installer's own setup of Docker, a nightly update from cron, and a real HTTPS certificate haven't been tried. No live store has run on the [setup we recommend](self-hosting.md) yet.

Slate is built on Laravel Go, which is in beta and still changes between versions.

## Not there yet

- Showing prices with tax to some shoppers and without tax to others, checking VAT numbers, and VAT invoices
- Filing sales tax
- Invoices as a PDF, and orders that are paid in parts
- Live delivery rates from carriers at checkout, and labels for parcels that need a customs form
- Paying consignment owners by bank transfer
- Gift cards
- Bundles that shoppers put together themselves
- Discounts without a code, or for some products or customers only
- Marketplaces other than eBay and Etsy, such as Amazon, and point of sale systems other than Square and Lightspeed R-Series
- Adding Slate's own orders to synced systems. Their orders are copied into Slate, not the other way around.
- Videos in social media posts, and networks other than Facebook, Instagram, Threads, and Bluesky
- Admin screens added by modules
- More than one currency
- Editing or deleting customers in the admin, and changing many products at once
- A point of sale of Slate's own. At the counter, Slate works with Square and Lightspeed R-Series.
- Running on [several servers](availability.md#why-not-several-servers), with a managed database or on Kubernetes
- A second step when staff sign in, and backups that are encrypted by themselves. See [Keeping your store secure](security.md).

To ask for something or report a problem, [open an issue on GitHub](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/issues).
