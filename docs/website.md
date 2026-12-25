# Pages and your blog

Write the pages and blog posts of your site in the admin under **Website**. Your site gets them from Slate, the same way it gets your products, so one place has all of your content. Owners and managers can write and publish.

- **Pages** are texts that stay, such as who you are, how you ship, and how returns work.
- **Blog posts** have a date, an author, and tags.
- **Events** have a date and a place, and tickets if you want them. [Events and tickets](events.md) is about those.

With [several stores](stores.md), each one has its own pages and posts.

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

## On your site

The [Astro starter](../templates/astro) has a blog at `/blog`, and a link to each page at the bottom. It is a static site, so build it again to show something new. To do that by itself, point a [webhook](webhooks.md) for `article.published` and `article.unpublished` at your build service. Slate also sends it when the time of a scheduled post comes.

On a site of your own, use `slate.posts` and `slate.pages` of the [SDK](../packages/storefront), or [the storefront API](storefront-api.md#posts-and-pages). The [WordPress plugin](wordpress.md) doesn't show them, because WordPress has pages and posts of its own.

## Bring your posts and pages

Shopify has no export for blog posts and pages. [Matrixify](https://matrixify.app), an app for Shopify, makes a CSV file of each that Slate can [import](csv-files.md#blog-posts-and-pages). From other systems, make a file with the same columns.
