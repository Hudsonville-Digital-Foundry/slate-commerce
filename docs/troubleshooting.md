# When something is wrong

Start with **Home** in the admin. It says when an order or a connection needs someone. For problems on the server, `./slate status` shows what runs and `./slate logs` shows what it says.

## The site doesn't open

| What you see | What to check |
| :-- | :-- |
| Nothing at all | `./slate status`. Then check that your domain points at the server and that ports 80 and 443 are open. |
| An error about the certificate | It can take a minute the first time. The domain has to point at the server before Slate can get one. |
| An error from Slate, though it runs | Slate only answers to the address in `APP_URL`, and to those of your [other stores](stores.md). Behind another web server, pass on the `Host` header. |
| A placeholder instead of your shop | No [site](hosting.md) is live yet |
| "Back in a moment" | A [new major version](updating.md#new-major-versions), or an update of a [test version](updating.md#test-versions), is being installed, or Slate isn't running. See `./slate status` and `./slate logs`. |

## An update didn't work

The store keeps running on the version it had. `./slate status` names the version that automatic updates skip, and `updates.log` says why. Try again with `./slate update`, or wait for the next version. If **Updates** in the admin says the server hasn't started, check that cron runs there. If the new version runs but something in it is broken, [go back](updating.md#going-back) with `./slate rollback`.

## The store is slow or stops

Open **System**, then **System monitor**, in the admin. It says when the CPU, memory, disk, or database is running out, also for the past seven days. See [Watching your server](monitor.md).

## Nobody can sign in

Slate stops accepting sign-ins for a moment after five wrong passwords. If a password is lost, choose **Forgot your password?** where you sign in, or ask an owner to set a new one under **Staff**. The link needs a store that [can send emails](emails.md#sending-them). If no owner can sign in, create one on the server with `./slate staff:create`.

## Shoppers can't check out

| The checkout says | Why |
| :-- | :-- |
| We don't deliver to this address | No [delivery rate](checkout.md#delivery) covers the country, or the order is too small for the one that does |
| This store can't take payments yet | No payment module is switched on under **Modules** |
| There are only 2 left, or out of stock | The rest is sold, or [held](inventory.md#how-stock-is-kept-from-selling-twice) while another shopper pays |
| We couldn't reach the payment service | Stripe or PayPal didn't answer. Check the keys under **Modules**. The shopper wasn't charged. |

## An order stays on "Payment pending"

Slate asks the payment provider before it calls an order paid. The webhook makes that happen within seconds. Without it, Slate only learns of the payment when the shopper comes back to the store. Check that the webhook at [Stripe](stripe.md#connecting) or [PayPal](paypal.md#connecting) has the right address and that its secret or ID is in Slate.

## Products are missing in the shop

- The product's status isn't **Active**.
- The shop is a static site that hasn't been [built again](hosting.md#showing-new-products).
- On WordPress, changes show within five minutes. **Refresh products now** in the plugin's settings shows them at once.

## Images don't upload or don't show

If you use a [bucket](images.md#using-a-bucket-and-a-cdn), open **System**, then **Image storage**, in the admin and save it again. Slate tries the bucket then, and says whether Slate can't write to the bucket or shoppers can't read from it.

## A video isn't in the shop

Open the product. It says whether the video is waiting, being converted, or failed, and why. A long video can take many minutes on a small server. After that, a static site has to be [built again](hosting.md#showing-new-products). If it says that ffmpeg is missing, Slate runs [without Docker](install.md#from-source), so install ffmpeg there.

## Customers get no email

A new store only writes them to the log. See [Emails](emails.md). If you've set up sending, open **System**, then **API and webhooks**, and look at **Events that haven't arrived**: it says why an email couldn't be sent. When a mail server can't be reached, your hosting company may [block its port](emails.md#smtp).

If only one customer gets nothing, SendGrid or Resend may have stopped writing to them. See [Bounces and complaints](marketing.md#bounces-and-complaints).

## An import skipped something

Open **Import** and select the notes under the import. Each says which row or product it is about and why. Correct it and import again.

| Note | What to do |
| :-- | :-- |
| It has no "title" column, or another one | You chose the wrong kind of file, or a column has another name. See [the columns](csv-files.md). |
| There is no variant like ... in Slate | Import the products first |
| Order ... was imported before | Nothing. Orders are only imported once. |

## Stock is different in another system

For Square, the differences are on its card under **Modules**. For other systems, open the product under **Sync**, **Products**, which shows every system side by side. Count the shelf, then correct the side that is wrong. See [Following your syncs](sync-monitoring.md) for more.

## Asking for help

[Open an issue on GitHub](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/issues). Say what you did, what you expected, and what happened, and add the version from `./slate status`. Remove names, addresses, and keys from anything you copy from the log.
