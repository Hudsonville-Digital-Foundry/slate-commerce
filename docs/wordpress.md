# Selling on WordPress

The Slate plugin shows your products on a WordPress site, with your own theme. WordPress keeps your pages, posts, and design. Slate keeps the products, stock, and orders, and hosts the checkout. If you write posts, events, or repair guides in Slate, the plugin can show those too.

You need WordPress 6.4 or later and a Slate store that shoppers can reach, such as `https://store.example.com`. Slate can't run inside WordPress hosting, so it needs [its own server or place on one](install.md). When your site uses HTTPS, the store has to as well.

> [!NOTE]
> The plugin is new. It was tested with WordPress's own block themes and a small classic theme, not yet with popular themes, page builders, caching plugins, or SEO plugins.

## Setting it up

1. Download `slate-commerce.zip` from the version of Slate that you run, on [the releases page](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/releases). In WordPress, open **Plugins**, **Add New**, **Upload Plugin**, and activate it.
2. Open **Settings**, **Slate**, and enter the address of your store.
3. In Slate's admin under **Settings**, then **Stores**, edit your store and enter your WordPress site as the **Address of the site**, so that the checkout and emails link back to it.

The plugin adds six pages:

| Page | What it does |
| :-- | :-- |
| Shop | Lists your products, with search and sorting |
| Cart | Shows the cart and leads to the checkout |
| Your account | Lets customers [sign in](customers.md#accounts), and shows their orders, repairs, rewards, store credit, addresses, and reviews |
| Product | Shows every product with its [reviews](reviews.md), at addresses such as `/product/stoneware-mug/` |
| Collection | Shows every collection, at addresses such as `/product-category/kitchen/` |
| Post, event, or guide | Shows each [post, event, and guide](#posts-events-and-guides) from Slate, at addresses such as `/events/game-night/` |

They are normal pages. Add your own text or blocks around the shop, or choose other pages under **Settings**, **Slate**. What you add to the Product page shows with every product. Visitors don't find the last three pages in menus or search.

## Showing products elsewhere

In the block editor, add one of the blocks that start with **Slate**. In the classic editor or a page builder, use a shortcode:

| Shortcode | Shows | Options |
| :-- | :-- | :-- |
| `[slate_products]` | A list of products | `collection`, `tag`, `search`, `sort` (`newest`, `title`, `price`, or `-price`), `limit`, `columns`, `paginate="1"`, `controls="1"` for search and sorting |
| `[slate_product handle="stoneware-mug"]` | One product with its buy button | `title="hide"`, `reviews="show"` for all its reviews, or `reviews="hide"` for no stars either |
| `[slate_collections]` | Links to your collections | `columns` |
| `[slate_events]` | Your next events | `limit`, `columns`, `paginate="1"` |
| `[slate_posts]` | Your latest posts from Slate | `tag`, `limit`, `columns`, `paginate="1"` |
| `[slate_guides]` | The repair guides that you share | `limit`, `columns`, `paginate="1"` |
| `[slate_cart_link]` | A link to the cart with the number of items, for your header | |
| `[slate_cart]` | The cart | |
| `[slate_account_link]` | A link to the customer's account, for your header | |
| `[slate_account]` | The account | |

## Posts, events, and guides

WordPress already has a good blog, so keep using it if you're happy there. What it doesn't have is your [events](events.md) with their tickets, or the [repair guides](repair-guides.md#share-a-guide-with-your-customers) that your staff write in Slate. To show those:

1. Add a page to WordPress, such as **Events**, and put the block **Slate events** on it.
2. Add that page to your menu.

Each event then has a page of its own at `/events/`, with its dates, its place, and links to tickets. Posts are at `/blog/` and guides at `/guides/`. You can change all three under **Settings**, **Slate**.

Your own pages and posts win. If WordPress has something at `/blog/summer-sale/` already, visitors keep seeing that, even when Slate has a post with the same handle.

To edit one, open it in Slate. In WordPress, you'll only find the page **Post, event, or guide**, which shows them all.

## Next to WooCommerce

You can set up Slate while WooCommerce keeps selling. Slate's product and collection addresses start with `slate-` meanwhile, such as `/slate-product/stoneware-mug/`, and search engines are told to skip Slate's pages.

When you deactivate WooCommerce, Slate takes over its addresses. `/product/stoneware-mug/` then shows the product with the handle `stoneware-mug` from Slate, so links and search results keep working for products and collections whose handles match WooCommerce's slugs. The plugin copies the product and category addresses that you set in WooCommerce. WooCommerce's shop, cart, checkout, and account pages lead to Slate's.

For other addresses that changed, such as a product with a new name, add [redirects](redirects.md) in Slate. They work on your WordPress site for pages that don't exist there.

Activate WooCommerce again to go back.

Slate can [import your products from WooCommerce](woocommerce.md), and keeps their slugs as handles.

## Accounts and reviews

Customers sign in to Slate, not to WordPress, so they don't become users of your site. They get a code by email, for which Slate has to [send emails](emails.md#sending-them).

Reviews appear below each product once you [publish them in Slate](reviews.md). To leave them out, edit the Product page, select the block **Slate product**, and set **Reviews** to **Hide**. They have nothing to do with WordPress's comments.

If you used the plugin before it had accounts, or posts and events, it adds the pages for those the next time an administrator opens the dashboard. Put **Your account** in your menu, or add the block **Slate account link** to your header.

## Changes and downtime

Changes in Slate show within five minutes. **Refresh products now** in the settings shows them at once. The browser checks a product's price and stock again when its page opens, and the cart and checkout always use the latest.

If Slate is down, WordPress keeps showing the products it already knows for up to a day. Shoppers can't use the cart until Slate is back.

## Previews

To [preview a product](products.md#previewing-a-product) before shoppers can see it, first tell Slate where your products are: under **Website**, then **Settings**, set **Product page address** to `/product/{handle}`. **Preview** then opens the product on your WordPress site, in your own theme. The plugin never keeps a preview, so you always see what you saved last.

## Search engines

Product pages have a title, description, canonical address, preview for social media, and structured data with price, stock, and rating. Events have structured data too, with their next date and place. Products, collections, posts, events, and guides are in WordPress's own sitemap at `/wp-sitemap.xml`. The plugin passes the title, description, and address to Yoast SEO and Rank Math, but their sitemaps don't list what comes from Slate.

For your [product feeds](google-shopping.md), set **Product page address** to `/product/{handle}`.
