# Keeping old links working

When you move to Slate, links, bookmarks, and search results still lead to the addresses of your old store. A redirect sends those visitors to the right page and tells search engines that the page has moved for good. Manage them in the admin under **Website**, then **Redirects**.

A redirect only works for an address where your site has no page. A page that exists always wins.

## Moving to Slate

**Coming from another platform?** adds the redirects that most stores need, for a site that uses the addresses of the [Astro starter](../templates/astro):

| From | Old address | New address |
| :-- | :-- | :-- |
| Shopify | `/collections/*/products/*` | `/products/*` |
| Shopify | `/collections`, `/collections/all` | `/` |
| Shopify | `/blogs/*` | `/blog` |
| Shopify | `/blogs/*/*` | `/blog/*` |
| WooCommerce | `/product/*` | `/products/*` |
| WooCommerce | `/product-category/*`, also with categories in between | `/collections/*` |
| WooCommerce | `/shop` | `/` |

They rely on products and collections having the same handles as before, which Slate's importers for [Shopify](shopify.md) and [WooCommerce](woocommerce.md) take care of. Your other pages, such as `/pages/about`, need redirects of their own if their addresses changed. When you change the handle of a [page or post](website.md) in Slate, it adds the redirect itself.

With the [WordPress plugin](wordpress.md), skip the WooCommerce ones: the plugin keeps WooCommerce's addresses.

The redirects you already have in Shopify can come along. In Shopify, export them under **Content**, **Menus**, **View URL redirects**. In Slate, choose **Redirects** under **Import**, or run `./slate import:shopify redirects redirects.csv`. Any other CSV file with the columns `Redirect from` and `Redirect to` works too.

## Writing a redirect

- **Old address:** the part after your domain, such as `/product/blue-mug`. Capitals and a `/` at the end make no difference. Leave out anything from a `?` on.
- **New address:** a path on your site, or a full address on another one.
- **`*`** stands for a part that can be anything. In the new address it becomes what it stood for. A `*` at the end of the old address also stands for everything below it, so `/blog/*` to `https://blog.example.com/*` moves a whole blog. When the new address has fewer, it gets the last ones.

An exact address goes before one with a `*`, and a longer one before a shorter one. What follows a `?`, such as a campaign's `utm_source`, is passed on to the new address.

Browsers remember a redirect for up to an hour, so a change can take that long to show for someone who has already used it.

## Where they work

| Your site | |
| :-- | :-- |
| [Hosted by Slate](hosting.md#letting-slate-host-it) | Always. Addresses that belong to Slate itself, such as `/checkout`, can't be redirected. |
| WordPress with the plugin | Always, except while WooCommerce is active |
| A site you host yourself | When it [asks Slate](hosting.md#hosting-it-somewhere-else) |

Your domain has to lead to the new site. If your new store has another domain, also point the old one at it.
