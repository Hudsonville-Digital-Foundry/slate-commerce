# Moving from Shopify

Slate imports the CSV files that Shopify exports. Import them in this order, in the admin under **Import** or from the command line:

| File | In Shopify | Command |
| :-- | :-- | :-- |
| Products | Products, Export | `./slate import:shopify products products.csv` |
| Inventory | Products, Inventory, Export | `./slate import:shopify inventory inventory.csv` |
| Customers | Customers, Export | `./slate import:shopify customers customers.csv` |
| Orders | Orders, Export | `./slate import:shopify orders orders.csv` |
| Redirects | Content, Menus, View URL redirects, Export | `./slate import:shopify redirects redirects.csv` |

Importing a file again updates what is there. Orders are the exception: each is imported once. Rows that Slate can't use are listed with the reason, and the rest is imported.

Then copy the product images. Until you do, they are still served by Shopify, which stops when you close your store there:

```shell
./slate images:copy
```

## What to expect

- Past orders are for reference. They can't be refunded from Slate and don't change stock.
- Passwords can't be exported. Customers don't need an account to order from Slate.
- Variants that Shopify keeps selling when they are out of stock are imported without stock tracking.
- Weights and variant images come along. The files of digital products aren't in the export, so [add them yourself](products.md#selling-downloads).
- Slate doesn't have gift cards or subscriptions, so those aren't imported.
- The order file has no tax or shipping rules. Set those up under **Settings**.
- Links to your old store need [redirects](redirects.md) where the addresses differ.
- Your theme can't be moved. See [Building a storefront](storefronts.md).
