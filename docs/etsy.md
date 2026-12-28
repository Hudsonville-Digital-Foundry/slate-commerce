# Selling on Etsy

Choose which products to list on Etsy, and Slate keeps their price, stock, description, and pictures in step. When something sells on Etsy, it comes off your stock everywhere, and the order is copied into Slate. When you ring up the last one at the counter, it comes off Etsy too.

> [!WARNING]
> This has only been tested against a simulated Etsy. Etsy has no test site, so start with one product that you don't mind experimenting with.

## Before you start

- **You need an Etsy shop in good standing.** Each shop owner registers their own app with Etsy, and that app only works with their own shop.
- **Your store needs an address that starts with `https://`**, because Etsy only sends you back to a secure page after you sign in.
- **Set up your shop's profiles in Etsy's Shop Manager**: at least one shipping profile, one return policy, and one processing profile, which says how soon you ship. Each listing uses one of each.
- **Stock has to sync both ways.** That's how [the rules](sync-rules.md) start out. Slate refuses to list anything otherwise, because a sale on Etsy wouldn't count elsewhere.
- **Your shop's currency has to be the one your store uses.**

## Connecting your shop

1. Go to etsy.com/developers/register, signed in as the owner of the shop, and register a **Seller App**. Etsy reviews it, which it says is usually quick.
2. In the app's settings at Etsy, add your store's address followed by `/admin/sync/authorized` as a callback URL. It has to match exactly. If you run [several stores](stores.md), use the address of the first one.
3. In Slate, open **Sync**, choose **Add connection** and **Etsy**, and enter the app's keystring and shared secret.
4. Select **Sign in to Etsy** on the connection's page, and let the app in.

Etsy takes fees, so you can add a percentage to every price under **Add to prices**. If you like your prices to end in .99, switch on **End prices in .99** too. Slate adds the percentage first and then rounds up, so a mug that's 20.00 in your store costs 22.99 on Etsy with 10 percent added. Your own store's prices don't change, and currencies without cents, such as the yen, aren't rounded.

You can change both whenever you like, and the products you've already listed get their new prices within a few minutes. If that's more than 25 products, Slate waits for you to approve the changes on the connection's page first.

If nobody uses the connection for 90 days, such as while your server is off, Etsy forgets the sign-in. Sign in again and it carries on.

## Listing a product

Open an active product and select **List on Etsy** under **Marketplaces**.

1. Write a title of up to 140 characters. Only Etsy shows it. Etsy takes `%`, `:`, `&`, and `+` only once each, and no emoji.
2. Find the category. Slate then asks for what Etsy wants to know there, such as the main color.
3. Say who made it, when it was made, and whether it's a finished product or a supply. Slate never guesses these, because Etsy decides by them what you may sell. Check [Etsy's rules](https://www.etsy.com/legal/sellers/) before you list something that you didn't make.
4. Add tags and materials if you like, with semicolons between them. Etsy takes up to 13 tags of up to 20 characters.
5. Choose the shipping profile, return policy, and processing profile, and whether Etsy renews the listing when it expires.

The next product starts with the same category and profiles. You answer the questions about who made it again each time.

Etsy charges a fee for each listing, so nothing goes up unless you list it.

A product with variants can go up as one listing, or each variant by itself. Together, they can have up to three options, such as size, color, and finish. Etsy doesn't take parentheses in the name of a variant, so Slate leaves those out there.

Every variant that you list needs its own SKU of up to 32 characters, and **Count stock** switched on. Etsy gets the first ten pictures. If it refuses something, the product's page says why.

## What happens to a listing

- **You change the product.** The price, stock, description, and pictures follow. The title, category, and other details only change on the listing's own page. Etsy shows descriptions as plain text, so bold words and links lose their formatting.
- **The last one sells somewhere else.** Slate pauses the listing, because Etsy has no listings with nothing in stock. It comes back when you have more.
- **The last one sells on Etsy.** Etsy marks it as sold out. When you have more, Slate renews it, and **Etsy charges its listing fee for that**.
- **You archive or delete the product, or end the listing in Slate.** The listing becomes inactive at Etsy. If you list the product again, the same listing comes back with its address.
- **You deactivate or delete it at Etsy, or it expires.** Slate notices within six hours and marks the listing as ended. The product stays in Slate.
- **You disconnect Etsy.** The listings stay up, but nothing keeps their stock right anymore. End them first.

Etsy shows at most 999 of something. When you have more, Slate holds back the rest and adds it as they sell.

## Listings you already have on Etsy

Slate leaves them alone and doesn't count their sales. To hand one over, list the product from Slate and paste the listing's address into **Take over an Etsy listing you already have** under **More details that help shoppers find it**. It keeps its address. Its title, details, pictures, variants, and stock are replaced by what's in Slate, so copy anything you want to keep first.

After that, change the listing in Slate and not at Etsy, or Slate will write over it.

## Selling the last one

Slate checks Etsy for sales every minute. Between a sale at the counter and the moment it reaches Etsy, someone on Etsy could still buy the same item. That takes a minute or two when everything works. It takes longer when your shop's internet is down, because a sale can't leave the till until it's back.

Slate reads Etsy's count right before it writes a new one, so it doesn't undo a sale that it hasn't seen.

Etsy also limits how many requests an app can make per day. A quiet connection uses about 2,900 a day. The first time you list a lot of products, spread them over a few days. If you hit the limit, Slate waits and tries again, but sales take longer to arrive until then. Your app's page at Etsy shows your limit.

## Orders

Every order in your Etsy shop appears in **Orders**, including those for listings that Slate doesn't look after. [Send and refund them on Etsy](sync-rules.md#orders). Etsy doesn't normally share the buyer's email address, so you won't see one. Write to buyers through Etsy's messages.

## About this connection

The term 'Etsy' is a trademark of Etsy, Inc. This Application uses Etsy's API, but is not endorsed or certified by Etsy.
