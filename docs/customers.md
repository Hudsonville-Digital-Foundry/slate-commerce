# Customers

**Customers** lists everyone who ordered online or [signed in](#accounts) to your shop, everyone you [imported](moving.md), and buyers from [systems you sync with](sync.md) whose email address or phone number is known. Search by name, email address, phone number, or customer number.

Open a customer to see their orders, their addresses, their [store credit](store-credit.md), their [reviews](reviews.md), when they last signed in, whether they agreed to marketing emails, and a note that only staff can read.

## How customers are made

Slate knows a customer by their email address. The first order with an address Slate doesn't know adds a customer, and later orders with the same address are listed with it. Someone who signs in before they order is added too, and so are people that you add at the counter for a [trade-in](trade-ins.md), [consignment](consignment.md), or a [repair](repairs.md). Capital letters make no difference.

A sale that sync copies without an email address, such as one from a counter, adds a customer when it has a phone number. Slate then knows them by that number. If the sale has no name either, they show up as something like "Customer #1042", so you can still tell them apart. Everyone has a customer number, and it's at the top of their page. Sales from Square don't add a customer.

## Accounts

Customers sign in with a code that Slate emails them, so there are no passwords to forget or to leak. There is nothing to register for: someone who ordered as a guest signs in with the same email address and finds their earlier orders.

In their account they can:

- See their orders, and track each parcel
- See how their [repairs](repairs.md) are going, answer an estimate, and pay
- See their [store credit](store-credit.md), and where it came from or went
- See their points and level, use their points, and enter their birthday or the code of a friend, if you give [rewards](rewards.md)
- Skip, pause, or cancel their [subscriptions](subscriptions.md)
- Find their tickets for your [events](events.md)
- Look back at their [trade-ins](trade-ins.md)
- See what you're selling for them on [consignment](consignment.md), and what you owe them
- Save addresses, which the checkout then fills in
- Change their name and phone number, and choose whether they want marketing emails
- Ask for marketing [text messages](texts.md), or stop them, if you send any
- Add their mobile number, to get the codes they sign in with by text
- Read and delete their [reviews](reviews.md)

Nobody has to sign in to order. Each order has a page of its own, which the emails link to, where the customer sees what they bought and follows the delivery.

> [!IMPORTANT]
> Codes go out by email, so nobody can sign in until your store [sends emails](emails.md#sending-them).

If you've connected a [text service](texts.md), customers can choose to get their code by text. They sign in by email once, add their number, and confirm it with a code. After that, they can ask for either. When a text can't be sent, the code goes to their email.

A code works for 15 minutes and can be tried five times. Someone stays signed in on their device until they sign out, or for 90 days after their last visit.

A list only shows up for customers who have something in it, so someone who's never brought in a repair won't see an empty heading about repairs. Notes that you write for staff never show there.

Slate goes by the email address. A repair or trade-in that you wrote down under another address, or with only a phone number, won't be in their account. So ask for their email at the counter, and check that it's the one they order with.

### Where customers find their account

Slate has an account page of its own at `/my-account`, such as `https://shop.example.com/my-account`. It works for every store, whatever your site is made with. Put a link to it in your site's header, and in the emails you write yourself. Each order's page links to it too.

The [Astro starter](../templates/astro) and the [WordPress plugin](wordpress.md) also have an account page that's part of your site. Link to that one if you use either.

> [!NOTE]
> If your site has its own address, separate from Slate's, signing in at `/my-account` doesn't sign someone in to your site's cart. They can see everything, but to use their store credit or saved addresses at checkout, they have to sign in on your site. The starter and the plugin can do that. For a site you built yourself, see [Accounts](storefront-api.md#accounts).

## Marketing emails

A customer's page says whether they agreed to [marketing emails](marketing.md). They can agree at checkout, if you turn that on, and change their mind in [their account](#accounts). Slate also keeps it when you import customers from Shopify or a CSV file. With [several stores](stores.md#marketing), they agree to each one separately, and an import counts for the store you're working on. Use the button there only for customers who ask you to add or remove them.

## Good to know

- Owners and managers see this page, and so does anyone whose [role](staff.md) lets them see customers. Fulfillment staff see the address on an order.
- You can change the note. Customers change their own name and addresses in their account. The admin can't change them, nobody can change an email address, and customers can't be deleted.
