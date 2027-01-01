# Importing from other systems

The files that Slate imports from Shopify are plain CSV, so you can make them from any system: export what you have, rename the columns in a spreadsheet, and import them under **Import**, in the part for Shopify.

The names of the columns count, not their order or capitals. Other columns are ignored. Save the file as CSV with UTF-8, and import the kinds in the order of this page. On the server, use `./slate import:shopify products products.csv`, and so on.

> [!TIP]
> Try a file with five rows first. Importing it again updates what is there, except for orders.

## Products

```csv
Handle,Title,Description,Vendor,Type,Tags,Status,Collection,Option1 name,Option1 value,Price,Compare-at price,SKU,Barcode,Inventory tracker,Inventory quantity,Product image URL,Image alt text
enamel-mug,Enamel mug,<p>For camping.</p>,Slate Goods,Mugs,"camping, kitchen",draft,Kitchen,Color,Blue,18.00,,MUG-BLUE,,slate,12,https://example.com/mug.jpg,A blue enamel mug
enamel-mug,,,,,,,,,White,18.00,24.00,MUG-WHITE,,slate,5,,
gift-wrap,Gift wrap,,,,,draft,,,,4.00,,WRAP,,,,,
```

Rows with the same handle are one product, with a variant on each row. The first row describes the product.

