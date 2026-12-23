# Building a storefront

A storefront is any website that uses Slate's [storefront API](api.md). It shows products and keeps a cart, then sends the shopper to the checkout that Slate hosts.

| You want | Use |
| :-- | :-- |
| A shop to start from | The [Astro starter](../templates/astro) |
| Your own site in Astro, Next.js, TanStack Start or anything else in JavaScript | The [SDK](../packages/storefront) |
| A WordPress site | The [plugin](wordpress.md) |
| Another language | The [storefront API](api.md) directly |

## Letting Slate host it

Slate serves a static site at `/`, next to the admin and checkout. Build your site, then deploy it in one of three ways:

- In the admin under **Site**, upload a zip of the build.
- On the server, run `./slate site:deploy dist`.
- From anywhere, such as a build server, send the zip with an API key that has the `write_site` scope:

  ```shell
  cd dist && zip -qr ../site.zip . && cd ..
  curl --fail -H "Authorization: Bearer $SLATE_KEY" -F site=@site.zip https://shop.example.com/api/admin/site/releases
  ```

A release goes live all at once, and you can go back to an earlier one under **Site**. A `404.html` in the build is shown for missing pages. The addresses `/admin`, `/api`, `/checkout`, `/login`, `/storage`, `/build` and `/feeds` belong to Slate.

A static site has to be built again to show new products. Prices and stock don't need that if the site reads them in the browser, as the starter does. To rebuild when products change, point a [webhook](api.md#webhooks) at your build service.

## Hosting it somewhere else

Set `STOREFRONT_URL` in Slate's environment to the site's address, so that links and the Google feed point there. Give the SDK Slate's address:

```ts
createClient({ url: 'https://shop.example.com' });
```

[Redirects](redirects.md) from old addresses need your site's help. When it has no page for an address, ask Slate where it leads now. In Next.js, for example, a catch-all page can do it:

```ts
const to = await slate.redirects.find('/product/stoneware-mug');

if (to) permanentRedirect(to);
notFound();
```

Do this on the server if you can, because search engines may not follow a redirect that runs in the browser. The Astro starter is a static site, so when you host it elsewhere its 404 page asks in the browser.
