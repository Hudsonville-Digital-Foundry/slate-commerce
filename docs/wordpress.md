# Selling on WordPress

The Slate plugin shows your products on a WordPress site, with your own theme. WordPress keeps your pages, posts and design. Slate keeps the products, stock and orders, and hosts the checkout.

You need WordPress 6.4 or later and a Slate store that shoppers can reach, such as `https://store.example.com`. Slate can't run inside WordPress hosting, so it needs [its own server or place on one](install.md). When your site uses HTTPS, the store has to as well.

> [!NOTE]
> The plugin is new. It was tested with WordPress's own block themes and a small classic theme, not yet with popular themes, page builders, caching plugins or SEO plugins.

## Setting it up

1. Download `slate-commerce.zip` from [Slate's latest release](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/releases). In WordPress, open **Plugins**, **Add New**, **Upload Plugin**, and activate it. The first release isn't out yet. Until then, [make the zip yourself](../packages/wordpress).
2. Open **Settings**, **Slate**, and enter the address of your store.
3. In Slate's environment, set `STOREFRONT_URL` to the address of your WordPress site, so that the checkout and emails link back to it.

The plugin adds four pages:

| Page | What it does |
| :-- | :-- |
| Shop | Lists your products, with search and sorting |
| Cart | Shows the cart and leads to the checkout |
| Product | Shows every product, at addresses such as `/product/stoneware-mug/` |
| Collection | Shows every collection, at addresses such as `/product-category/kitchen/` |

They are normal pages. Add your own text or blocks around the shop, or choose other pages under **Settings**, **Slate**. What you add to the Product page shows with every product. Visitors don't find the Product and Collection pages in menus or search.

## Showing products elsewhere

In the block editor, add one of the blocks that start with **Slate**. In the classic editor or a page builder, use a shortcode:

| Shortcode | Shows | Options |
| :-- | :-- | :-- |
| `[slate_products]` | A list of products | `collection`, `tag`, `search`, `sort` (`newest`, `title`, `price` or `-price`), `limit`, `columns`, `paginate="1"`, `controls="1"` for search and sorting |
| `[slate_product handle="stoneware-mug"]` | One product with its buy button | `title="hide"` |
| `[slate_collections]` | Links to your collections | `columns` |
| `[slate_cart_link]` | A link to the cart with the number of items, for your header | |
| `[slate_cart]` | The cart | |

## Next to WooCommerce

You can set up Slate while WooCommerce keeps selling. Slate's product and collection addresses start with `slate-` meanwhile, such as `/slate-product/stoneware-mug/`, and search engines are told to skip Slate's pages.

When you deactivate WooCommerce, Slate takes over its addresses. `/product/stoneware-mug/` then shows the product with the handle `stoneware-mug` from Slate, so links and search results keep working for products and collections whose handles match WooCommerce's slugs. The plugin copies the product and category addresses that you set in WooCommerce. WooCommerce's shop, cart and checkout pages lead to Slate's.

For other addresses that changed, such as a product with a new name, add [redirects](redirects.md) in Slate. They work on your WordPress site for pages that don't exist there.

Activate WooCommerce again to go back.

> [!NOTE]
> Slate can't import from WooCommerce yet, so for now you add the products yourself or [with a CSV file](shopify.md).

## Changes and downtime

Changes in Slate show within five minutes. **Refresh products now** in the settings shows them at once. The browser checks a product's price and stock again when its page opens, and the cart and checkout always use the latest.

If Slate is down, WordPress keeps showing the products it already knows for up to a day. Shoppers can't use the cart until Slate is back.

## Search engines

Product pages have a title, description, canonical address, preview for social media and structured data with price and stock. Products and collections are in WordPress's own sitemap at `/wp-sitemap.xml`. The plugin passes the title, description and address to Yoast SEO and Rank Math, but their sitemaps don't list Slate's products.

For [Google Shopping](google-shopping.md), set **Product page address** to `/product/{handle}`.
