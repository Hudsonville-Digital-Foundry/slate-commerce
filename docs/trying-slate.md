# Trying Slate

This gives you a demo store on your own computer, with products, delivery and tax rates, a discount code, and test payments, so you can go through a whole order. You need Docker and Git.

```shell
git clone https://github.com/Hudsonville-Digital-Foundry/slate-commerce.git
cd slate-commerce
cp .env.example .env
docker compose build
docker compose run --rm --no-deps slate key:generate --show
```

The last command shows a key. Put it in `.env` as `APP_KEY`, then start the store and fill it:

```shell
docker compose up -d
docker compose exec slate ./slate db:seed demo
```

Open <http://localhost:8000/admin> and sign in as `owner@example.com` with the password `password`.

> [!WARNING]
> The demo password is public. Keep the demo store on your own computer. For a store that others can reach, follow [Installing Slate](install.md) and leave out the demo data.

## Placing an order

The demo has no shop until you build one. With Node 22 or later, build the [Astro starter](../templates/astro) and deploy it. In the `slate-commerce` folder:

```shell
npm install --prefix packages/storefront
cd templates/astro
npm install
cp .env.example .env
npm run build
cd dist && zip -qr ../site.zip . && cd ..
```

In the admin, open **Site** and upload `site.zip`. The shop is now at <http://localhost:8000>.

1. Add something to the cart and go to the checkout.
2. Enter any address. One in Michigan (`MI`, `US`) shows the demo's sales tax.
3. Try the code `WELCOME10`, then continue to the payment and choose **Pay**. No money is taken.
4. In the admin, open **Orders**, then your order. Send the items, or refund it.

## Starting over

This stops the demo and deletes its data:

```shell
docker compose down --volumes
```
