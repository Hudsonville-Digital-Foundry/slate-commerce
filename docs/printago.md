# 3D printing with Printago

If Printago already runs your printers, Slate can send your orders there. When someone pays, an order with the same number shows up in Printago with the SKUs to print. Slate follows along, and tells you when everything's ready to pack.

Printago works with many brands of printers. If yours are all from Bambu Lab and you'd rather keep everything on your own server, take a look at [Bambuddy](bambuddy.md), too. You can use both.

> [!WARNING]
> We've built this from Printago's documentation and tested it against a stand-in for Printago. It hasn't run against Printago itself yet, so go through [Trying it](#trying-it) before you count on it.

## Before you start

- You need a **Commercial** account at Printago. Their free Non-Commercial one doesn't have orders, SKUs, or the API. When we checked in December 2026, the first production slot of a Commercial account was free, and [more of them cost extra](https://www.printago.io/pricing).
- Set up a SKU in Printago for each thing you print, with its parts and materials.
- Printago runs in the cloud, so your server has to be online.

## Connecting Printago

1. In Printago, open **API Keys** under **Admin**, and choose **Create API Key**. Call it Slate.
2. Choose **Custom Permissions**, and give it `sku.view`, `order.view`, `order.create`, `order.edit`, `order.print`, `queue.view`, `queue.manage`, and `job.delete.all`. Copy the key right away, because Printago only shows it once.
3. In Slate, open **Modules**, then **Printago**, and paste the key.
4. Leave **Start prints by themselves** off for now, and switch the module on. Slate tries the key right away.

That check can't try `order.print` without printing something. If that one is missing, you'll find out with your first order, once prints start by themselves.

> [!IMPORTANT]
> If Shopify, Etsy, or another shop is connected to Printago too, make sure an order can't get there twice. Slate only sends the orders that people place in Slate, and leaves the ones it copied from other systems alone.

## Choosing what makes what

If your products have the same SKUs in Slate and Printago, you're nearly done. Open **Prints**, then **Print files**, and choose **Match SKUs in Printago**. Slate adds every product that it prints to order and that Printago knows.

For the others, choose **Add a print file**, find the product, and enter its SKU in Printago. Capital letters count.

SKUs with variants work as well. If Printago has `DRAGON` and the suffix `-RED`, enter `DRAGON-RED`. Slate only checks that the first part exists. If Printago can't work out the rest, the order says so.

One SKU in Printago makes one product in Slate. If a product takes several parts, or several copies of one, set that up on the SKU in Printago.

## Products you print to order

An order only prints what isn't on your shelf, also when it's sold in a [bundle](bundles.md). There are two ways to set that up in the product:

- **You print every order.** Turn off **Count stock**.
- **You sometimes have a few in stock**, such as leftovers from a show. Keep **Count stock** on, and turn on **Make more when it runs out**. Orders [use up your stock first](inventory.md#selling-what-you-make-yourself), and only the rest is printed.

New products start out with only **Count stock** on. Those stop selling at zero, and nothing is printed.

## Following the prints

**Prints** lists your open orders with something to print, the oldest first. You see the same on the order's own page. Slate checks with Printago every minute.

- **Until you start an order**, it waits in Printago. Open it there and choose **Print Order**.
- **When a print fails**, the order also shows up on **Home**. Choose **Try again** to put only the failed prints back in the queue. You can do that in Printago, too, and Slate notices.
- **When something is personalized**, such as a name on the base, Slate waits for you. Check what the customer asked for, then choose **Print it**. It prints the SKU as it is, so for a one-off, choose **Don't print** and add your own in Printago.
- **When you cancel an order**, or refund everything on a line, its prints leave the queue. A print that already started keeps going.
- **When you've sent the whole order**, Slate closes it in Printago, so your list there stays short.
- **When Printago can't be reached**, orders wait in Slate and go there once it's back. Nothing is ordered twice.

Orders from before you added a SKU, and orders copied in from another system such as Shopify, don't print by themselves. Open one and choose **Print this order**.

## Letting it run by itself

Once you trust it, switch on **Start prints by themselves** under **Modules**. From then on, new orders go straight to Printago's queue, and Printago finds a printer for them. Orders that were waiting there still need **Print Order**.

## Trying it

1. Pick something small, and add its SKU.
2. Order it yourself with [test payments](trying-slate.md), and look for the order number in Printago.
3. Choose **Print Order** there, and watch **Prints** in Slate while it runs.
4. Order it again and cancel the order. It should be closed in Printago within a couple of minutes.

If something looks off, [tell us](help-test.md). You'd be one of the first to run this for real.

## Good to know

- Slate sends the order number, the SKUs, how many, and a link back to the order. It doesn't send your customer's name, address, or email.
- Printago takes 600 requests an hour from your whole account. Slate normally uses two or three a minute while something is printing.
- If you close or delete an order in Printago before it's printed, Slate asks what to do. **Try again** adds it as a new order.
- If you switch the module off, what's in Printago stays there.
- Slate isn't affiliated with Printago or endorsed by it.
