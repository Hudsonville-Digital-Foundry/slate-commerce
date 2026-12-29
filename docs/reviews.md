# Product reviews

Shoppers give a product one to five stars, and can add a title and a few words. The shop shows a review after you publish it.

## Who can write one

- Anyone who is [signed in to your shop](customers.md#accounts), on the product's page.
- Anyone who ordered online, on the page of their order, once you sent something. They don't need to sign in, and it works with every storefront.

Each customer has one review of a product. If they write another, it replaces the first and waits for you again.

A review says **Verified buyer** when the customer had already paid for that product in your store when they wrote it.

## Reading and publishing

New reviews wait under **Products**, then **Reviews**, and **Home** says how many there are. For each one you can:

| | |
| :-- | :-- |
| **Publish** | Shows it in the shop, and counts its stars |
| **Reject** | Keeps it out of the shop. You can still publish it later. |
| **Take down** | Removes a published one from the shop |
| **Reply** | Shows your answer below the review |
| **Delete** | Removes it for good |

Publish the critical ones too. Hiding reviews because they are negative misleads shoppers, and in many countries it is against the law. Reject spam, insults, and reviews of something else.

To get more of them, switch on **Review requests** under [**Marketing**](marketing.md#automatic-emails). It asks customers some time after their order was sent.

You can't change what a customer wrote.

## Where they appear

The [Astro starter](../templates/astro) shows stars in its product lists, reviews on product pages, and tells search engines the rating. Its pages are built ahead of time, so the stars and what search engines read change when you build the site again. The list of reviews is always current.

The [WordPress plugin](wordpress.md#accounts-and-reviews) shows the same. What you publish appears there within five minutes, and sooner in the list of reviews.

Other storefronts read them from the [storefront API](storefront-api.md#reviews).

## Moving reviews

The [WooCommerce import](woocommerce.md) brings the reviews that your old store shows. There is no import from review apps on Shopify.
