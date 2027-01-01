# What's ready

Slate is in beta. This page says what you can rely on, what's new and still needs a real-world test, and what Slate doesn't do.

## The short version

- **You can try all of it today**, on [your own computer](trying-slate.md) or with [a beta on a server](install.md).
- **It takes real payments.** A real credit card has paid for an order through Stripe, and the refund worked too. That's one order so far.
- **It's still a beta.** Its database can change between versions, so [updates from a beta](updating.md#test-versions) close the store for a few minutes. Your products and orders come along.
- **Most of what it does on its own works.** The parts that talk to other companies are [new](#new-and-you-can-help-test-it), and they need people to try them.

## Works today

### Your online store

- Products with variants, and images for each variant
- [Galleries](products.md#images-and-videos) that mix images, animations, videos, and links to YouTube and Vimeo, with [smaller versions](images.md) for phones
- [Collections](products.md#collections) that fill themselves by rules, such as a tag or a price
- [Bundles](bundles.md) of several products, with the stock taken from each
- Selling downloads, such as e-books and patterns
- Personalized items, such as a name to engrave, for storefronts that ask for one
- [Checkout](checkout.md) with delivery rates by order size, country, state, and weight, fixed tax rates, discount codes, and a separate billing address
- [Subscriptions](subscriptions.md) that place and pay for orders by themselves, with a page where customers skip, pause, or cancel
- [Product reviews](reviews.md) that you publish and answer
- [Pages and a blog](website.md) that you write in the admin
- [Events](events.md) that repeat, free and paid tickets, and check-in with a phone that keeps going when the internet drops

### Stock and orders

- [Stock](inventory.md) at several locations, held while a shopper pays
- [Orders](orders.md): entering them for a customer, sending in one or more parcels, refunds, cancellation, and emails
- [Shipping labels](shipping-labels.md) that you buy, print, and void from an order
- [Reports and dashboards](reports.md), on screen or by email

### At the counter

- [Store credit](store-credit.md) that customers spend at checkout
- [Trade-ins](trade-ins.md), [consignment](consignment.md), and [repairs](repairs.md), with an online estimate and payment
- [Repair parts](repair-parts.md) that repairs take from stock, with orders at suppliers, and [guides](repair-guides.md) for your staff that you can share with your customers
- [Trading card singles](singles.md) by condition and finish, with buy offers, lots, and scanning with a camera

### Customers and marketing

- [Customer accounts](customers.md#accounts) with a code by email instead of a password, saved addresses, and past orders
- [Wholesale](wholesale.md) prices, case quantities, tax exemption, and paying later for business accounts, which businesses can apply for
- [Rewards](rewards.md): points for orders online and in person, birthdays and friends, levels, and what customers get for their points
- [Marketing emails](marketing.md): campaigns, segments, abandoned carts, and other automatic emails
- [Text messages](texts.md) to customers who asked for them: marketing, news about their order or repair, and codes to sign in

### Moving in

- Imports of [Shopify's CSV exports](shopify.md)
- [Imports from a WooCommerce store](woocommerce.md)
- [Redirects](redirects.md) from your old store's addresses

### For developers

- The [storefront and admin APIs, and webhooks](api.md)
- The [JavaScript SDK and the Astro starter](storefronts.md), and [hosting](hosting.md) for static sites
- [Selling on a WordPress site](wordpress.md) with your own theme

### Running it

- [Several stores](stores.md) of one company in one installation
- Staff roles, [invitations by email](staff.md#inviting-someone), [alerts](staff.md#alerts) that each person chooses, and a [second step](staff.md#a-second-step-when-you-sign-in) when they sign in, which you can ask everyone for
- Modules that you switch on in the admin
- A [system monitor](monitor.md) for the server and the background work
- [Installing](install.md), backing up, restoring, and going back with one command each
- Updating without closing the store, from [the admin](updating.md#updating-from-the-admin), by hand, or [every night by itself](updating.md#automatic-updates). Updates from a beta are the exception, because they do close it for a few minutes.

## New, and you can help test it

These parts pass our own tests, but those tests talk to simulated versions of the services, not real accounts. So unless the list says otherwise, nobody has tried them for real yet. Give the ones you need a try with a test account before you count on them. You don't need to write code to help: [Help test Slate](help-test.md) says how to try one with a test account and tell us what happened.

- **Stripe.** We paid for one order on a real store with a real credit card, through Link, Stripe's one-click checkout. The payment went through, the emails arrived, and the money went back when we canceled the order. Declined cards, 3D Secure, and refunding part of an order have only been tried in Stripe's test mode, and so has typing in a card by hand. Nobody has tried paying by bank or Klarna yet. [Try a test key first](stripe.md#trying-it).
- **Subscriptions.** Slate has never charged a saved card at Stripe itself. [Try them with test payments first](subscriptions.md#trying-it).
- **Stripe Tax.** It has never worked out the tax on a real order. [Try a sandbox first](stripe-tax.md#trying-it).
- **PayPal.** It has never run against PayPal itself. [Try the sandbox first](paypal.md#trying-it).
- **Shipping labels.** Slate has never bought one from Shippo itself. [Try a test token first](shipping-labels.md#trying-it).
- **3D printing.** Orders have gone to a real [Bambuddy](bambuddy.md) server, but with a pretend printer. [Start with one small print](bambuddy.md#trying-it). [Printago](printago.md) has never had an order from Slate at all, so [try that one](printago.md#trying-it) before you count on it.
- **AI assistants.** We tried the [connection](assistants.md) with the standard software that assistants are built with, but not from Claude or ChatGPT themselves. Start with **Look things up**.
- **Text messages.** Slate has never sent one through Twilio itself. [Start with your own phone](texts.md#setting-it-up).
- **Social media.** Posts have never gone to a real Facebook, Instagram, Threads, or Bluesky account. [Start with one post](social-media.md) on each.
- **Square.** Start with a Square sandbox.
- **Sync** with Shopify, Lightspeed R-Series, and WooCommerce. Slate has read the whole catalog of one real Lightspeed account, but has never sent it a change. Shopify and WooCommerce have only been simulated. Start with a development store or a few products.
- **eBay.** Slate has never listed anything on eBay itself. [Try the sandbox first](ebay.md).
- **Etsy.** Slate has never listed anything on Etsy itself. Etsy has no test site, so [start with one product](etsy.md).
- **Images and videos in a bucket.** Tried with an S3-compatible server on the same machine, not with Amazon S3, Cloudflare R2, or a real CDN.
- **YouTube and Vimeo.** Links, their covers, and their players were tried without reaching the real sites.
- **Card catalogs and market prices.** Scryfall, TCGdex, JustTCG, and TCGplayer's file were tried with made-up answers. [Try a few cards first](singles.md).
- **Scanning cards.** Slate has never talked to TCGGraph itself, only to made-up answers, and the camera was tried with a video of invented cards. [Scan a few cards first](singles.md#scanning-cards) and check the printing of each.
- **Selling on TCGplayer.** Slate's file has never been uploaded to TCGplayer itself. [Start with a few cards](tcgplayer.md).
- **Tickets in wallets.** No ticket has been opened in Apple Wallet or Google Wallet itself. [Try one on your own phone first](wallet-tickets.md). The codes, and scanning them, don't depend on it.
- **Ticket scanning.** We tried it in a desktop browser with a pretend camera, not with real phones at a real door. [Run through it once](events.md#check-people-in) before your event.
- **Product feeds.** They follow what Google, Meta, Pinterest, and OpenAI ask for, but none of the four has read one yet. [Check the first import](google-shopping.md) before you count on it.
- **WooCommerce imports.** The importer has only read a simulated store. It may not be able to copy the files of downloadable products.
- **WordPress.** The plugin hasn't been tried with popular themes, page builders, caching plugins, or SEO plugins, or on a live site. That includes the new pages for posts, events, and guides.
- **Shopify imports.** The test files follow Shopify's documented format, but didn't come from a real store.
- **A real server.** We've installed betas on two servers of our own and updated them, but behind a tunnel that handles HTTPS. Slate getting its own HTTPS certificate, a nightly update from cron, and going back on a real server still need someone to try them. No live store has run on the [setup we recommend](self-hosting.md) yet.

Slate is built on Laravel Go, which is in beta and still changes between versions.

## Not there yet

- Showing prices with tax to some shoppers and without tax to others, checking VAT numbers, and VAT invoices
- Filing sales tax
- Invoices as a PDF, and orders that are paid in parts
- Live delivery rates from carriers at checkout, and labels for parcels that need a customs form
- Paying consignment owners by bank transfer
- Gift cards
- Bundles that shoppers put together themselves
- Discounts without a code, or for customers you choose
- Marketplaces other than eBay and Etsy, such as Amazon, and point of sale systems other than Square and Lightspeed R-Series
- Adding Slate's own orders to synced systems. Their orders are copied into Slate, not the other way around.
- Videos in social media posts, and networks other than Facebook, Instagram, Threads, and Bluesky
- Admin screens added by modules
- More than one currency
- Editing or deleting customers in the admin, and changing many products at once
- A point of sale of Slate's own. At the counter, Slate works with Square and Lightspeed R-Series.
- Running on [several servers](availability.md#why-not-several-servers), with a managed database or on Kubernetes

To ask for something or report a problem, [open an issue on GitHub](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/issues).
