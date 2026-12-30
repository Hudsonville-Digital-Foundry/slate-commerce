# Setting up your store

You have [installed Slate](install.md) and made your account. This page goes through what a new store needs before the first customer can order.

You don't have to keep this page open. Slate walks you through the same steps after you make your account, and you can skip any of them. **Home** keeps the list at the top until everything is done. Slate ticks off what it can see for itself. For the rest, open the step and tell Slate that it's taken care of, or that your shop doesn't need it. If you change your mind, choose **Put back** on Home.

The setup starts by asking what kind of shop you run, so it can switch on the pages you need.

## 1. Add your products

Add them one at a time under **Products**, or bring them from [the system you use now](moving.md). Shoppers only see products whose status is **Active**.

If you keep stock in more than one place, name your [locations](inventory.md#locations) first, under **Settings**.

## 2. Set delivery and tax

Under **Settings**, add at least one [delivery rate](checkout.md#delivery) for every country you sell to. A shopper without a rate for their address can't order.

Then add the [tax rates](checkout.md#tax) that apply to you, or switch on [Stripe Tax](stripe-tax.md) to have the tax worked out for every address. It is added on top of your prices, unless you choose that [your prices include it](checkout.md#prices-that-include-tax).

## 3. Take payments

Open **Modules** and, on the **Core** tab, switch on [Stripe](stripe.md), [PayPal](paypal.md), or both. Start with a test key or the sandbox, and go live as the last step.

On a test installation, the module **Test payments** lets you go through the checkout without an account anywhere. It can't be switched on in production.

### While you're in Modules

The other tabs sort the rest by the kind of shop you run: **Game stores**, **Secondhand**, **Repair shops**, **3D printing**, and **Wholesale**. Open yours and pick what you need, or choose **Switch all of these on**. If something needs a key or an address first, Slate tells you and leaves it off.

Some modules are in more than one tab, because a game store and a secondhand shop both take trade-ins. It's one switch, wherever you find it. Every module is on or off for the whole installation, so if you run [several stores](stores.md), they share the choice.

What's off stays out of your menu. Switching something off doesn't delete anything, so it's all still there if you change your mind.

## 4. Send email

A new store only writes its emails to the log. Open **Settings**, then **Email**, choose SendGrid, Resend, or your own mail server, and [send yourself a test](emails.md#sending-them). Until you do, customers don't get a receipt and can't sign in.

## 5. Publish your shop

Slate has no shop of its own until you give it one. Deploy a [storefront](storefronts.md) under **Website**, then **Site files**, or connect [your WordPress site](wordpress.md). Until then, visitors see a placeholder.

## 6. Let others in

Give everyone who works in the store [an account of their own](staff.md), with the role that fits.

## 7. Try it

Place an order the way a customer would:

1. Put something in the cart and check out with a real address. Compare the delivery price and the tax with what you expect.
2. Pay, and check that the order shows as **Paid** under **Orders** and that the email arrives.
3. Send it with a tracking number, then refund it and put the item back in stock.
4. Check that the stock is what it was.

## 8. Before you open

- [Backups](backups.md) run by themselves and a copy goes to another place. You choose both under **System**, then **Backups**. You have also restored one.
- An outside service checks that the store answers. See [Staying available](availability.md#know-when-it-happens).
- You have gone through [Keeping your store secure](security.md).
- Stripe or PayPal is live. **Home** warns you while it isn't.
- [Redirects](redirects.md) are in place if you had a store before.
- You have read [what's ready](status.md), and tried the parts you need that are still new.

## Finding your way in the admin

| Page | What you do there | More |
| :-- | :-- | :-- |
| Home | See sales, orders to send, low stock, and what needs attention | |
| Orders | Send, refund, and cancel | [Orders](orders.md) |
| Products, Collections | Describe what you sell | [Products and collections](products.md) |
| Singles | Sell trading cards one by one, with the module on | [Trading card singles](singles.md) |
| Singles, then TCGplayer | Sell your singles on TCGplayer with files, with the module on | [Selling on TCGplayer](tcgplayer.md) |
| Inventory | Count stock | [Stock and locations](inventory.md) |
| Customers | Look someone up | [Customers](customers.md) |
| Discounts | Make codes | [Discount codes](discounts.md) |
| Marketing | Send campaigns and plan social posts | [Marketing emails](marketing.md), [Social media](social-media.md) |
| Wholesale | Add businesses and their prices, with the module on | [Wholesale](wholesale.md) |
| Reviews | Publish and answer what customers wrote | [Product reviews](reviews.md) |
| Settings | Delivery, tax, locations, and boxes | [Checkout, delivery, and tax](checkout.md), [Shipping labels](shipping-labels.md) |
| Import | Bring a store in | [Planning your move](moving.md) |
| Sync | Keep other systems in step | [Setting up sync](sync.md) |
| Redirects | Keep old links working | [Redirects](redirects.md) |
| Modules | Switch on payments, tax, postage, and what your kind of shop needs | [Stripe](stripe.md), [Stripe Tax](stripe-tax.md), [PayPal](paypal.md), [Shippo](shipping-labels.md), [Bambuddy](bambuddy.md), [Printago](printago.md), [Square](square.md), [Google Shopping](google-shopping.md) |
| Image storage | Keep images and videos in a storage bucket | [Product images, videos, and CDNs](images.md#using-a-bucket-and-a-cdn) |
| Site | Deploy your shop | [Hosting your storefront](hosting.md) |
| API and webhooks | Connect other software | [APIs](api.md) |
| Staff | Add people and choose their role | [Staff and roles](staff.md) |
| System monitor | See how busy the server is | [Watching your server](monitor.md) |
| Updates | Install new versions of Slate | [Updating from the admin](updating.md#updating-from-the-admin) |

You only see the pages that your role allows.
