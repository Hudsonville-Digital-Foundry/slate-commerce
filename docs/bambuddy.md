# 3D printing with Bambuddy

If you make what you sell on Bambu Lab printers, Slate can put your orders in the print queue for you. It works with [Bambuddy](https://github.com/maziggy/bambuddy), a free print server that runs next to your printers. When someone pays, the prints they need show up in Bambuddy's queue with the order number on them, and Slate tells you when they're done.

If Printago runs your printers, or they aren't all from Bambu Lab, see [3D printing with Printago](printago.md) instead.

> [!WARNING]
> We've run this against a real Bambuddy 1.4.1, but with a pretend printer. Nobody has made a real print for a Slate order yet, so go through [Trying it](#trying-it) before you let it run by itself.

## Before you start

- You need Bambuddy 1.2.5.7 or later, with your printers added to it.
- Slate's server has to be able to reach Bambuddy. That's easy when both run in your shop. If Slate runs in the cloud, connect the two with a VPN. Please don't open Bambuddy to the internet.
- Your files have to be sliced. Slice them in Bambu Studio or OrcaSlicer, and upload the sliced `.gcode.3mf` files to Bambuddy's file manager.

## Connecting Bambuddy

1. In Bambuddy, open **Settings**, then **API Keys**, and create a key. It only needs **Read Status** and **Manage Queue**.
2. In Slate, open **Modules**, then **Bambuddy**. Enter Bambuddy's address, such as `http://192.168.1.20:8000`, and paste the key.
3. Leave **Start prints by themselves** off for now, and switch the module on. Slate checks the address and the key right away.

## Choosing what makes what

Open **Prints**, then **Print files**, and add a file for each product you print.

1. Find the product. If it comes in sizes or colors, each one gets its own file.
2. Find the file in Bambuddy. If it has several plates, pick one.
3. Under **In one print**, enter how many come off the plate each time. Under **For one product**, enter how many of them go into one that you sell.

Say a plate holds 8 pawns and a chess set needs 16. Then an order for one set prints that plate twice. Slate rounds up, so there may be some left over.

A product that's made of several parts can have several files. Add them one at a time, and an order prints them all.

The file's own settings decide which printer model it goes to. If you change a file in Bambuddy by uploading a new one, choose the new one in Slate too.

## Products you print to order

An order only prints what isn't on your shelf, also when it's sold in a [bundle](bundles.md). There are two ways to set that up in the product:

- **You print every order.** Turn off **Count stock**.
- **You sometimes have a few in stock**, such as leftovers from a show. Keep **Count stock** on, and turn on **Make more when it runs out**. Orders [use up your stock first](inventory.md#selling-what-you-make-yourself), and only the rest is printed.

New products start out with only **Count stock** on. Those stop selling at zero, and nothing is printed.

## Following the prints

**Prints** lists your open orders with something to print, the oldest first. You see the same on the order's own page. Slate checks with Bambuddy every 20 seconds.

| | |
| :-- | :-- |
| In the queue | Bambuddy has it. If prints don't start by themselves, start them there. |
| Printing | At least one is on a printer. |
| Ready to pack | Everything for this order came out. |
| Needs you | A print failed, Bambuddy refused it, or the customer asked for something special. |

- **When a print fails**, the order also shows up on **Home**. Choose **Try again** to print only what's missing. If the file was the problem, choose another one under **Print files** first.
- **When something is personalized**, such as a name on the base, Slate waits for you. Check what the customer asked for, then choose **Print it**. It prints the same file as always, so for a one-off, choose **Don't print** and add your own file in Bambuddy.
- **When you cancel an order**, or refund everything on a line, its prints leave the queue. A print that already started keeps going.
- **When Bambuddy is off**, orders wait in Slate and go to the queue once it's back. Nothing is printed twice.

Orders from before you added a print file, and orders copied in from another system such as Shopify, don't print by themselves. Open one and choose **Print this order**.

## Letting it run by itself

At first, prints wait in Bambuddy until you start them. Once you trust it, switch on **Start prints by themselves** under **Modules**. From then on Bambuddy starts a print as soon as a matching printer is free. Someone still has to clear the plates, and Bambuddy has its own settings for that.

## Trying it

1. Pick something small, and add its print file.
2. Order it yourself with [test payments](trying-slate.md), and look for the order number in Bambuddy's queue.
3. Start it there, and watch **Prints** in Slate while it runs.
4. Order it again and cancel the order. It should leave the queue within a minute.

## Good to know

- Everyone on your staff can follow prints, retry them, and stop them. Managers and owners choose the print files.
- One order can have up to 999 prints of the same file.
- Slate doesn't keep track of filament or choose colors. You do that in Bambuddy.
- If you switch the module off, prints that are in Bambuddy's queue stay there.
