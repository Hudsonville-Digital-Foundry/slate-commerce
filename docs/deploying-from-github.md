# Deploying from GitHub

If your storefront's code is on GitHub, you never have to zip and upload it yourself. Push a change, and GitHub builds the site, runs your tests, and sends the finished files to your Slate server. If the build or a test fails, nothing is sent, and shoppers keep seeing the site you had.

This is for a static site that [Slate hosts](hosting.md#letting-slate-host-it). GitHub has to be able to reach your store from the internet, both to read your products and to send the site.

## Set it up

1. In the admin under **System**, then **API and webhooks**, choose **Add API key**. Call it GitHub, tick only `write_site`, and copy the key. Only owners can do this, and you see the key once.
2. In your repository on GitHub, open **Settings**, then **Secrets and variables**, then **Actions**. Under **Secrets**, add one called `SLATE_KEY` with the key in it.
3. On the **Variables** tab next to it, add one called `SLATE_URL` with the address of your store, such as `https://shop.example.com`. It's the address that your admin is on.
4. Add this file to your repository as `.github/workflows/deploy.yml`. The [Astro starter](../templates/astro) already has it.

   ```yaml
   name: Deploy

   on:
     push:
       branches: [main]
     schedule:
       - cron: '0 8 * * *'
     workflow_dispatch:

   permissions:
     contents: read

   concurrency: deploy

   jobs:
     deploy:
       runs-on: ubuntu-latest
       env:
         SLATE_URL: ${{ vars.SLATE_URL }}
       steps:
         - uses: actions/checkout@v7
         - uses: actions/setup-node@v7
           with:
             node-version: 22
         - run: npm ci
         - run: npm test --if-present
         - run: npm run build
         - uses: Hudsonville-Digital-Foundry/slate-commerce/packages/deploy-action@v0.1.0-beta.11
           with:
             url: ${{ vars.SLATE_URL }}
             key: ${{ secrets.SLATE_KEY }}
   ```

5. Push it to `main`, and watch it run under **Actions**.

Does your build make a folder that isn't called `dist`? Add `folder: build` below `key`, with the name of yours.

> [!WARNING]
> The site runs at the same address as your admin. Anyone who can push to `main` can change it, so only let people you trust do that.

## See what's live

In the admin under **Website**, then **Site files**, each release shows the title and number of the commit it was built from, and the name of the key that sent it. If a change turns out to be a bad idea, choose **Make live** next to an earlier release. That works right away, without another build.

The next push or nightly build puts the newest code online again, so undo the change in your repository too.

## Show new products and posts

A static site only knows the products and posts that were there when it was built. The workflow above builds it again every night at 8:00 UTC, which you can change in the `cron` line. When something can't wait, open **Actions** on GitHub, then **Deploy**, and choose **Run workflow**.

In a public repository, GitHub stops nightly runs after 60 days without any activity. It emails you first, and you can switch them on again under **Actions**.

A [webhook](webhooks.md) from Slate can't start a GitHub workflow directly, because GitHub wants a sign-in and a message of its own format. A small service in between can pass it on.

## GitLab and other services

Anything that can run a few commands can deploy your site. Build it, then send a zip with the same kind of key:

```shell
cd dist && zip -qr ../site.zip . && cd ..
curl --fail-with-body -H "Authorization: Bearer $SLATE_KEY" -F site=@site.zip \
  --form-string "note=Bigger pictures (a1b2c3d)" "$SLATE_URL/api/admin/site/releases"
```

The `note` is up to you. The admin shows it next to the release, and you can leave it out.

In GitLab, add `SLATE_URL` and `SLATE_KEY` as CI/CD variables, with the key masked, and use this `.gitlab-ci.yml`:

```yaml
deploy:
  image: node:22
  rules:
    - if: $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH
  resource_group: deploy
  script:
    - apt-get update -q && apt-get install -qy zip
    - npm ci
    - npm test --if-present
    - npm run build
    - cd dist && zip -qr ../site.zip . && cd ..
    - >
      curl --fail-with-body -H "Authorization: Bearer $SLATE_KEY" -F site=@site.zip
      --form-string "note=$CI_COMMIT_TITLE ($CI_COMMIT_SHORT_SHA)" "$SLATE_URL/api/admin/site/releases"
```

## If it doesn't work

| GitHub says | What to do |
| :-- | :-- |
| There is no API key | Check that the secret is called `SLATE_KEY`, and that it's in this repository. |
| Slate answered with 401 | The key was deleted, or a part of it is missing. Make a new one. |
| Slate answered with 403 | The key doesn't have the `write_site` scope. If it has, a service in front of your server, such as Cloudflare, may be blocking GitHub. |
| Slate answered with 413 | The site is too large to send at once. Slate takes a zip of up to 255 MB, but Cloudflare's free plan stops at 100 MB. |
| Slate didn't answer | GitHub can't reach your server. A server at home or in a private network needs a [public address](self-hosting.md), or a [runner of your own](https://docs.github.com/en/actions/concepts/runners/self-hosted-runners) next to it. |

With [several stores](stores.md), a site goes live in the store whose address you send it to. Give each site its own repository, with that store's address in `SLATE_URL`.
