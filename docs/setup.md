# Setting up your store

You have [installed Slate](install.md) and can sign in at `/admin`. This page goes through what a new store needs before the first customer can order. **Home** in the admin keeps a list of the main steps and ticks them off.

## 1. Add your products

Add them one at a time under **Products**, or bring them from [the system you use now](moving.md). Shoppers only see products whose status is **Active**.

If you keep stock in more than one place, name your [locations](inventory.md#locations) first, under **Settings**.

## 2. Set delivery and tax

Under **Settings**, add at least one [delivery rate](checkout.md#delivery) for every country you sell to. A shopper without a rate for their address can't order.

Then add the [tax rates](checkout.md#tax) that apply to you, or switch on [Stripe Tax](stripe-tax.md) to have the tax worked out for every address. It is added on top of your prices.

## 3. Take payments

Open **Modules** and switch on [Stripe](stripe.md), [PayPal](paypal.md) or both. Start with a test key or the sandbox, and go live as the last step.

On a test installation, the module **Test payments** lets you go through the checkout without an account anywhere. It can't be switched on in production.

## 4. Send email

A new store only writes its emails to the log. [Set up sending](emails.md#sending-them), or customers won't get a receipt.

## 5. Publish your shop

Slate has no shop of its own until you give it one. Deploy a [storefront](storefronts.md) under **Site**, or connect [your WordPress site](wordpress.md). Until then, visitors see a placeholder.

## 6. Let others in

Give everyone who works in the store [an account of their own](staff.md), with the role that fits.

## 7. Try it

Place an order the way a customer would:

1. Put something in the cart and check out with a real address. Compare the delivery price and the tax with what you expect.
2. Pay, and check that the order shows as **Paid** under **Orders** and that the email arrives.
3. Send it with a tracking number, then refund it and put the item back in stock.
4. Check that the stock is what it was.

## 8. Before you open

- [Backups](updating.md#backups) run every night, and a copy goes to another place.
- Stripe or PayPal is live. **Home** warns you while it isn't.
- [Redirects](redirects.md) are in place if you had a store before.
- You have read [what's ready](status.md). Slate isn't ready for live stores yet.

## Finding your way in the admin

| Page | What you do there | More |
| :-- | :-- | :-- |
| Home | See sales, orders to send, low stock and what needs attention | |
| Orders | Send, refund and cancel | [Orders](orders.md) |
| Products, Collections | Describe what you sell | [Products and collections](products.md) |
| Inventory | Count stock | [Stock and locations](inventory.md) |
| Customers | Look someone up | [Customers](customers.md) |
| Discounts | Make codes | [Discount codes](discounts.md) |
| Wholesale | Add businesses and their prices | [Wholesale](wholesale.md) |
| Settings | Delivery, tax and locations | [Checkout, delivery and tax](checkout.md) |
| Import | Bring a store in | [Planning your move](moving.md) |
| Sync | Keep other systems in step | [Setting up sync](sync.md) |
| Redirects | Keep old links working | [Redirects](redirects.md) |
| Modules | Switch on payments, tax and channels | [Stripe](stripe.md), [Stripe Tax](stripe-tax.md), [PayPal](paypal.md), [Square](square.md), [Google Shopping](google-shopping.md) |
| Site | Deploy your shop | [Hosting your storefront](hosting.md) |
| API and webhooks | Connect other software | [APIs](api.md) |
| Staff | Add people and choose their role | [Staff and roles](staff.md) |

You only see the pages that your role allows.
