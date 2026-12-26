# Social media

Slate posts on your Facebook pages, Instagram, Threads, and Bluesky at the times you choose. **Social media** under **Marketing** shows your posts on a calendar, next to your [email campaigns](marketing.md#campaigns). Owners and managers can post. Only owners can connect accounts. With [several stores](stores.md#marketing), each has its own calendar and accounts.

> [!WARNING]
> This was tested with simulated versions of these networks, not with real accounts. Start with a single post on each and look at it there.

## Write a post

Choose **New post**, or the plus sign on a day of the calendar.

- **Fill in from a product** takes its link and its first image. It also takes its name, if you haven't written anything yet.
- To tell people about a blog post, an event, or a guide, open it and choose [**Draft a social post**](website.md#tell-people-about-it).
- **Where** lists your accounts. With **Write another text**, one account gets a text of its own, such as a shorter one for Bluesky.
- **Schedule** posts it at the date and time you chose, **Post now** within about 20 seconds. **Save draft** keeps it for later.

Links to your own store get `utm_source` with the name of the network and `utm_medium=social`, so that your analytics can tell where visitors came from.

Until its time comes, **Change it** makes a scheduled post a draft again. Once it is out, change or delete it on the network itself. **Copy** starts a new draft with the same text, link, and images.

## What the networks allow

| | Characters | Images | Links |
| :-- | :-- | :-- | :-- |
| Facebook | 63,206 | 10 | Below the text, or in it if there are images |
| Instagram | 2,200 | 1 to 10, always needed | Left out, because nobody could follow them |
| Threads | 500 | 20 | Below the text, or in it if there are images |
| Bluesky | 300 | 4 | On a card, or in the text if there are images |

Slate sends every image as a JPEG of at most 1440 pixels wide. Instagram takes nothing narrower than 4:5 or wider than 1.91:1, so Slate adds white edges to images outside of that. Animations become still images. Slate can't post videos yet.

Facebook, Instagram, and Threads get your images from your store's address. That only works when your store is on the internet, not on your own computer.

## When something goes wrong

Slate tries five more times over about four hours when a network can't be reached. When a network clearly says no, Slate stops right away. The post then says why, and has a **Try again** button for the accounts where it didn't work. A post that couldn't go out within a day, such as because your server was off, isn't posted by itself anymore.

Slate looks at each account every week, which also keeps sign-ins from expiring. The calendar says so when you have to sign in again.

## Connect Bluesky

1. In Bluesky, open **Settings**, **Privacy and security**, **App passwords**, and add one.
2. In Slate, choose **Social media**, **Connect an account**, **Bluesky**, and fill in your handle and the app password.

## Connect Facebook, Instagram, or Threads

Meta wants every store to have an app of its own. It is free. When you only post on your own accounts, Meta doesn't have to review it. Your store needs an `https://` address.

Meta changes its screens often, so names may differ a little from these.

1. Sign in at [developers.facebook.com](https://developers.facebook.com/apps) and create an app. One app can be for all three networks.
2. Add the network to the app, as described below.
3. In Slate, choose **Social media**, **Connect an account**, and the network. Add the address that Slate shows there to the redirect addresses for that network in your app.
4. Copy the network's app ID and app secret to Slate, choose **Continue**, and sign in.

### Facebook

- Add Facebook Login to the app. If yours has Facebook Login for Business instead, make a configuration there and copy its ID to **Login configuration ID** in Slate.
- The app needs the permissions `pages_show_list`, `pages_manage_posts`, `pages_read_engagement`, and `business_management`.
- Switch the app to **Live**. Until then, only people with a role in the app see what it posts.
- When you sign in, choose the pages that Slate may post on. Each becomes an account in Slate. Apps can't post on personal profiles.

### Instagram

- Your account has to be a business or creator account.
- Add Instagram to the app, and set up its login for businesses. It has an app ID and secret of its own, which aren't those of the app.
- The permissions are `instagram_business_basic` and `instagram_business_content_publish`.
- If Instagram says that you lack a developer role, add your account as an Instagram tester under **App roles**. Then accept the invitation in Instagram's settings under **Apps and websites**.

### Threads

- Add the Threads API to the app. It has an app ID and secret of its own too.
- The permissions are `threads_basic` and `threads_content_publish`.
- Add your account as a Threads tester under **App roles**, and accept the invitation in the settings of Threads.

## Other networks

A network is a [module](modules.md#social-networks), so more can be added.

Pinterest, X, LinkedIn, and TikTok aren't there yet.
