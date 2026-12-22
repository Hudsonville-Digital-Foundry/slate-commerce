# Slate

Slate is a self-hosted, open-source commerce engine. It aims to feel familiar to merchants who have used Shopify, while leaving them in control of their server, domain and data.

> [!WARNING]
> Slate is in early development and is not ready for live stores. It only accepts Stripe test keys, and it is built on Laravel Go, which is itself still in beta.

## What it does today

- **Products and stock**: variants, collections, images, several locations, and stock that can't be sold twice.
- **Checkout**: hosted by Slate, with flat shipping rates, fixed tax rates, discount codes and Stripe.
- **Orders**: fulfillment, refunds, cancellation and emails.
- **Selling in person**: products, stock and sales stay in step with [Square](docs/square.md).
- **Google Shopping**: a product feed that Google Merchant Center fetches.
- **Moving from Shopify**: imports [CSV exports](docs/shopify.md) of products, stock, customers and orders.
- **Your own storefront**: a [JavaScript SDK](packages/storefront), an [Astro starter](templates/astro), and a built-in web server for static sites.
- **Modules**: payment services, sales channels, shipping and tax plug in through [one small interface](docs/modules.md).

One installation runs one store.

## Try it

You need Docker.

```shell
git clone https://github.com/Hudsonville-Digital-Foundry/slate-commerce.git
cd slate-commerce
cp .env.example .env
docker compose build
docker compose run --rm --no-deps slate key:generate --show   # put this in .env as APP_KEY
docker compose up -d
docker compose exec slate ./slate db:seed demo
```

Open <http://localhost:8000/admin> and sign in as `owner@example.com` with the password `password`. The demo store has products and test payments, so you can go through a whole order. To see a shop, build the [Astro starter](templates/astro).

To run a real installation, read [Installing Slate](docs/install.md).

## Documentation

- [Installing Slate](docs/install.md)
- [Moving from Shopify](docs/shopify.md)
- [Selling with Square](docs/square.md)
- [Building a storefront](docs/storefronts.md)
- [APIs and webhooks](docs/api.md)
- [Writing a module](docs/modules.md)
- [Testing a deployed store](docs/e2e.md)

## Working on Slate

You need Go 1.27, Node 22 and PostgreSQL 16 or later.

```shell
cp .env.example .env            # then set DATABASE_URL
npm install
npm install --prefix packages/storefront
go run . key:generate
go run . migrate --seed         # with the demo store
npm run dev                     # http://localhost:8000
```

Before you open a pull request:

```shell
gofmt -l . && go vet ./... && go test ./...
npm run types:check && npm run check
npm test --prefix packages/storefront
```

`go test` uses the database in `DATABASE_URL` and undoes its changes. If you change `openapi/storefront.yaml`, run `npm run generate --prefix packages/storefront` too.

## License

Slate is licensed under the [Apache License 2.0](LICENSE).
