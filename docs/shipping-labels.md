# Shipping labels

Buy postage for an order in Slate and print it. The Shippo module compares USPS, UPS, FedEx, and the other carriers in your [Shippo](https://goshippo.com) account.

> [!WARNING]
> Slate has only been tested against a simulated Shippo. Go through [Trying it](#trying-it) with a test token before you use a live one.

## Setting it up

1. In Slate, open **Settings**, then **Locations**. Edit the place your parcels leave from and fill in its address and phone number.
2. Under **Boxes**, add the boxes and envelopes you use, with what they weigh when empty. You can also type a size for each parcel.
3. In Shippo, create an API token. Test tokens start with `shippo_test_`, and live ones with `shippo_live_`.
4. In Slate, open **Modules**, then **Shippo**. Paste the token, choose your label size, and switch the module on.

Shippo bills you for the postage, and may add a fee for each label. See [its prices](https://goshippo.com/pricing/api).

## Buying a label

1. Open a paid order and choose **Buy shipping label**.
2. Check what goes in the parcel, the box, and the weight. Slate adds up the weights of your products, if they have them.
3. Choose **See prices**, pick a service, and buy the label.
4. Choose **Print** under **Shipping labels**.

Buying a label marks its items as sent, and the customer gets an email with the tracking number. For an order in several parcels, lower the quantities and buy a label for each.

If Shippo doesn't answer, the label shows as waiting. Slate finds out by itself whether it was bought, and never buys it twice. After a day without an answer it gives up and asks you to look in Shippo.

## Voiding a label

Choose **Void** next to a label you didn't use. Its items go back to waiting to be sent, and their stock is promised to the order again. The customer isn't told, so write to them if you won't send the order soon.

The carrier returns the money once it is sure that nobody used the label, which can take weeks. The order shows when that happens, and **Home** points out an order whose carrier refused.

Shippo takes labels back for up to 90 days. USPS labels have to be used within 30.

## Trying it

With a test token, labels are free samples that carriers refuse. Everything else is real: the items are marked as sent and the customer gets an email. Use an order of your own.

## Good to know

- Labels work for parcels that stay in one country. A parcel that needs a customs form, which includes US military addresses, needs a label from the carrier. Add its tracking number with **Send items**.
- Everyone on your staff who can send orders can buy and void labels.
- Shoppers still pay the [delivery rates](checkout.md) you set, not the price of the label.
- Orders that came from another system get their labels there.
- A live token only works when `APP_ENV` is `production`, so a copy of your store can't spend money.
- Shippo keeps a label's file for a year.
