# Trying Slate

This gives you a demo store on your own computer, with an admin, a shop, a few products, delivery and tax rates, a discount code, and test payments. You can place an order as a customer, then send it as the shop.

You need [Docker](https://docs.docker.com/get-started/get-docker/) and [Git](https://git-scm.com/downloads), and you'll type a few commands in a terminal. On Windows, use Git Bash, which comes with Git.

## Starting the demo

1. Get Slate and build it. The first time takes a few minutes, most of it downloading.

   ```shell
   git clone https://github.com/Hudsonville-Digital-Foundry/slate-commerce.git
   cd slate-commerce
   cp .env.example .env
   docker compose build
   ```

2. Make a key for your store, and save it in `.env`:

   ```shell
   echo "APP_KEY=$(docker compose run --rm --no-deps slate key:generate --show)" >> .env
   ```

3. Start Slate, and fill it with the demo's products:

   ```shell
   docker compose up -d
   docker compose exec slate ./slate db:seed demo
   ```

4. Build the shop and put it online:

   ```shell
   docker compose run --rm shop
   ```

The shop is at <http://localhost:8000>. The admin is at <http://localhost:8000/admin>, where you sign in as `owner@example.com` with the password `password`.

> [!WARNING]
> The demo password is public. Keep the demo store on your own computer. For a store that others can reach, follow [Installing Slate](install.md) and leave out the demo data.

## Placing an order

1. In the shop, add something to the cart and go to the checkout.
2. Enter any address. One in Michigan, with the state `MI` and the country `US`, shows the demo's sales tax.
3. Try the code `WELCOME10`, then continue to the payment and choose **Pay**. No money is taken.
4. In the admin, open **Orders**, then your order. Send the items, or refund it.

## Things to try next

- **Change a price or add a product** in the admin. A product's page shows its new price and stock right away. For a new product, build the shop again with `docker compose run --rm shop`.
- **Open Modules** and look at the tab for your kind of shop. Trade-ins, repairs, consignment, singles, and wholesale each have a switch.
- **Make the shop your own.** It's the [Astro starter](../templates/astro) from this repository. Change its words and colors, then build it again.
- **Connect a test account** at Stripe, eBay, or another service, and [tell us how it went](help-test.md).

## If something goes wrong

- **Docker says that it can't connect to the daemon.** Docker isn't running. Open Docker Desktop, wait until it has started, and try again.
- **Port 8000 is already in use.** Stop the other program that uses it, then run `docker compose up -d` again.
- **You see a placeholder where the shop should be.** Run step 4 again, and look for "is live" at the end.

For anything else, `docker compose logs slate` shows what Slate is saying, and you can [ask on GitHub](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/issues).

## Starting over

This stops the demo and deletes its data:

```shell
docker compose down --volumes
```
