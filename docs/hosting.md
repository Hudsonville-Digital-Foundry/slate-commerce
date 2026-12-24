# Hosting your storefront

Your [storefront](storefronts.md) can live on your Slate server, or anywhere else.

With [several stores](stores.md), each has a site of its own.

## Letting Slate host it

Slate serves a static site at `/`, next to the admin and checkout. The site has to be finished files, such as the `dist` folder of an Astro build. A site that needs a server of its own, such as Next.js with server rendering, has to be [hosted somewhere else](#hosting-it-somewhere-else).

> [!WARNING]
> Only deploy sites you trust. Their scripts run at the same address as your admin.

### Deploying

- In the admin under **Site**, upload a zip of the build.
- On the server, run `./slate site:deploy dist`. With an installed release, the folder has to be [in the container](commands.md#files-on-your-server).
- From anywhere, such as a build server, send the zip with an [API key](admin-api.md#keys) that has the `write_site` scope:

  ```shell
  cd dist && zip -qr ../site.zip . && cd ..
  curl --fail -H "Authorization: Bearer $SLATE_KEY" -F site=@site.zip https://shop.example.com/api/admin/site/releases
  ```

A site can have up to 20,000 files and 1 GB. Files and folders whose names start with a dot are left out, except `.well-known`.

### Going back

A release goes live all at once. Slate keeps the last ten besides the live one. Under **Site**, choose **Make live** to go back to one, or **Take offline** to show no site at all.

### Addresses

`/products/mug` shows `products/mug`, `products/mug/index.html`, or `products/mug.html`, whichever your build has. A `404.html` is shown for missing pages, after Slate has looked for a [redirect](redirects.md).

The addresses `/admin`, `/api`, `/checkout`, `/login`, `/storage`, `/build`, and `/feeds` belong to Slate.

### Showing new products

A static site has to be built again to show new products. Prices and stock don't need that if the site reads them in the browser, as the [Astro starter](../templates/astro) does. To rebuild when products change, point a [webhook](webhooks.md) for `product.created`, `product.updated`, `product.deleted`, `article.published`, and `article.unpublished` at your build service.

## Hosting it somewhere else

1. Set `STOREFRONT_URL` in [Slate's settings](configuration.md) to the site's address, so that the checkout, emails, and the Google feed link there.
2. Give the site Slate's address. With the SDK:

   ```ts
   createClient({ url: 'https://shop.example.com' });
   ```

3. Send visitors of old addresses on. When your site has no page for an address, ask Slate for its [redirect](redirects.md). In Next.js, for example, a catch-all page can do it:

   ```ts
   const to = await slate.redirects.find('/product/stoneware-mug');

   if (to) permanentRedirect(to);
   notFound();
   ```

   Do this on the server if you can, because search engines may not follow a redirect that runs in the browser. The Astro starter is a static site, so when you host it elsewhere its 404 page asks in the browser.

Browsers may call the storefront API from any address, so there is nothing to allow first.
