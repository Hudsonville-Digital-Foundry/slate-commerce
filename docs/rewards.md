# Rewards

Your regulars earn points whenever they buy something, whether that's on your website or at your counter. Then they trade those points for money off, store credit, or something you hand them, like a free booster pack.

## Setting it up

1. An owner switches on **Rewards** under **Modules**.
2. Open **Rewards** and choose how many points each dollar earns, and the first day that counts. Nobody earns anything until you've saved this.
3. Add what points buy, such as 5 dollars off for 100 points, or a free booster pack for 80. If it's something you hand over, leave **Money off** at zero.

## What earns points

Any paid order does, as long as Slate knows who bought it. The points show up within a minute or two. That covers:

- Orders in Slate's own checkout
- Orders that [sync](sync.md) copies from other systems, such as sales you ring up in Lightspeed. Remember to attach the customer to the sale there. Those points show up after Slate next reads that system.

Points go by what someone paid for the goods, after discounts and without tax or delivery. Whatever they pay with store credit in Slate doesn't earn any.

When you refund something, the points it earned come back off. If the customer has already spent them, their balance goes below zero until they've bought enough to make up for it.

You can change how many points a dollar earns whenever you like. Orders that already have their points keep them.

> [!IMPORTANT]
> If one system copies its orders to another, such as Shopify to Lightspeed, and Slate reads both, the same order earns twice. Switch one of them off under **Orders from other systems that earn**.

## Giving a reward in person

Anyone on your staff can do this, and it works on a phone too.

1. Open **Rewards** and find the customer by name, email, or phone.
2. Choose **Redeem** next to the reward, and how they get it.
3. If they want the money off what they're buying right now, enter the discount at your register yourself. Slate can't do that for you in another system.

Owners and managers can also add points or take them away. They leave a note to say why, and only staff see it.

## Online

Your customers can see their points and rewards in [their account](customers.md#accounts), in the [Astro starter](../templates/astro) and the [WordPress plugin](wordpress.md). If a reward has **Money off**, they can turn it into store credit there and use it at checkout. If you've built your own storefront, you can do the same with `account.rewards` and `account.redeem` of the [SDK](../packages/storefront).

## Good to know

- Someone who gives only a phone number at the counter becomes a customer without an email address. The next time you ring up a sale with that number, Slate knows it's them. If a customer with an email address has the same number, their last name has to match too, because people type that number in themselves.
- If two people give the same phone number at the counter, they share their points.
- Customers need an email address to sign in and see their points. If someone who only gave a phone number signs in later, Slate has them down as two customers and can't merge them yet, so you'll have to move their points by hand.
- While the module is off, nobody earns or spends points. Once you switch it back on, the orders from in between still get theirs.
- We've only tried counter sales with a simulated Lightspeed account so far, not a real one.
