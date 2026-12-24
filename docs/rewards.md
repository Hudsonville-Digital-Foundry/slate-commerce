# Rewards

Customers earn points for what they buy, online and in person, and get rewards for their points: money off, store credit, or something that you hand over.

## Setting it up

1. An owner switches on **Rewards** under **Modules**.
2. Open **Rewards** and choose how many points each dollar earns, and the first day that counts. Nobody earns anything until you save this.
3. Add what points buy, such as 5 dollars off for 100 points, or a free booster pack for 80. Leave **Money off** at zero for something that you hand over.

## What earns points

Every paid order of a known customer does, within a minute or two:

- Orders in Slate's own checkout
- Orders that [sync](sync.md) copies from other systems, such as sales that you ring up in Lightspeed. Attach the customer to the sale there. They arrive when Slate next reads that system.

Points count what was paid for the goods, after discounts and without tax and delivery. What someone pays with store credit in Slate earns nothing.

A refund or a return takes back what that part had earned. If the points were spent already, the balance goes below zero until the customer buys something again.

When you change how many points a dollar earns, orders that already have their points keep them.

> [!IMPORTANT]
> If one system copies its orders to another, such as Shopify to Lightspeed, and Slate reads both, the same order earns twice. Switch one of them off under **Orders from other systems that earn**.

## Giving a reward in person

All staff can do this, also on a phone.

1. Open **Rewards** and find the customer by name, email, or phone.
2. Choose **Redeem** next to the reward, and how they get it.
3. For money off what they buy now, enter the discount at your register yourself. Slate can't do that in another system.

Owners and managers can also add points or take them away, with a note that only staff see.

## Online

Customers see their points and rewards in [their account](customers.md#accounts), in the [Astro starter](../templates/astro) and the [WordPress plugin](wordpress.md). They can turn a reward with **Money off** into store credit there, and use it at checkout. A storefront of your own does the same with `account.rewards` and `account.redeem` of the [SDK](../packages/storefront).

## Good to know

- Someone who gives only a phone number at the counter becomes a customer without an email address. The next sale with that number finds them again. If a customer with an email address has the same number, their last name has to match too, because people type that number themselves.
- Two people who share a phone number at the counter share their points.
- A customer without an email address can't sign in to see their points. If they sign in later, Slate has them as two customers, and can't merge them yet. Move the points by hand.
- While the module is off, nobody earns or spends points. When you switch it on again, the orders from in between get theirs.
- Counter sales have only been tried with a simulated Lightspeed account.