| Column | |
| :-- | :-- |
| `Title` | Required, in the first row of a product |
| `Handle` | The last part of its address. Made from the title if you leave it out. |
| `Status` | `active`, `draft`, or `archived`. Without it, new products are active. |
| `Condition` | `new`, `used`, or `refurbished`, for your [product feeds](google-shopping.md#new-or-used). Shopify's `Google Shopping / Condition` works too. |
| `Option1 name`, `Option1 value` | Up to `Option3`. Name the options in the first row. |
| `Price`, `Compare-at price` | Such as `18.00`. The second is the price before a sale. |
| `Cost per item` | What you pay for one. Shoppers never see it. An empty one clears the cost, and without the column, costs stay as they are. |
| `Inventory tracker` | Anything here makes Slate count the variant's stock. Leave it empty for things that never run out. |
| `Inventory quantity` | Stock at your first location |
| `Collection` | One collection, which is created if it doesn't exist |
| `Requires shipping`, `Charge tax` | `true` or `false`. Both are true if you leave them out. |
| `Product image URL`, `Image position`, `Image alt text` | One image on each row. A row with only a handle and an image adds one more. |
| `Variant image URL` | The image that shows this variant. It is added to the product if it isn't there yet. |
| `Weight value (grams)` | The variant's weight in whole grams |
| `SEO title`, `SEO description` | What search engines show |

Run `./slate images:copy` afterwards to copy the images to your own server.

## Collections

```csv
Handle,Title,Body HTML,Sort Order,Must Match,Rule: Product Column,Rule: Relation,Rule: Condition,Product: Handle,Image Src
puzzles,Puzzles,<p>Rainy days.</p>,Created Descending,all conditions,Tag,Equals,puzzles,,https://example.com/puzzles.jpg
puzzles,,,,,Variant Price,Greater Than,0,,
puzzles,,,,,,,,enamel-mug,
```

Rows with the same handle are one [collection](products.md#collections). Each row can add a rule, a product that you pick by hand, or both.

| Column | |
| :-- | :-- |
| `Title` | Required, in the first row of a collection |
| `Must Match` | `all conditions` or `any condition` |
| `Rule: Product Column` | `Tag`, `Title`, `Type`, `Vendor`, `Variant Title`, `Variant Price`, `Variant Compare At Price`, `Variant Inventory`, or `Variant Weight` |
| `Rule: Relation` | `Equals`, `Not Equals`, `Contains`, `Not Contains`, `Starts With`, `Ends With`, `Greater Than`, or `Less Than` |
| `Rule: Condition` | What to look for. Write a price like `18.00`, and a weight with its unit, like `1.5 kg`. |
| `Product: Handle` | A product that you pick by hand. Import the products first. |
| `Sort Order` | `Created Descending` for the newest first, `Created`, `Alphabet`, `Alphabet Descending`, `Price`, or `Price Descending` |
| `Image Src`, `Image Alt Text` | Its picture, and a description for people who can't see it |
| `Metafield: title_tag`, `Metafield: description_tag` | What search engines show |

These are the columns of the app Matrixify, whose exports work as they are.

## Stock

For stock at more than one location:

```csv
SKU,Location,On hand
MUG-BLUE,Main street,12
MUG-BLUE,Back room,7
```

Slate creates locations it doesn't have. Instead of `SKU` you can use `Handle`, with `Option1 value` and so on.

## Customers

```csv
Email,First name,Last name,Phone,Default address address1,Default address city,Default address province code,Default address zip,Default address country code,Accepts email marketing,Tags,Note
sam@example.com,Sam,Rivera,555-0100,1 Main St,Hudsonville,MI,49426,US,yes,"vip, local",Prefers pickup
```

Only `Email` is required, and Slate knows customers by it. Rows without one are skipped. Write `yes` under `Accepts email marketing` only for people who agreed to that.

## Orders

```csv
Name,Email,Created at,Paid at,Financial status,Fulfillment status,Currency,Subtotal,Shipping,Taxes,Total,Lineitem name,Lineitem quantity,Lineitem price,Lineitem sku
#2001,sam@example.com,2026-11-02,2026-11-02,paid,fulfilled,USD,36.00,6.00,2.16,44.16,Enamel mug,2,18.00,MUG-BLUE
```

Rows with the same name are one order, with an item on each row. `Name` and `Lineitem name` are required.

- `Financial status` is `paid`, `partially_refunded`, `refunded`, `authorized`, `partially_paid`, `voided`, or `expired`. Anything else is a payment that is still pending.
- `Fulfillment status` is `fulfilled`, `partial`, or empty.
- Dates look like `2026-11-02` or `2026-11-02 14:30:00 -0500`.

Imported orders are for reference. They don't change stock and can't be refunded from Slate, and each is imported once.

## Trading cards

```csv
Game,Set,Name,Number,Condition,Finish,Language,Quantity,Price,Grader,Grade,Cert Number,Image URL
Magic: The Gathering,Magic 2010,Lightning Bolt,146,Near Mint,Foil,English,2,5.50,,,,
Pokemon,Base Set,Charizard,4/102,,,English,1,900.00,PSA,8,12345678,
```

These make [singles](singles.md). Import them in the part for TCGplayer, or with `./slate import:shopify singles singles.csv`. TCGplayer's own export works too.

| Column | |
| :-- | :-- |
| `Game`, `Name`, `Quantity` | Required. The quantity replaces the stock at your first location. |
| `Condition` | `Near Mint`, `Lightly Played`, `Moderately Played`, `Heavily Played`, or `Damaged`, or `nm`, `lp`, `mp`, `hp`, or `dmg`. Leave it empty for a graded card. |
| `Finish` | Such as `Foil`. Normal if you leave it out. |
| `Language` | English if you leave it out |
| `Price` | Needed for cards that are new |
| `Grader`, `Grade`, `Cert Number` | For a graded card, which is always one copy |
| `Set`, `Number`, `SKU`, `Image URL` | Optional. The set and number tell printings apart. |

## Redirects

```csv
Redirect from,Redirect to
/old-mug,/products/enamel-mug
```

See [Keeping old links working](redirects.md) for what you can write here.

## Store credit

```csv
Name,Email,Phone,Balance
Sam Rivera,sam@example.com,260-555-0102,45.50
```

Only `Balance` is required, and a way to know the customer. See [Moving balances](store-credit.md#moving-balances-from-another-system).

## Points

```csv
Name,Email,Phone,Points,Birthday
Sam Rivera,sam@example.com,260-555-0102,450,1990-12-31
```

Only `Points` is required, and a way to know the customer. See [Moving points](rewards.md#moving-points-from-another-system).

## Blog posts and pages

```csv
Handle,Title,Author,Body HTML,Summary HTML,Tags,Published,Published At,Image Src,Image Alt Text
summer-sale,Summer sale,Sam,<p>Everything must go.</p>,Up to half off.,"news, sales",TRUE,2026-06-01 09:00:00 +0000,https://old.example.com/sale.jpg,A full shelf
```

| Column | |
| :-- | :-- |
| `Title`, `Body HTML` | Required. Slate removes scripts and styles from the text. |
| `Handle` | The end of the address. Made from the title if you leave it out. Importing the same handle again updates it. |
| `Published` | `TRUE` publishes it. Otherwise it is a draft. |
| `Published At` | When it was published, or when it will be. Now if you leave it out. |
| `Author`, `Summary HTML`, `Tags`, `Image Src`, `Image Alt Text` | Optional |
| `Metafield: title_tag`, `Metafield: description_tag` | The title and description for search engines |
| `Metafield: event.date` | Makes a blog post an [event](events.md#bring-your-events-from-shopify) that starts then, such as `2026-06-01T18:00:00-04:00` |
| `Metafield: event.end`, `Metafield: event.location` | When the event ends, and its place |

Pages have the same columns. Choose **Blog posts** or **Pages** for the kind, or use `./slate import:shopify posts posts.csv` and `pages`. See [Pages and your blog](website.md).

## When there are thousands, or they change every day

Write a script for the [admin API](admin-api.md), which can create and change products and stock. To keep another system connected for good, write a [connector](connectors.md).
