# Orders

**Orders** lists what was sold online, [with Square](square.md) and in [the systems you sync with](sync-rules.md#orders), and what you imported. Each order says where it came from. Filter by payment, delivery or channel, or search by order number or the customer's full email address.

## Payment

| Status | Meaning |
| :-- | :-- |
| Payment pending | The shopper is paying. The stock is held for 35 minutes, and then the order is canceled. |
| Paid | The payment provider confirmed the payment. The order is ready to send. |
| Partly refunded, Refunded | Some or all of the money went back. |
| Canceled | It wasn't paid, and its stock is for sale again. |

Slate always asks the payment provider whether an order was paid. Neither the shopper's browser nor a webhook can say so by itself.

## Sending an order

Open the order and choose **Send items**. Lower the quantities to send part of it, and send the rest later. Add the carrier, tracking number and tracking link if you have them.

The customer gets an email, and the page where they follow the order shows the tracking.

Items that are only a [download](products.md#selling-downloads) are marked as sent when the order is paid. The order shows the weight of what is left to send, if your variants have weights.

## Refunding

Choose **Refund**, enter an amount up to what is left, and say how many of each item to put back in stock. The money goes back the way it was paid.

If the payment provider doesn't answer, the refund shows as still sending. Slate finishes it by itself and never sends it twice.

Orders that came from another system, such as Square or one you sync with, are sent and refunded there.

## Canceling

An order can be canceled until it is paid. After that, refund it.

## Orders that need a look

**Home** says when an order needs someone, for example when a payment came in after the order was canceled. Open the order to read what happened, deal with it, then choose **I have dealt with this**.

## Notes

Write a **Note for staff** on an order to tell your colleagues something. Customers don't see it.

## Emails

Customers get an email when an order is paid, sent or refunded. See [Emails to customers](emails.md) to set up sending.
