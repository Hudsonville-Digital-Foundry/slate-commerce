# Trading card singles

**Singles** in the admin is for cards that you sell one by one, such as Magic, Pokémon, or Lorcana. You look a card up, say how many you have in which condition, and it is for sale.

Each printing of a card is a product, and each condition and finish of it is a variant. So singles have stock, prices, orders, and channels like everything else you sell.

An owner switches on **Singles** under **Modules**, on the **Game stores** tab. If you switch it off later, your cards stay for sale like any other product, but their prices stop following the market.

> [!NOTE]
> Slate was tested against simulated versions of Scryfall, TCGdex, JustTCG, and TCGGraph, not the real ones. Try a few cards first.

## Where cards come from

Switch on the catalogs of your games on the same tab:

| Module | Games | |
| :-- | :-- | :-- |
| **Scryfall** | Magic | Free |
| **TCGdex** | Pokémon | Free |
| **JustTCG** | Many others, and market prices for all of them | Needs an API key, and a paid plan for a shop |

To [add cards with a camera](#scanning-cards), switch on **TCGGraph card scanner** too.

You can also enter a card by hand, or [import a file](#importing-what-you-have).

The pictures belong to the makers of the games. Check their rules for shops before you use them. Scryfall asks not to crop its pictures or cover the artist and copyright line, and the Astro starter doesn't.

## Adding cards

1. Open **Singles**, then **Add cards**.
2. Choose the game, type a name, and select **Find**. A set or number narrows it down.
3. Select the printing you hold.
4. Enter how many you have in each condition. Foils and other finishes have their own button.
5. Select **Add to stock**.

Adding a card that you already have adds to its stock. With [several stores](stores.md), a new card is sold in the one you are working on. An empty price keeps the price it has, or takes the market price for a new card.

The conditions are Near Mint, Lightly Played, Moderately Played, Heavily Played, and Damaged.

**Graded cards** go under **Add a graded copy**. Each has its own certification number and price, because no two are the same. You always price them yourself. Add photos of the slab while you're at it, front and back, since that's what people look at first.

A graded copy is [one of a kind](products.md#things-that-are-one-of-a-kind), so it leaves your shop once it sells and comes back if it's returned.

## Scanning cards

Typing names is fine for ten cards. For a whole box, hold them in front of a camera. Slate works out which card and which printing it is, and you check the pile before anything goes into your stock.

A service called [TCGGraph](https://tcggraph.com/recognition) does the recognizing. Make an account there, then enter its API key with the **TCGGraph card scanner** module. When we last looked, in December 2026, it cost 1.2 cents for each card it recognizes, or from $29 a month for 6,000 cards. A photo it can't read is free. Your photos go to TCGGraph, so keep anything private out of the picture.

1. Open **Singles**, then **Scan cards**. Your phone works well for this, and so does a webcam that looks down at the table.
2. Choose the game and the condition of what you're about to scan. You can change both for each card later.
3. Select **Start the camera** while the table is empty.
4. Lay down a card and take your hand away. Slate takes the photo by itself. Put the next card on top, and go on like that. If you'd rather do it yourself, use **Take photo**.
5. Go through **Your pile**. Your photo is next to the card that Slate found, so mistakes are easy to spot. Set the condition and price where they differ.
6. Select **Add to stock**.

A few things that help:

- **Foils.** A photo doesn't show them well enough. Scan your foils separately, with **These are foils** checked.
- **The same card twice in a row.** The camera sees no difference, so it takes one photo. Raise **How many** instead.
- **Cards that look alike.** When several printings fit, Slate says so. Check the set and the number, and select **Not this one** to choose another.
- **Cards it doesn't know.** Select **Find it** and search by name. This needs a catalog of that game.
- **A sheet-fed scanner.** Let it save a picture of each card, then select **Choose photos** and pick them all at once.
- **Slabs.** Reading the grade and the certification number takes TCGGraph's Growth plan, which cost $89 a month in December 2026. Without it, choose **Graded** as the condition and type them in.

If your internet drops, keep scanning. The photos wait on the page and Slate reads them when you're back online. Just don't close the page until it's done.

Everyone on your staff has their own pile, for up to 1,000 photos. It's still there when you come back tomorrow, or open the page on another computer. Slate keeps a small copy of each photo with it, and removes that when the card leaves your pile.

You can also scan cards into a [lot](#buying-and-selling-lots) from the lot's page. And when someone brings in cards to sell, scan them and select **Make a trade-in offer**. Slate fills in [what you pay](#what-you-pay-for-cards), and the cards only go into your stock once they [accept](trade-ins.md). If they don't, a card you never had before stays in your products, with none in stock.

## Prices that follow the market

With JustTCG switched on, Slate reads the market price of your cards once a day. Under **Prices and offers** you choose what to do with it:

- What percentage of the market you ask, how to round it, and your lowest price
- What a worn card costs when the market has no price for its condition
- How far a price may move by itself. A bigger change waits until you accept it, under **New prices to check**.

A green arrow marks a price that follows the market. When you type a price, here or on the product's page, it stays as it is. **Follow the market** on the list switches all cards that your search shows.

Market prices are only shown to staff. JustTCG doesn't allow passing them on, and its prices are in US dollars, so it can't be switched on for a store with another currency. When you switch the module off, Slate forgets the market prices and your own prices stay.

## What you pay for cards

**Prices and offers** also has what you pay when someone sells you a card, in cash and in store credit. Add a rule for cards that you pay more or less for, by:

- game, rarity, and condition
- market price
- how many you already have, in any condition

Slate uses the first rule that a card meets, so put the most specific one on top. With 0 percent, you don't buy it. The amounts are suggestions, on the list and while you add cards.

## Buying and selling lots

Someone brings in three binders and wants one price for all of it. Or a buyer calls every month for a few hundred commons. Both are a lot: many singles that you buy or sell together. Open **Singles**, then **Lots**, and create one.

You can fill it in two ways, and mix them as you like:

- **Add cards that came with the lot**, or **Scan cards that came with it**, is for a collection you bought. Enter what you paid for it under **Change**. Did you take it in as a [trade-in](trade-ins.md)? Then open the trade-in and choose **Put in lot**, and the cards and what you paid fill themselves in.
- **Add cards from your stock** searches what you already have. Add cards one by one, or add everything that matches at once. You choose how many copies of each stay in the store, how many go in the lot at most, and the highest price to include.

Cards in a lot are still in your stock, but they're held, so nobody can buy them in your shop. Want to keep the good cards from a collection? Lower how many copies are in the lot, and the rest go on sale in your store.

You can price a lot at a percentage of what its cards are worth, or set a fixed price. A card is worth its market price, or your own price when the market doesn't have one. The margin also counts what the cards you added from your stock, or kept for the store, are worth. Slate doesn't know what you once paid for the cards in your stock, so a lot that you sell below their value shows a negative margin.

- **List for the buyer** downloads a file with every card in the lot and your prices. Market prices aren't in it, because JustTCG doesn't allow passing them on.
- **Sell with an order** is for a buyer you want to invoice, such as a [business account](wholesale.md) that pays within 30 days. Choose who it's for, check the price and the address, and place the order. Every card is on it, with the price of the lot spread over them by what they're worth. You send it, and get paid for it, like [any order you enter yourself](wholesale.md#entering-an-order-yourself). If you cancel the order, the lot's page lets you put the cards back in the lot.
- **Mark as sold** is for a sale you settle yourself, say in cash at the counter. It takes the cards out of your stock and doesn't make an order. If the sale falls through, **Undo the sale** puts the cards back in the lot.
- **Copy** starts a new lot with the same cards, as far as you have them now, and tells you how many are missing. It's handy for that buyer who calls every month.

## Selling cards on eBay

Open the card's product and select **List on eBay**. Slate [fills in what it knows about the card](ebay.md#trading-cards).

## Selling cards on TCGplayer

TCGplayer doesn't let new software connect to it, so this one goes with files. [Slate makes the file with your stock and prices](tcgplayer.md), and takes what sold there off your stock.

## Importing what you have

Under **Import**, use **Trading cards from TCGplayer** with the file that TCGplayer exports from your inventory, or [a file of your own](csv-files.md#trading-cards).

The quantities replace what Slate has at your first location, so you can import the same file again. Rows that Slate doesn't understand are skipped and listed with the reason.

> [!TIP]
> Cards from a file have no picture. Find the same card under **Add cards** and add 0 copies to give it one.

## In your shop

The Astro starter has a page for singles at `/singles`, where shoppers search and filter by game, set, and condition. It appears in the menu when you build the site with at least one card in stock. New cards are on that page right away. Their own product pages come with the next build.

A card's page only shows what you have. Loose copies come first, by condition and finish. Graded copies follow in a list with the grade, price, certification number, and photos of each slab. When you're out of a card, its page stays up and says so.

Shoppers who don't see the copy they want can ask to hear about the next one: any copy, a certain condition, or something like PSA 9 or better. Switch on the [New copies](marketing.md#new-copies) email to offer it, then build the site again.

With the [WordPress plugin](wordpress.md), sold copies disappear too, and a graded copy shows its first photo when a shopper chooses it. It doesn't have the separate list or the form yet.

For a shop of your own, see [the storefront API](storefront-api.md#trading-cards).
