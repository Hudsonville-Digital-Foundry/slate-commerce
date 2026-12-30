# Marketing emails

**Marketing** in the admin sends emails that bring customers back, and keeps track of who agreed to them. You can write [campaigns](#campaigns) to many people at once, and let Slate write [by itself](#automatic-emails), such as to shoppers who left a cart behind. Owners and managers can use it.

To plan posts on Facebook, Instagram, Threads, and Bluesky, see [Social media](social-media.md).

With [several stores](stores.md#marketing), each has its own subscribers, campaigns, and automatic emails. Choose the store in the menu first.

## Before you start

1. [Set up sending](emails.md#sending-them). Until then, Slate only writes emails to its log.
2. Under **Marketing**, then **Settings**, fill in your store's **Postal address**. Every marketing email shows it, because the law asks for that in the US and many other countries. You can leave it empty for now and still save the other settings, but campaigns, automatic emails, and the signup form need it.
3. Turn on **Ask at checkout** to let shoppers agree to marketing emails. The box is never ticked for them, and you choose what it says.

4. [Tell Slate about bounces and complaints](#bounces-and-complaints), so that it stops writing to addresses that don't work.

## Signups on your storefront

Turn on **Take signups on your storefront** and choose what the form says. Slate's [Astro starter](storefront-api.md) then shows the form at the bottom of every page, once you build the site again. Slate emails everyone who fills it in a link to confirm their address, and only adds them after that. The link works for seven days.

For a storefront of your own, see [below](#a-storefront-of-your-own).

## Campaigns

A campaign is an email that you write once and send to many subscribers. Choose **New campaign**, and pick a template to start from: new arrivals, a sale, a newsletter, an event, and a few more. They have your logo, colors, and products in them before you've done anything. You can also start empty, or copy a campaign you sent before.

Templates leave some words to you, such as `[Your first story]`. Slate won't send the campaign while one of those is still in there, so nobody gets an email that says "[Your first story]".

Telling people about a blog post, an event, or a guide? Open it and choose [**Draft an email**](website.md#tell-people-about-it), and Slate starts the campaign for you.

- **Who gets it** is all subscribers, or a [segment](#segments). Slate looks at who is in it when the campaign goes out, not when you schedule it.
- `{first_name|there}` becomes someone's first name, or the word after the line when Slate doesn't know it.
- A product shows its image, name, and price as they are when the email is sent. Products that aren't for sale anymore are left out. If your storefront has its product pages elsewhere, change **Product page address** under **Website**, then **Settings**.
- **Send me a test** sends it to you alone.

### Design your email

What you see on the page is the email itself. Select any part of it to change its words, size, or color.

1. Drag a part from the list into your email. A line shows where it'll land. If you'd rather not drag, select the part, and it goes at the end.
2. To move something, drag it to its new place, or use the arrows next to it. The buttons there also copy and remove it.
3. Choose **See it on a phone**, because that's where a lot of people will read it.
4. Changed your mind? **Undo** goes back one step at a time.

It works on your phone too. The parts are under **Add** there, and you move things with the arrows or the handle with the dots.

| Part | Good to know |
| :-- | :-- |
| Heading, Text | Text can have bold, links, and lists. |
| Image | Give it a description for people who can't see it. It can lead somewhere when someone selects it. |
| Button | Leads to any page you like, such as a collection on your site. |
| Products | Pick them yourself, or let Slate take your newest or best sellers at the moment the email goes out. |
| Discount code | Shows one of your [discounts](discounts.md). Slate checks that the code will work when the email goes out. |
| Two columns | Holds other parts, side by side. Drag them in, or select the columns and add them from there. On a phone, they go below each other. |
| Line, Space | For some room to breathe. |

Most parts can have a background: a soft one, one of your store's colors, or a color of your own. Slate picks a text color that stays readable on it. The logo, colors, and fonts come from **Website**, then **Branding** and **Emails**, so change them there and every email follows.

With the keyboard, Tab goes from part to part, Alt with the up or down arrow moves one, and Delete removes it.

### Send it

**Send or schedule** sends it now or at a time you choose. Until then, **Change it** makes it a draft again. While it is being sent, **Stop** keeps the rest from going out.

Slate sends one email after another, and automatic ones go first. When your mail provider asks it to slow down, or you reach your plan's limit for the day, Slate waits and goes on later. Emails that are still waiting after three days are skipped. Large campaigns use up the same limit as emails about orders, so check your plan first.

If your server was off for more than a day when a campaign had to go out, it becomes a draft again and says so.

## Segments

A segment is a group of subscribers, such as people who ordered at least twice. Everyone for whom all conditions are true is in it:

| Condition | |
| :-- | :-- |
| Orders, Total spent | At least or at most. Only paid orders count, after refunds. |
| Last ordered | In the last number of days, or longer ago. People who never ordered are in neither. |
| Became a customer | In the last number of days, or longer ago |
| Bought | Has or hasn't bought a product |
| Country | Of any address they have |
| Tag | Has or doesn't have it |

You can't delete a segment while a draft or scheduled campaign is for it.

## Automatic emails

Slate sends these by itself when something happens. Each is off until you open it under **Marketing** and choose **Switch on**. Look at the emails first with **Preview** or **Send me a test**.

| | Who gets it | When |
| :-- | :-- | :-- |
| [Abandoned carts](#abandoned-carts) | Shoppers who didn't pay | One hour and one day after they left |
| Welcome | People who sign up for your emails, once | Right away |
| After a purchase | People who ordered on your storefront | 10 days after they paid |
| Review requests | People whose order was sent | 14 days after the last parcel left |
| Win back | Customers who stopped ordering | 60 days after their last order |
| Birthdays | Customers whose birthday you know | 9 in the morning on their birthday |
| [Back in stock](#back-in-stock) | Shoppers who asked | As soon as the product is back |
| [New copies](#new-copies) | Shoppers who asked | As soon as a copy they'd like comes in |

You can edit the emails, delete them, change when they go out, and have up to ten of each. Back in stock and new copies have one.

- `{first_name|there}` becomes someone's first name, or the word after the line when Slate doesn't know it.
- **Show popular products** adds up to three products that sold best in the last three months, are in stock, and that the person hasn't bought.
- A [discount code](discounts.md) is shown as long as it works. Everyone gets the same code, so set a limit or an end date.

They go to people who agreed to marketing emails. For all but the welcome, back in stock, and new copies, you can [change that](#who-gets-them).

Review requests list the products that someone hasn't reviewed yet, and lead to the page of their order, where they can [write one](reviews.md) without signing in. Nobody is asked about an order that was canceled or refunded.

Win back counts every order that Slate knows of, also those at your counter or from [another system](sync.md). When you switch it on, it doesn't write to everyone who left long ago. For them, make a [segment](#segments) by when they last ordered, and write a campaign.

Birthdays come from [rewards](rewards.md#extra-points): customers enter theirs in their account, or you do it for them. Telling you their birthday for points doesn't mean they've agreed to marketing emails.

For texts, see [Text messages](texts.md).

### Back in stock

While this is on, the product pages of the [Astro starter](storefront-api.md) offer to email shoppers when a choice that is sold out is back. Build the site again after you switch it on or off. The admin lists what most people wait for, which helps to decide what to order.

Shoppers get one email for each time that they ask, also when they never agreed to other marketing emails. Asking doesn't sign them up for those. `{product}` becomes the name of the product. If it sells out again before the email is sent, they stay on the list. Slate forgets requests after a year.

### New copies

This one is for [cards](singles.md) and other things that are [one of a kind](products.md#things-that-are-one-of-a-kind), where the next copy is never quite the same as the last. While it's on, their pages in the Astro starter ask shoppers what they're after: any copy, a condition, or a grade such as PSA 9 or better. Build the site again after you switch it on or off.

When you put a copy like that in stock, they get one email with a link to it. After that they're off the list, and they can ask again. If the copy sells before the email goes out, they keep waiting. As with back in stock, asking doesn't sign them up for other emails, and Slate forgets requests after a year.

`{product}` becomes the name with the state of the copy, such as Lightning Bolt, PSA 9. The admin lists the copies that most people wait for, which is good to know when someone walks in with a binder.

## Abandoned carts

When a shopper is [signed in](customers.md#accounts) or fills in their email address at checkout, and leaves without paying, Slate can remind them of what is in their cart.

It starts with two emails: one hour and one day after the shopper last changed their cart. You can edit them, delete them, and have up to ten. The button takes the shopper back to their own checkout, on any device. If you choose a [discount code](discounts.md), Slate adds it to their cart then, unless the cart already has one. Everyone gets the same code, so set a limit or an end date.

### Who gets them

| Setting | |
| :-- | :-- |
| Agreed to marketing emails | People who ticked the box at checkout, or agreed before. This is the setting to begin with. |
| Didn't unsubscribe | Everyone who left their address or is signed in. Many countries, such as those in the EU, don't allow this. |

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

The numbers cover the last 30 days, and for a campaign everything since it went out. **Orders after a click** counts paid orders from carts whose shopper came back through an email. For campaigns and the other automatic emails, it counts orders with the same email address in the five days after a click. An order counts for one email, the last one that was clicked. Programs that check emails for viruses follow links too, so clicks can be a little too high. Slate doesn't track who opens an email.

**Latest** lists each email. **Skipped** means it wasn't needed anymore, and says why. When an email can't be sent, Slate tries five more times over about nine hours.

## Unsubscribing

Every marketing email has a link to unsubscribe, and the button for it that Gmail and other mail apps show works too. Nobody who unsubscribed gets another marketing email, even if a later import says that they want them. They still get [emails about their orders](emails.md).

You can also unsubscribe a customer on [their page](customers.md), or subscribe one who asks for it. Slate keeps when and where each person agreed or stopped, and what the box at checkout said.

Someone who ticks the box at checkout is added once they have paid, because anyone can type anyone's address.

## Bounces and complaints

Mail providers stop delivering for stores that keep writing to addresses that don't exist, or to people who mark their emails as spam. With SendGrid or Resend, Slate can stop by itself. Only owners can set this up, unless you give [a role of your own](staff.md#making-your-own-roles) the permission **Set up email**.

With [SendGrid](emails.md#sendgrid):

1. In SendGrid, open **Settings**, **Mail Settings**, **Event Webhooks**, and add one with the address that Slate shows under **Settings**, then **Email**. Choose the events **Dropped**, **Bounced**, and **Spam Reports**.
2. Turn on **Signed Event Webhook** and save. SendGrid only makes the key then, so open the webhook again to see it.
3. Copy the verification key to **Bounces and complaints** in Slate.

With [Resend](emails.md#resend):

1. In Resend, add a webhook with the address that Slate shows under **Settings**, then **Email**, for the events `email.bounced`, `email.complained`, and `email.suppressed`.
2. Copy its signing secret to **Bounces and complaints** in Slate.

Any other [mail server](emails.md#smtp) can't tell Slate. It usually sends a note about a bounce to the address that your emails come from, so look at that inbox now and then, and unsubscribe those customers on [their page](customers.md).

An address that bounced for good gets no more marketing emails, and neither does someone who complained. If a customer tells you that their address works again, choose **Subscribe** on [their page](customers.md). Only the customer can take back a complaint, by choosing marketing emails in [their account](customers.md#accounts).

Slate itself never holds back an email about an order, a repair, or a sign-in code because of any of this, and the same goes for emails to staff. SendGrid and Resend do, though. After a complaint or a bounce for good, they stop *every* email to that address from your account, including receipts and codes. If a customer says they get nothing from you, look for their address under **Suppressions** in SendGrid or Resend and remove it there. If the address didn't work, fix that first, or it lands right back on the list.

### Keeping receipts apart from marketing

If you send a lot of marketing, you can give it an account of its own at SendGrid or Resend. Then someone who marks a campaign as spam still gets their receipts, because only the account that got the complaint stops writing to them. It's optional, and everything works with one account too.

1. In SendGrid, make a [subuser](https://www.twilio.com/docs/sendgrid/ui/account-and-settings/subusers), which needs one of their larger plans, or a second account. In Resend, make a second [team](https://resend.com/docs/dashboard/settings/team). Each has its own list of addresses it won't write to.
2. Confirm a domain there that your first account doesn't use, such as `news.example.com`. Resend allows a domain in one account only.
3. Make an API key there. In Slate, open **Settings**, then **Email**, choose the service under **A second account for marketing**, and paste the key. The two accounts don't have to be at the same service, and the first one can be a mail server.
4. Under **Marketing**, then **Settings**, fill in **Marketing comes from** with an address at the new domain, such as `hello@news.example.com`. With [several stores](stores.md), do this for each one. A store without it keeps sending marketing through your first account.
5. Add the webhook in the second account too. Then enter both secrets under **Settings**, then **Email**, in **Bounces and complaints**, with a space between them.
6. Open a campaign and choose **Send me a test**.

Campaigns, automatic emails, stock alerts, and sign-up confirmations then come from the new address. Receipts, repair updates, sign-in codes, and emails to staff stay where they were.

## A storefront of your own

To take signups, show the `signup_text` of `GET /store` with your form, and send the address to `POST /signups` in the [storefront API](storefront-api.md). In JavaScript, that is `slate.signUp(email)`. `signup_text` is null while signups are off.

To offer [back in stock](#back-in-stock) emails when `stock_alerts` of `GET /store` is true, send the address and the variant to `POST /stock-alerts`, or call `slate.askForStock(email, variant.id)`. The link in the email adds `?variant=` with the variant's ID to the product's address.

[New copies](#new-copies) work the same way. When `copy_alerts` of `GET /store` is true, send the address, the product, and what the shopper is after to `POST /copy-alerts`, or call `slate.askForCopy(email, product.id, { grader: 'PSA', minimum_grade: 9 })`.

Slate's checkout does all of this for every storefront. If yours asks for an email address earlier, tell Slate with `PUT /carts/{token}/contact` in the [storefront API](storefront-api.md).
