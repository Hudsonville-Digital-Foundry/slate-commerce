# Slate for WordPress

A plugin that sells a Slate store's products on a WordPress site, and shows its posts, events, and guides. [Selling on WordPress](../../docs/wordpress.md) says how to use it.

- `slate-commerce/` is the plugin. WordPress renders the product pages, so search engines see them.
- `src/shop.ts` runs in the shopper's browser: it picks variants, keeps the cart, signs customers in and sends reviews, with the [JavaScript SDK](../storefront). `npm run build` puts it in the plugin.
- `tests/` tries the plugin in a real WordPress.

## Working on it

You need Docker, Node 22 and a [demo store](../../docs/trying-slate.md) at <http://localhost:8000>.

```shell
npm install --prefix ../storefront
npm install
npm run build
npx playwright install chromium
KEEP=1 npm test
```

Set `SLATE_LOG` to a file with the demo store's output, such as from `docker compose logs -f slate > slate.log`, to test signing in too. The code is in there.

`KEEP=1` leaves WordPress running at <http://localhost:8080>, where you sign in as `admin` with the password `password`. Changes to the PHP files show at once.

`./zip.sh` makes the zip to install elsewhere. Each release of Slate has one too.
