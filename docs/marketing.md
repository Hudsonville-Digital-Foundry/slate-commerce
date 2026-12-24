# Marketing emails

**Marketing** in the admin sends emails that bring customers back, and keeps track of who agreed to them. So far, it writes to shoppers who left a cart behind. Owners and managers can use it.

## Before you start

1. [Set up sending](emails.md#sending-them). Until then, Slate only writes emails to its log.
2. Under **Marketing**, fill in your store's **Postal address**. Every marketing email shows it, because the law asks for that in the US and many other countries. Nothing can be switched on without it.
3. Turn on **Ask at checkout** to let shoppers agree to marketing emails. The box is never ticked for them, and you choose what it says.

## Abandoned carts

When a shopper fills in their email address at checkout and leaves without paying, Slate can remind them of what is in their cart. Open **Abandoned carts**, look at the emails with **Preview** or **Send me a test**, and choose **Switch on**.

It starts with two emails: one hour and one day after the shopper last changed their cart. You can edit them, delete them, and have up to ten. The button takes the shopper back to their own checkout, on any device. If you choose a [discount code](discounts.md), Slate adds it to their cart then, unless the cart already has one. Everyone gets the same code, so set a limit or an end date.

### Who gets them

| Setting | |
| :-- | :-- |
| Agreed to marketing emails | People who ticked the box at checkout, or agreed before. This is the setting to begin with. |
| Didn't unsubscribe | Everyone who left their address. Many countries, such as those in the EU, don't allow this. |

> [!NOTE]
> Slate doesn't know the law where you sell. Check the rules before you write to people who didn't agree.

Slate leaves people alone when:

- they ordered since, also with another cart
- something in the cart is sold out or not for sale anymore
- they got the same email in the last seven days
- the email is more than a day late, such as after your server was off
- they left before you switched it on

Shoppers who have a newer cart only hear about that one.

### What came of it

The numbers cover the last 30 days. **Orders after a click** counts paid orders from carts whose shopper came back through an email. Programs that check emails for viruses follow links too, so clicks can be a little too high. Slate doesn't track who opens an email.

**Latest** lists each email. **Skipped** means it wasn't needed anymore, and says why. When an email can't be sent, Slate tries five more times over about nine hours.

## Unsubscribing

Every marketing email has a link to unsubscribe, and the button for it that Gmail and other mail apps show works too. Nobody who unsubscribed gets another marketing email, even if a later import says that they want them. They still get [emails about their orders](emails.md).

You can also unsubscribe a customer on [their page](customers.md), or subscribe one who asks for it. Slate keeps when and where each person agreed or stopped, and what the box at checkout said.

Someone who ticks the box at checkout is added once they have paid, because anyone can type anyone's address.

## A storefront of your own

Slate's checkout does all of this for every storefront. If yours asks for an email address earlier, tell Slate with `PUT /carts/{token}/contact` in the [storefront API](storefront-api.md).
