# Store credit

Store credit is money that a customer can spend with you later. They get it from a [trade-in](trade-ins.md), when you pay them for a [consigned item](consignment.md), or when you add it by hand. Each customer has one balance, and it doesn't expire.

## Seeing and changing it

Open a customer under **Customers**. The card **Store credit** shows the balance and everything that changed it, with who did it and why.

Choose **Use or change credit** to add or take away an amount. You have to say why. Use this too when a customer spends credit at a register that isn't connected to Slate.

## Spending it

A customer who is [signed in](customers.md#accounts) sees **Use my store credit** at checkout. It pays for as much of the order as it can, and they pay the rest in the usual way. When it covers everything, they don't need another payment. Guests can't use it, because Slate has to know that the credit is theirs. It also can't go toward an order that a business [pays later](wholesale.md#paying-later).

Credit is taken when the shopper goes on to the payment, and given back if they don't pay in time.

A [repair](repairs.md#payments) can be paid with it too.

## Refunds

A refund gives the store credit back as store credit, and the rest the way it was paid. Slate gives back the other payment first.

## Moving balances from another system

Make a CSV file with one row for each customer, and import it as **Store credit** under **Import**:

```csv
Name,Email,Phone,Balance
Sam Rivera,sam@example.com,260-555-0102,45.50
Pat Lee,,260-555-0199,12.00
```

Slate looks for the customer by email address, then by phone number, and by name only when the row has neither. If nobody fits, it adds them. If it can't be sure who is meant, it skips the row and tells you why.

Each customer gets an imported balance once. You can correct the rows that were skipped and import the file again without adding anything twice. To change a balance that was imported, open the customer.

If you keep credit in customer notes, someone has to copy the balances into such a file first. Import on a day when nobody uses credit in the old system, and stop using it there from then on.

## Good to know

- Slate doesn't exchange store credit with Shopify, Lightspeed, or other systems. Decide on one place where it counts.
- A customer can't spend more than they have. A balance can only fall below zero through a sale at a register that was offline.
- Many places have rules on store credit, such as when you have to pay out a small balance. Check those for yours.
