# Orders

**Orders** lists what was sold online, [with Square](square.md), and in [the systems you sync with](sync-rules.md#orders), and what you imported. Each order says where it came from. Filter by status, payment, delivery, or where it came from, or search by order number, PO number, or the customer's full email address.

## Status

| Status | Meaning |
| :-- | :-- |
| Waiting for payment | The shopper is paying. The stock is held for 35 minutes, and then the order is canceled. |
| Open | It was paid and something still has to be sent, or it was sent and [has to be paid later](wholesale.md#paying-later). |
| Completed | It was paid, and everything was sent or refunded. |
| Canceled | Nothing was sent, and its stock is for sale again. |

Next to it, each order says what became of the payment (**Paid**, **Partly refunded**, **Refunded**, **Not charged**, **Not paid in time**, **Overdue**) and of the delivery.

Slate always asks the payment provider whether an order was paid. Neither the shopper's browser nor a webhook can say so by itself.

## Entering an order

When someone calls or emails you their order, choose **Enter an order**. See [Entering an order yourself](wholesale.md#entering-an-order-yourself).

## Sending an order

Open the order and choose **Send items**. Lower the quantities to send part of it, and send the rest later. Add the carrier, its service, the tracking number, and the tracking link if you have them.

The customer gets an email, and the page where they follow the order shows the tracking.

Items that are only a [download](products.md#selling-downloads) are marked as sent when the order is paid. The order shows the weight of what is left to send, if your variants have weights.

To buy the postage in Slate too, see [Shipping labels](shipping-labels.md). If you 3D print what you sell, Slate can [send orders to your printers](bambuddy.md), also [through Printago](printago.md).

## Refunding

Choose **Refund**, enter an amount up to what is left, and say how many of each item to put back in stock. The money goes back the way it was paid. An order that was partly paid with [store credit](store-credit.md#refunds) gets that back as store credit. You can also give all of it as store credit, if the customer agrees.

If you marked the order as paid with a check, a transfer, or cash, return the money yourself. Slate only writes it down.

If the payment provider doesn't answer, the refund shows as still sending. Slate finishes it by itself and never sends it twice.

Orders that came from another system, such as Square or one you sync with, are sent and refunded there. The refund shows up in Slate too.

## Canceling

Choose **Cancel order** while nothing has been sent. The items go back on sale. If the order was paid, the customer gets the rest of their money back, the way they paid it.

Once a part was sent, refund what the customer doesn't get instead.

## Requests on an item

A storefront can let shoppers add something to an item, such as a name to engrave. The order shows it under the item, and so do the emails.

## Orders that need a look

**Home** says when an order needs someone, for example when a payment came in after the order was canceled. Open the order to read what happened, deal with it, then choose **I have dealt with this**.

## Notes

Write a **Note for staff** on an order to tell your colleagues something. Customers don't see it.

## Emails

Customers get an email when an order is paid, sent, or refunded, and when they still have to pay for it. See [Emails](emails.md) to set up sending.
