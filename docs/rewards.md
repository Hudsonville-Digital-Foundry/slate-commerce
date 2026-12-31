# Rewards

Your regulars earn points whenever they buy something, whether that's on your website or at your counter. Then they trade those points for money off, store credit, or something you hand them, like a free booster pack.

## Setting it up

1. An owner switches on **Rewards** under **Modules**.
2. Open **Rewards** and choose how many points each dollar earns, and the first day that counts. Nobody earns anything until you've saved this.
3. Add what points buy, such as 5 dollars off for 100 points, or a free booster pack for 80.

## What points can buy

| | What the customer gets | Online |
| :-- | :-- | :-- |
| Money off | An amount, such as 5 dollars | Store credit, or a coupon if you limit it to some products |
| A percentage off | Such as 10% off one order | A coupon |
| A free item | One item from the ones you choose | A coupon |
| Something you hand over | Whatever you like, such as a sticker | Only in person |

### Rewards for some of your products

A reward can be good for certain products, tags, or collections. For a free booster pack, choose **A free item from your products**, pick your booster packs under **What it's for**, and set **Highest price of an item** to 6 dollars, so nobody picks the 40 dollar one. If someone has several that fit in their cart, the most expensive of those is free.

**Highest price of an item** works for money and percentages off too: items that cost more don't count. A percentage can also have a **Most it takes off**.

### Coupons

A coupon is a [discount code](discounts.md) that works once, and only for the customer who traded points for it.

- They find it in their account, and at your checkout while they're signed in.
- An order takes one code, so they can't add a second coupon or another discount code to it. Store credit does go together with a coupon.
- They get it back if they don't pay, or when the order is canceled.
- Changed their mind? They can give back a coupon they haven't used for the points, and your staff can do it for them.
- A coupon stays the way it was when they got it, even if you change the reward later.

## What earns points

Any paid order does, as long as Slate knows who bought it. The points show up within a minute or two. That covers:

- Orders in Slate's own checkout
- Orders that [sync](sync.md) copies from other systems, such as sales you ring up in Lightspeed. Remember to attach the customer to the sale there. Those points show up after Slate next reads that system.

Points go by what someone paid for the goods, after discounts and without tax or delivery. Whatever they pay with store credit in Slate doesn't earn any.

When you refund something, the points it earned come back off. If the customer has already spent them, their balance goes below zero until they've bought enough to make up for it.

You can change how many points a dollar earns whenever you like. Orders that already have their points keep them.

> [!IMPORTANT]
> If one system copies its orders to another, such as Shopify to Lightspeed, and Slate reads both, the same order earns twice. Switch one of them off under **Orders from other systems that earn**.

## Levels

Want to treat your best customers a little better? Under **Levels**, you can give more points to people who spend more, such as one and a half times the points for everyone who has spent 500 dollars.

- A level counts what someone paid for goods in the last 12 months, or as many as you choose. Orders from before you started with rewards count too, also [imported](moving.md) ones.
- An order earns by the level that the customer had when they placed it.
- You don't have to move anyone. Customers go up and down by themselves.

## Extra points

You can also give points for more than buying things. Set these under **How customers earn**, and leave any you don't want at zero.

| | Who gets them | When |
| :-- | :-- | :-- |
| For joining | Customers who sign in to [their account](customers.md#accounts) | Once, the first time after your first day that counts |
| On their birthday | Customers whose birthday you know | Each year. If your server was off, up to six days later |
| For bringing a friend | The customer who brought someone | After the friend's first order |
| For the friend | The new customer | After their first order |

Your staff can enter a birthday, or who brought someone in, on the customer's page under **Rewards**. Customers can do it themselves in their account, where they'll also find a code to give to friends. They can enter their birthday once, and after that only you can change it. Slate keeps the month and the day, not the year. If someone was born on February 29, they get their points on the 28th in the years without one.

Someone counts as new until 30 days after their first order. After that, it's too late to say who brought them.

To write to customers on their birthday too, switch on **Birthdays** under [Marketing](marketing.md#automatic-emails). [Text messages](texts.md) can do the same, and they can let customers know when they've got enough points for a reward.

> [!NOTE]
> Someone with several email addresses can join more than once, so keep those points low. If a friend returns their first order, Slate doesn't take back the points for bringing them, but you can do that by hand.

## Moving points from another system

Make a CSV file with one row for each customer, such as from TapMango's export, and import it as **Points** under **Import**:

```csv
Name,Email,Phone,Points,Birthday
Sam Rivera,sam@example.com,260-555-0102,450,1990-12-31
Pat Lee,,260-555-0199,120,
```

Slate finds customers the same way as for [store credit](store-credit.md#moving-balances-from-another-system), and adds those it doesn't know. Each customer gets their points once, so you can correct rows that were skipped and import the file again. If Slate already knows someone's birthday, it stays as it is. In a date such as 4/7/1990, the first number is the month.

The file doesn't sign anyone up for marketing emails.

Import on the day you stop giving points in the old system, and choose that same day as the first day that counts. Otherwise the same orders earn points in both.

## Giving a reward in person

Anyone on your staff can do this, and it works on a phone too.

1. Open **Rewards** and find the customer by name, email, or phone.
2. Choose **Redeem** next to the reward, and whether they use it now or later. For later, they get store credit or a coupon for your website.
3. If they use it now, enter the discount at your register yourself, and check that the item is one the reward is good for. Slate can't do that for you in another system.

Owners and managers can also add points or take them away. They leave a note to say why, and only staff see it.

## Online

Your customers can see their points and rewards in [their account](customers.md#accounts), in the [Astro starter](../templates/astro) and the [WordPress plugin](wordpress.md). They can trade points there for store credit or a coupon, and use either at checkout. If you've built your own storefront, you can do the same with `account.rewards`, `account.redeem`, and `account.returnCoupon` of the [SDK](../packages/storefront).

## Several stores

If you run [several stores](stores.md), each one has its own rewards. Choose the store in the menu, and set up how customers earn there, what points buy, and the levels. A store gives no points until you've done that.

Points stay in the store where someone earned them, so nobody trades their soda points for a booster pack. If they turn points into store credit, they can spend that in any of your stores.

## Good to know

- Someone who gives only a phone number at the counter becomes a customer without an email address. The next time you ring up a sale with that number, Slate knows it's them. If a customer with an email address has the same number, their last name has to match too, because people type that number in themselves.
- If two people give the same phone number at the counter, they share their points.
- Customers need an email address to sign in and see their points. If someone who only gave a phone number signs in later, Slate has them down as two customers and can't merge them yet, so you'll have to move their points by hand.
- While the module is off, nobody earns or spends points. Once you switch it back on, the orders from in between still get theirs.
- We've only tried counter sales with a simulated Lightspeed account so far, not a real one.
