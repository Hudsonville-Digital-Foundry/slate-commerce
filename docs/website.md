# Pages and your blog

Write the pages and blog posts of your site in the admin under **Website**. Your site gets them from Slate, the same way it gets your products, so one place has all of your content. Owners and managers can write and publish.

- **Pages** are texts that stay, such as who you are, how you ship, and how returns work.
- **Blog posts** have a date, an author, and tags.
- **Events** have a date and a place, and tickets if you want them. [Events and tickets](events.md) is about those.
- **Guides** are the [repair guides](repair-guides.md#share-a-guide-with-your-customers) that you share with your customers.

The other tabs under **Website** are about the site itself:

- **Redirects** [keep old links working](redirects.md).
- **Branding** is [the look of your checkout](#branding-your-checkout) and the other pages Slate hosts.
- **Emails** is [how your emails look](emails.md#how-they-look), and what they say.
- **Settings** has the address of your product pages, and whether shoppers see [how many are left](inventory.md#showing-shoppers-how-many-are-left).
- **Site files** is where owners [put a new version of the site online](hosting.md).

With [several stores](stores.md), each one has its own pages, posts, branding, and settings.

## Write one

Choose **Write a post** or **Add a page**. The text can have headings, lists, links, quotes, tables, pictures, and videos from YouTube or Vimeo. You can paste text from another website or a document: Slate keeps its structure and leaves out its fonts, colors, and scripts.

- **Summary** is what the blog shows in its list of posts.
- **Picture** goes above the text, in the list of posts, and with links that people share.
- **Search engines** has a title and a description for search results, and the handle.
- The **handle** is the end of the address, such as `/blog/summer-sale`. If you change it once people can see the page, Slate adds a [redirect](redirects.md) from the old address.

## Drafts, publishing, and scheduling

**Save draft** is only for your staff. Nobody else can see a draft, and your site can't get it from Slate.

**Publish** shows it to everyone. If you choose a date and time in the future, it is scheduled and becomes public by itself. An earlier date is fine too, such as for a post from your old site.

When you change something that is public and choose **Save draft**, your site keeps showing what you published before. **Publish changes** replaces it.

**Take offline** makes it a draft again. **Delete** removes it for good.

## Tell people about it

You wrote it, so now somebody should read it. Once a post, an event, or a guide is published or scheduled, the card **Tell people about it** saves you from typing it all again:

- **Draft an email** makes a [campaign](marketing.md#campaigns) with the title, the picture, the first lines, and a button that leads to your site. You choose who gets it. As with every campaign, only people who agreed to marketing emails do.
- **Draft a social post** makes a [post](social-media.md) with the text, the link, and the picture, for all of the accounts that you connected. If you scheduled what you wrote, the post suggests the same time.

For an event, both also say when and where it is, and what a ticket costs. For one that repeats, that's the next date.

They're only drafts. Nothing goes out until you send it, so read it over and make it sound like you. The draft uses what you published, and it doesn't change along if you edit the page afterward. Have a look at the link too: it points to `/blog`, `/events`, or `/guides` on your site, and if yours uses other addresses, you'll have to change it.

## Branding your checkout

Your site looks the way you built it. The checkout doesn't live there, though. Slate hosts it, along with the [account page](customers.md#where-customers-find-their-account), the pages for orders, repairs, tickets, and subscriptions, and the ones where people confirm or stop your emails. Under **Website**, then **Branding**, you can make all of those look like the shop your customer just came from.

1. Upload your **Logo**. An SVG stays sharp on every screen, but PNG, JPG, and WebP work too. Without a logo, customers see your store's name.
2. Upload a **Tab icon**, which is the small picture in the browser's tab.
3. Pick your **Colors**, or paste the codes from your site, such as `#ffefce`.
4. Upload the **Fonts** your site uses. If they come from [Google Fonts](https://fonts.google.com), download the family there and choose the TTF file from it. When there's one with "VariableFont" in its name, take that one, because it has every weight. Files can be up to 2 MB, and a WOFF2 file loads the fastest. Make sure your license lets you use the font on a website.
5. Choose the **Corners** of buttons, fields, and boxes.

The preview changes along while you try things. Nobody else sees it until you choose **Save**.

You only pick four colors, and Slate works out the rest, such as borders and the words on your buttons. It also makes sure people can read everything. If your text is too light for your page, Slate makes it a bit darker, and tells you which color it used instead.

Without colors or a logo of your own, these pages are light or dark depending on how your customer's phone or computer is set. Once you have either one, everybody sees the colors you picked.

You don't have to keep "Runs on Slate" at the bottom. It helps other shops find us, but it's your checkout.

Your [emails](emails.md#how-they-look) have the same logo, colors, and fonts.

**The page where people pay** keeps its own look. It belongs to Stripe, PayPal, or Square. What you can change there is up to them. In Stripe, look for **Branding** in the settings, where you can add your logo and colors.

## On your site

The [Astro starter](../templates/astro) has a blog at `/blog`, guides at `/guides`, and a link to each page at the bottom. It is a static site, so build it again to show something new. To do that by itself, point a [webhook](webhooks.md) for `article.published` and `article.unpublished` at your build service. On GitHub, [build it every night](deploying-from-github.md#show-new-products-and-posts) instead. Slate also sends it when the time of a scheduled post comes.

On a site of your own, use `slate.posts`, `slate.pages`, and `slate.guides` of the [SDK](../packages/storefront), or [the storefront API](storefront-api.md#posts-pages-and-guides). The [WordPress plugin](wordpress.md#posts-events-and-guides) shows posts, events, and guides. It leaves out pages, because WordPress is good at those itself.

## Bring your posts and pages

Shopify has no export for blog posts and pages. [Matrixify](https://matrixify.app), an app for Shopify, makes a CSV file of each that Slate can [import](csv-files.md#blog-posts-and-pages). From other systems, make a file with the same columns.
