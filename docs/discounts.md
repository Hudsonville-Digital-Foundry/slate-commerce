# Discount codes

Create codes under **Discounts**. A shopper types one at the checkout, or in the cart if your storefront has a field for it. Capital letters don't matter.

| Field | What it does |
| :-- | :-- |
| Codes | What shoppers type. A discount can have several codes, such as one for each newsletter, with a comma between them. |
| Name | What orders call the discount. Without one, it's the first code. |
| Gives | A percentage off, an amount off, or free delivery |
| What it's for | The products, tags, or collections it's good for. Leave it empty for everything in your shop. |
| Highest price of an item | Leaves out items that cost more than this |
| Most it takes off | Stops a percentage from getting out of hand on a big order |
| Smallest order | The code only works when the items add up to at least this |
| How many times it can be used | All codes of the discount together. Leave it empty for no limit. |
| Starts, Ends | In your own time zone. Leave them empty to use the code right away, or without an end. |
| On | Turn it off to stop a discount without deleting it |

## How a code is counted

- An order takes one code. Codes don't stack.
- A percentage or an amount comes off the items, not the delivery price. Tax is worked out on what is left.
- [Delivery rates](checkout.md#delivery) with a smallest order look at the total after the discount. A code can take an order below free delivery.
- A use counts when the shopper goes on to the payment. It is given back if they don't pay, or when the order is canceled.
- With several codes, the list shows how often each was used.
- Orders keep the code and the name, also after you change or delete the discount.

When a code doesn't work, the shopper sees why, such as that the order is too small.

## Codes for some of your products

Say you want 10% off your trading cards, but not off that 400 dollar sealed case. Choose the tag or collection under **What it's for**, and set **Highest price of an item** to 50 dollars. The case stays at full price, and everything else in the collection gets the discount.

- You can mix products, tags, and collections. An item only has to fit one of them.
- **Highest price of an item** looks at the price of one item. Four packs at 5 dollars each still count as 5 dollars.
- An amount off never comes to more than the items it's good for.
- **Smallest order** looks at the whole cart, not only at those items.
- When you add a product to the tag or collection later, the code works for it too.

If nothing in the cart fits, the shopper reads that the code doesn't work for what they have.

## Codes for one customer

Customers can trade their [reward points](rewards.md#rewards-for-some-of-your-products) for a coupon that only works for them. You won't find those in this list. They're on the customer's page under **Rewards**.

## What codes can't do yet

You can't make a code for some of your customers yourself yet, or a discount that needs no code. For a sale on a product, set its [price before a sale](products.md#variants) instead.
