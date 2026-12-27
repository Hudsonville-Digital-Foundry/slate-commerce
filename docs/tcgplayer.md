# Selling on TCGplayer

You can sell your [singles](singles.md) on TCGplayer from the same stock as your shop. Slate makes a file with your cards, prices, and how many you have, and you upload it to TCGplayer. Later you give Slate a file from TCGplayer, and whatever sold there comes off your stock.

> [!WARNING]
> We've only tried this with made-up files that follow TCGplayer's own description. Nobody has uploaded one for real yet, so start with a few cards that you don't mind experimenting with, and check them in TCGplayer's Staged Inventory before they go live.

## Why files, and not a live connection?

TCGplayer says it's [no longer granting new API access](https://docs.tcgplayer.com/docs/getting-started), so Slate can't keep the two in step by itself. We could have Slate click around on TCGplayer's website as if it were you, but we won't. It's your seller account on the line.

TCGplayer runs the marketplace, and it also owns BinderPOS, a register made for card shops. It has been part of eBay since 2022. That puts a lot of your business in one company's hands: where you sell, what you ring it up on, and the data from both. We'd rather you hold that yourself. In Slate, your cards, prices, and sales history sit in your own database, and TCGplayer is one more place to sell.

## Before you start

- **You need to be a Level 4 seller.** TCGplayer only offers these files from that level up.
- **Your store has to use US dollars.**
- **Your stock in Slate has to be right.** Slate changes what's listed to match it. If you sell on TCGplayer already, [import your cards](singles.md#importing-what-you-have) first. After that, stick to the steps below, because importing a file from TCGplayer under **Import** replaces your counts with TCGplayer's.

An owner switches on **TCGplayer** under **Modules**, on the **Game stores** tab. Then **Singles** has a **TCGplayer** button, for people who may buy and price singles.

## Choosing what to list

Under **What you list**:

- **Copies to keep back** is how many of each card stay off TCGplayer. It starts at 1, so a card is listed once you have two.
- **Most copies to list** puts a limit on each card, in each condition.
- **Percent of your price** raises your prices there, to help with TCGplayer's fees.
- **Lowest price to list** leaves out the cheap ones.

Graded cards, drafts, and cards at a location that doesn't sell online are never listed.

## Listing your cards for the first time

Slate needs TCGplayer's own row for a card before it can list it, because TCGplayer has a number for every card in every condition.

1. In TCGplayer's seller portal, open the **Pricing** tab and choose **Export Filtered CSV**. Pick the sets you have cards from. Slate names them under **Not on TCGplayer yet**.
2. In Slate, open **Singles**, then **TCGplayer**, and give it that file. You can add several files, one after the other.
3. Check the list of what will change, and download the file.
4. Back on TCGplayer's Pricing tab, choose **Import To Staged** and pick the file.
5. Look it over in Staged Inventory, and choose **Move to Live**.
6. In Slate, select **It's live on TCGplayer**.

Don't skip the last step. It's how Slate knows what to compare with next time. If you changed your mind about the file, select **I didn't use it**.

Slate finds a card by its game, set, number, name, condition, finish, and language. If a card stays under **Not on TCGplayer yet**, TCGplayer probably writes one of those another way. When two rows could be the same card, Slate uses neither.

## Bringing sales back

Do this as often as you can. Once a day is a good habit, and right before you pack orders is a good moment.

1. On TCGplayer's Pricing tab, choose **Export From Live**, and give the file to Slate.
2. Slate lists the cards that TCGplayer has fewer of than last time. Lower a number if you took some down yourself, or if TCGplayer didn't accept that row.
3. Select **Take what sold off my stock**.
4. If something else changed in your shop, there's a new file for TCGplayer. Upload it like the first one.

Slate doesn't make orders for these sales, because this file doesn't say who bought what. The buyers, addresses, and payouts stay on TCGplayer, and the sales aren't in your sales reports or in what you owe a [consignor](consignment.md). The stock history of each card shows what sold there.

If you cancel an order on TCGplayer, put the card back under **Inventory**.

## When a card sells twice

Between two files, neither side knows what the other sold. If your last copy sells at the counter at noon, TCGplayer still lists it until your next upload.

Keeping one copy back covers most of that. It won't help if several copies sell in the same day, so keep back more of the cards that move fast, or upload more often. If you list single copies by keeping back 0, expect to cancel an order now and then.

When it does happen, Slate tells you which card TCGplayer sold that you didn't have anymore. It never takes a copy that's already promised to someone else.

## Cards that aren't in Slate

If something is for sale on TCGplayer and Slate has no match for it, Slate leaves it alone and tells you how many there are.
