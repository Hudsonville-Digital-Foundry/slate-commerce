# Astro starter for Slate

A static shop with a home page, collections, product pages, a cart and a 404 page. Checkout is Slate's.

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

[Building a storefront](../../docs/storefronts.md) lists the other ways to deploy.

Pages are built ahead of time, so build again after you add products. Prices and stock on a product page are refreshed in the browser. To use the starter outside this repository, copy the folder and change the path of `@slate-commerce/storefront` in `package.json`.
