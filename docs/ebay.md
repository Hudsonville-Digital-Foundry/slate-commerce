# Selling on eBay

Choose which products to list on eBay, and Slate keeps their price, stock, description, and pictures in step. A sale on eBay comes off your stock everywhere, and the order is copied into Slate. When something sells in your store or at the counter, it goes off eBay too.

> [!WARNING]
> This has only been tested against a simulated eBay. Try it with eBay's sandbox first, then with a few products.

## Before you start

- **Your store needs an address that starts with `https://`**, because eBay fetches your pictures from it and sends notices to it.
- **Set up business policies at eBay** for shipping, payment, and returns. Each listing uses one of each.
- **Turn on eBay's out-of-stock option** in your selling preferences. Without it, a listing ends when the last one sells, and you have to list it again when you have more.
- **Stock has to sync both ways.** That is how [the rules](sync-rules.md) start out. Slate refuses to list anything otherwise, because a sale on eBay wouldn't count elsewhere.

## Connecting your account

1. Join eBay's developer program at developer.ebay.com and create a keyset. It has an App ID and a Cert ID.
2. In Slate, open **Sync**, choose **Add connection** and **eBay**. Enter both, and where your items ship from. Make up a verification token of 32 to 80 letters and digits.
3. In your keyset, add a sign-in address (RuName) whose accepted URL is your store's address followed by `/admin/sync/authorized`. Enter the RuName in Slate.
4. In your keyset, open the settings for account deletion notices. The endpoint is your store's address followed by `/api/ebay/account-deletions/` and your App ID, and the token is the one from step 2. Save the connection in Slate first, because eBay checks the endpoint right away. Production keys don't work without this.
5. Select **Sign in to eBay** on the connection's page.

You can connect several eBay accounts. Connections that use the same App ID need the same verification token.

eBay takes fees, so you can add a percentage to every price under **Add to prices**. If you like your prices to end in .99, switch on **End prices in .99** too. Slate adds the percentage first and then rounds up, so a mug that's 20.00 in your store costs 22.99 on eBay with 10 percent added. Your own store's prices don't change, and currencies without cents, such as the yen, aren't rounded.

You can change both whenever you like, and the products you've already listed get their new prices within a few minutes. If that's more than 25 products, Slate waits for you to approve the changes on the connection's page first.

## Listing a product

Open an active product and select **List on eBay** under **Marketplaces**.

1. Write a title of up to 80 characters. Only eBay shows it.
2. Find the category. Slate then asks for what eBay wants to know in that category, such as the game of a trading card, or its grader and grade.
3. Choose the condition. Describe wear or damage under **About its condition**.
4. Choose your policies, and whether shoppers can make an offer.

The next product starts with the same category, condition, and policies. Managers can list products too.

A product with variants can go up as one listing, or each variant by itself. List a variant by itself when it is one used item with its own condition. Such a listing takes its description and pictures from the product when you list it or save it, and not in between.

Every variant that you list needs its own SKU and **Count stock** switched on. If eBay refuses something, the product's page says why.

### Trading cards

For [singles](singles.md), Slate fills in the category, game, set, number, rarity, finish, and language, and the condition or the grader, grade, and certification number. Check them before you list the card. What eBay doesn't have in its own lists stays empty.

- **List copies in different conditions by themselves.** Together they are one listing, which has one condition, so Slate doesn't fill it in.
- **Damaged cards** have no condition of their own at eBay. Slate leaves the choice to you.

The price is the one that you ask. The market price stays in Slate.

## What happens to a listing

- **You change the product.** The price, stock, description, and pictures follow. The title, category, condition, and item details only change on the listing's own page.
- **You archive or delete the product.** Its listing ends.
- **You end the listing**, in Slate or on eBay. The product stays in Slate.
- **You disconnect eBay.** The listings stay up, but nothing keeps their stock right anymore. End them first.

## Listings that you made on eBay

Slate leaves them alone and doesn't count their sales. To let Slate look after one, end it on eBay and list the product from Slate. You can't edit a listing that Slate made on eBay's own pages, except to end it.

## Selling the last one

eBay is checked for sales every 30 seconds, and Lightspeed, Shopify, and WooCommerce every minute at least. Between a sale at the counter and the moment it reaches eBay, someone on eBay could still buy the same item. That takes a minute or two at most when everything works. It takes longer when your shop's internet is down, because a sale can't leave the till until it is back.

Slate reads eBay's count right before it writes a new one, so it doesn't undo a sale that it hasn't seen.

## Orders

Orders appear in **Orders** with the buyer's eBay name. [Send and refund them on eBay](sync-rules.md#orders). Tax that eBay collects and pays itself isn't part of the total. eBay remembers orders for two years.

When someone closes their eBay account, eBay tells Slate. Slate then removes their name, address, email, and the order's note, and the customer if they have no other orders, no account, and no business account. What was sold, and for how much, stays.
