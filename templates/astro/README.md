# Astro starter for Slate

A static shop with a home page, collections, product pages with reviews, a blog, your events, your guides, the pages you write in Slate, a cart, an account page, and a 404 page. Checkout is Slate's.

To make it yours, change the words on the home page in `src/config.ts` and the colors at the top of `src/styles/global.css`. They start out as Slate's own palette, so the shop matches the checkout. It follows the visitor's light or dark setting.

```shell
npm install --prefix ../../packages/storefront   # builds the SDK, once
npm install
cp .env.example .env
npm run dev
```

Slate has to be running at `SLATE_URL`. For `npm run dev`, also set `PUBLIC_SLATE_URL` to the same address.

To put the shop on your Slate server, leave `PUBLIC_SLATE_URL` empty, then:

```shell
npm run build
cd ../.. && go run . site:deploy templates/astro/dist
```

Once your shop has a repository of its own on GitHub, `.github/workflows/deploy.yml` does this each time you push. [Deploying from GitHub](../../docs/deploying-from-github.md) says what it needs. [Hosting your storefront](../../docs/hosting.md#deploying) lists the other ways.

Pages are built ahead of time, so build again after you add products. Prices, stock, and reviews on a product page are refreshed in the browser. The stars in product lists aren't. Dates of events disappear by themselves once they're over, but new ones need a build.

`/preview` shows staff a product that isn't on sale yet, when they choose **Preview** in Slate. It gets the product in the browser, so you don't have to build for it. If you change the product page, change `src/components/ProductDetail.astro`, which both pages use. Pictures and bundles also have a version for the preview in `src/lib/preview.ts`.

The account page emails shoppers a code. On a test installation, the code is in Slate's log. To use the starter outside this repository, copy the folder and change the path of `@slate-commerce/storefront` in `package.json`.
