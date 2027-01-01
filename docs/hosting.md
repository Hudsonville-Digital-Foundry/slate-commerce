# Hosting your storefront

Your [storefront](storefronts.md) can live on your Slate server, or anywhere else.

With [several stores](stores.md), each has a site of its own.

## Letting Slate host it

Slate serves a static site at `/`, next to the admin and checkout. The site has to be finished files, such as the `dist` folder of an Astro build. A site that needs a server of its own, such as Next.js with server rendering, can [run next to Slate](#running-it-next-to-slate) or be [hosted somewhere else](#hosting-it-somewhere-else).

> [!WARNING]
> Only deploy sites you trust. Their scripts run at the same address as your admin.

### Deploying

- In the admin under **Website**, then **Site files**, upload a zip of the build.
- From GitHub, each time you push a change: [Deploying from GitHub](deploying-from-github.md) has the workflow.
- On the server, run `./slate site:deploy dist`. With an installed release, the folder has to be [in the container](commands.md#files-on-your-server).
- From anywhere else, such as GitLab or a build server, send the zip with an [API key](admin-api.md#keys) that has the `write_site` scope:

  ```shell
  cd dist && zip -qr ../site.zip . && cd ..
  curl --fail -H "Authorization: Bearer $SLATE_KEY" -F site=@site.zip https://shop.example.com/api/admin/site/releases
  ```

A site can have up to 20,000 files and 1 GB. Files and folders whose names start with a dot are left out, except `.well-known`.

### Going back

A release goes live all at once. Slate keeps the last ten besides the live one. Under **Website**, then **Site files**, choose **Make live** to go back to one, or **Take offline** to show no site at all.

### Addresses

`/products/mug` shows `products/mug`, `products/mug/index.html`, or `products/mug.html`, whichever your build has. A `404.html` is shown for missing pages, after Slate has looked for a [redirect](redirects.md).

The addresses `/admin`, `/api`, `/checkout`, `/login`, `/storage`, `/build`, and `/feeds` belong to Slate.

### Showing new products

A static site has to be built again to show new products. Prices and stock don't need that if the site reads them in the browser, as the [Astro starter](../templates/astro) does. To rebuild when products change, point a [webhook](webhooks.md) for `product.created`, `product.updated`, `product.deleted`, `article.published`, and `article.unpublished` at your build service. GitHub can [build it every night](deploying-from-github.md#show-new-products-and-posts) instead.

## Running it next to Slate

Some sites build their pages when someone asks for them, such as an Astro or Next.js site with server rendering. That's the way to go when you have tens of thousands of products, or when you don't want to rebuild the site for every new one. You can run such a site on your Slate server, in a container of its own. Shoppers get one address for everything: Slate answers its [own addresses](#addresses) and asks your site for the rest.

You need a container image of your site. These steps use one called `ghcr.io/example/storefront` that listens on port 4321.

1. In the `slate` folder on your server, add the site to `compose.override.yaml`, or make that file if there isn't one:

   ```yaml
   services:
     storefront:
       image: ghcr.io/example/storefront:latest
       restart: unless-stopped
       environment:
         SLATE_URL: http://slate:8000
         SLATE_HOST: shop.example.com
   ```

2. Tell Slate where it is, in `.env`:

   ```shell
   STOREFRONT_SERVER=http://storefront:4321
   ```

3. Start both:

   ```shell
   ./slate start && ./slate restart
   ```

To put a new version of the site online later, run `docker compose pull storefront && docker compose up -d storefront` in the same folder. Shoppers see a page that says "Back in a moment" for the second or two that this takes. Updates of Slate leave the site alone.

### What your site has to do

- Read products from `http://slate:8000`, which is Slate from the inside, and say which store the request is for and who is visiting. Slate only answers to the store's own address, and it limits how much one visitor can ask for:

  ```ts
  const slate = createClient({
      url: process.env.SLATE_URL,
      headers: { 'X-Forwarded-Host': process.env.SLATE_HOST, 'X-Forwarded-For': visitor },
  });
  ```

  Your site gets the visitor's address in `X-Forwarded-For`, so pass that on.
- In the browser, use `createClient()` without an address, because it's the same one.
- Answer with 404 for pages it doesn't have. Slate then looks for a [redirect](redirects.md) before the shopper sees anything.

Slate only passes on requests that read a page, so a form on your site has to send its data to Slate's API. Cookies that sign your staff in to Slate aren't passed on. Even so, only run a site you trust, because its scripts run at the same address as your admin.

With [several stores](stores.md), only the first one can have a server like this. The others can use a static site, or a site somewhere else.

## Hosting it somewhere else

1. In the admin under **Settings**, then **Stores**, edit your store and fill in the **Address of the site**, so that the checkout, emails, and your product feeds link there. Anyone who opens the front page at Slate's own address is sent there too.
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
