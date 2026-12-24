# Discount codes

Create codes under **Discounts**. A shopper types one at the checkout, or in the cart if your storefront has a field for it. Capital letters don't matter.

| Field | What it does |
| :-- | :-- |
| Codes | What shoppers type. A discount can have several codes, such as one for each newsletter, with a comma between them. |
| Name | What orders call the discount. Without one, it's the first code. |
| Gives | A percentage off, an amount off, or free delivery |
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

## What codes can't do yet

A code applies to everything in the cart. Codes for some products or some customers, and discounts without a code, aren't there yet. For a sale on a product, set its [price before a sale](products.md#variants) instead.
