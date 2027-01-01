package whatsnew

import "github.com/hudsonville-digital-foundry/slate-commerce/access"

func about(permissions ...access.Permission) []access.Permission { return permissions }

// Releases has the newest first. AGENTS.md says what goes in here and how to
// write it.
var Releases = []Release{
	{"v0.1.0-beta.15", []Note{
		{Title: "List your products in more places", Text: "Google Shopping is now called Product feeds, under Modules. It has an address each for Google, Facebook and Instagram, Pinterest, and ChatGPT, ready to copy.", Guide: "google-shopping", For: about(access.ManageModules)},
		{Title: "Used things are listed as used", Text: "Google used to hear that everything you sell is new. Now your feeds go by the product's condition option, and singles and graded cards count as used. For anything else, choose Condition on the product's page.", Guide: "google-shopping", For: about(access.EditProducts)},
	}},
	{"v0.1.0-beta.14", []Note{
		{Title: "Set up your backups here", Text: "Under System, then Backups, choose when Slate makes a backup and which storage buckets get a copy. Copies are encrypted, so save the recovery key that Slate shows you. You hear about it when one doesn't arrive. If a cron line on your server makes them now, delete it once you've switched this on.", Guide: "backups", For: about(access.ManageSystem)},
		{Title: "Discounts for some of your products", Text: "A discount code can now be for the products, tags, or collections you choose. You can leave out items above a price, and cap how much comes off.", Guide: "discounts", For: about(access.ManageDiscounts)},
		{Title: "Points can buy a free item, or a percentage off", Text: "Under Rewards, add a free item from the products, tags, or collections you pick, with a highest price. Customers get a coupon that works once at your checkout, and can give it back for the points.", Guide: "rewards", For: about(access.ManageRewards, access.UseRewards), Desk: "rewards"},
		{Title: "Filter orders by the systems you use", Text: "Under Orders, you can only pick the places you've set up, plus any that already have orders here. eBay and Etsy are in there too now.", Guide: "sync-rules", For: about(access.ViewOrders)},
	}},
	{"v0.1.0-beta.13", []Note{
		{Title: "Ask an AI assistant about your store", Text: "Connect Claude or another assistant under System, then AI assistants. It can look things up and do chores for you, never gets further than you do, and you decide whether it may change anything.", Guide: "assistants", For: about(access.ConnectAssistants)},
		{Title: "Sell your leftovers before you make more", Text: "If you make something to order but have a few on the shelf, count them and turn on Make more when it runs out on the product. Orders use up your stock first, and only the rest goes to your printers.", Guide: "inventory", For: about(access.EditProducts, access.WorkOnPrints)},
		{Title: "Give your checkout the look of your site", Text: "Add your logo, colors, and fonts under Website, then Branding. Your checkout, account page, order pages, tickets, and repair pages use them right away, and each of your stores can have its own look.", Guide: "website", For: about(access.ManageWebsite)},
		{Title: "Your emails look like your shop", Text: "Order emails have pictures, tidy prices, and addresses now, and every email has your logo and colors. Under Website, then Emails, you can add your own words, see how it looks, and send yourself one.", Guide: "emails", For: about(access.ManageWebsite)},
		{Title: "Design your marketing emails by dragging", Text: "Pick a template under Marketing, then New campaign, and it already has your logo, colors, and products. Drag in what you want to add, and select anything to change it.", Guide: "marketing", For: about(access.ManageMarketing)},
		{Title: "Install Slate as an app behind another sign-in", Text: "If your admin sits behind a sign-in such as Cloudflare's, Install as an app works there too now. Open the menu on your phone and tap it.", Guide: "phones"},
		{Title: "Customers see more in their account", Text: "Repairs, tracking, event tickets, trade-ins, consignment, and store credit are in there now. If your site has no account page, link to the one Slate has at /my-account.", Guide: "customers", For: about(access.ViewCustomers)},
	}},
	{"v0.1.0-beta.12", []Note{
		{Title: "Slate fits your phone", Text: "The pages you use most are in a bar at the bottom of the screen, and the menu next to them fills it. Orders, products, and other lists fit now too, so you don't have to push them sideways.", Guide: "phones"},
		{Title: "Install Slate as an app", Text: "On your phone, open the menu and tap Install as an app. Slate gets its own icon on your home screen, and opens without the browser around it.", Guide: "phones"},
		{Title: "Ask everyone for a second step", Text: "Under Staff, an owner can make everyone use a code from an app or a text when they sign in. Whoever doesn't have one yet sets it up on the next page they open.", Guide: "staff", For: about(access.ManageStaff)},
		{Title: "Descriptions leave scripts out of your shop", Text: "Styles, tables, and videos in a product's description still show up. Scripts and forms no longer do, so nobody can use one to get into your admin.", Guide: "products", For: about(access.EditProducts)},
	}},
	{"v0.1.0-beta.11", []Note{
		{Title: "See what's new after an update", Text: "Slate now tells you what changed since you were last here. You can read it all again under What's new, at the bottom of the menu."},
		{Title: "Practice without breaking anything", Text: "Take the tour at the bottom of the menu, and Slate walks you through your work in a make-believe store. Pack an order, correct your stock, or give a refund, and nothing real changes.", Guide: "staff"},
		{Title: "The menu is shorter", Text: "Pages that belong together now share one place, with tabs at the top. Collections, inventory, and reviews are under Products, for example. Your bookmarks still work."},
		{Title: "Everything about your site is under Website", Text: "Pages, posts, redirects, and the files of your site are in one place now. Settings there has the address of your product pages, and whether shoppers see how many are left.", Guide: "website", For: about(access.ManageWebsite)},
		{Title: "Email, stores, and delivery are all under Settings", Text: "Each has its own tab. News about bounced emails is set up under Email now, instead of under Marketing.", Guide: "emails", For: about(access.ManageEmail)},
		{Title: "Save your marketing settings without a postal address", Text: "Slate only asks for one once something is about to send marketing emails, because those have to show it.", Guide: "marketing", For: about(access.ManageMarketing)},
		{Title: "See what's left before you open", Text: "Home now has the full list of what your store needs, from email to a test order to backups. Slate walks you through it, and you can tell it to skip what your shop doesn't need.", Guide: "setup", For: about(access.EditProducts, access.ManageSettings, access.ManageModules)},
		{Title: "Put your site online from GitHub", Text: "Push a change, and GitHub builds your site, tests it, and sends it here. Under Website, then Site files, you can see how to set it up, and which change each release came from.", Guide: "deploying-from-github", For: about(access.PublishSite)},
	}},
	{"v0.1.0-beta.10", []Note{
		{Title: "See a product in your shop before shoppers do", Text: "Select Preview on a product's page to see it in your shop while it's still a draft. The link works for a week, so you can send it to someone for a second opinion.", Guide: "products", For: about(access.ViewProducts)},
		{Title: "Set up email here", Text: "There's a new Email page under Setup. Pick SendGrid, Resend, or your own mail server, and send yourself a test to see if it works.", Guide: "emails", For: about(access.ManageEmail)},
		{Title: "Choose where your images live", Text: "Image storage, under Setup, keeps your images on your server or in a bucket at Cloudflare R2, Amazon S3, or a similar service. It can move the ones you already have, too.", Guide: "images", For: about(access.ManageModules)},
		{Title: "Your first store's details are on the Stores page", Text: "You can change its name, the address of its website, and where replies go, just like for your other stores.", Guide: "stores", For: about(access.ManageStores)},
		{Title: "Skip the states you don't deliver to", Text: "Delivery rates have a new field, Don't deliver to. If you ship to the whole US except Alaska and Hawaii, you no longer have to list the other 48.", Guide: "checkout", For: about(access.ManageSettings)},
		{Title: "Etsy and eBay prices that end in .99", Text: "There's a switch for it on the connection's page under Sync. Slate adds your percentage first, and then rounds up. If you change the percentage, products you already listed get the new price now too.", Guide: "etsy", For: about(access.SetUpSync)},
		{Title: "Copy the addresses that other systems ask for", Text: "When you connect Etsy, eBay, Lightspeed, Stripe, PayPal, Square, or Twilio, Slate shows the exact address to paste there, with a Copy button.", For: about(access.SetUpSync, access.ManageModules)},
	}},
	{"v0.1.0-beta.9", []Note{
		{Title: "Scan cards with a camera", Text: "Open Singles, then Scan cards, and lay down one card after another. Slate works out which cards they are, and you can add the pile to stock or make an offer on it.", Guide: "singles", For: about(access.ManageSingles), Desk: "singles"},
		{Title: "Make variants from options", Text: "Type your sizes and colors on a product's page, and Slate makes a variant for every combination. You can take out the ones you don't sell.", Guide: "products", For: about(access.EditProducts)},
		{Title: "A second step when you sign in", Text: "Select your name at the bottom of the menu to turn it on. After your password, Slate then asks for a code from an app or a text message.", Guide: "staff"},
		{Title: "Text customers about their orders and repairs", Text: "They can get a text when an order is on its way or a repair is ready to pick up. Switch it on under Marketing, then Text messages.", Guide: "texts", For: about(access.ManageMarketing)},
		{Title: "Customers without a name have a number", Text: "Someone who only left a phone number at the counter now shows up as Customer #1042, for example. You can search customers by phone or by that number.", Guide: "customers", For: about(access.ViewCustomers)},
		{Title: "Colors that are easier to tell apart", Text: "Labels such as Paid and Failed have an icon now, and each line in a chart has its own pattern, so you don't have to go by color alone."},
	}},
	{"v0.1.0-beta.8", []Note{
		{Title: "Sell singles on TCGplayer", Text: "Upload the inventory file you export from TCGplayer. Slate asks which of the missing cards sold, and gives you a file with your new stock and prices to put back.", Guide: "tcgplayer", For: about(access.ManageSingles), Desk: "tcgplayer"},
		{Title: "Send paid orders to Printago", Text: "When an order is paid, Slate asks Printago to print what's in it, and shows how the prints are going.", Guide: "printago", For: about(access.ViewPrints), Desk: "prints"},
		{Title: "Sell things that are one of a kind", Text: "A graded card or a used console can have its own price, photos, and notes. It leaves your shop by itself when it sells.", Guide: "products", For: about(access.EditProducts)},
	}},
	{"v0.1.0-beta.7", []Note{
		{Title: "Keep track of what products cost you", Text: "Fill in a product's cost, or let it come in from Lightspeed or Shopify, and reports can show what you make on it.", Guide: "products", For: about(access.ViewCosts)},
		{Title: "Get reports by email", Text: "Have any report or dashboard sent to you every day, week, or month, with the rows attached as a file.", Guide: "reports", For: about(access.ViewReports)},
		{Title: "Report on almost anything", Text: "Repairs, trade-ins, rewards, marketing, and more are in reports now, and you can work out figures of your own.", Guide: "reports", For: about(access.ViewReports)},
		{Title: "Choose where synced products are sold", Text: "Under Sync, Where it's sold lets you pick which products each system sells, one by one or with rules for new ones.", Guide: "sync", For: about(access.FollowSync)},
		{Title: "Hear about it when a sync stops", Text: "Tick Sync stopped under your alerts, and you'll get an email when a system hasn't worked for 15 minutes, and another when it's back.", Guide: "sync-monitoring", For: about(access.ViewSync)},
		{Title: "Limit someone to certain stores", Text: "If you run several stores, you can choose which ones each person works on. Select Edit next to their name under Staff.", Guide: "staff", For: about(access.ManageStaff)},
	}},
	{"v0.1.0-beta.6", []Note{
		{Title: "Reports and dashboards", Text: "Build your own reports, put them together on a dashboard, and watch them update while you sell.", Guide: "reports", For: about(access.ViewReports)},
		{Title: "Make your own staff roles", Text: "Tick what a role can see and do. Your bookkeeper can look at every order without being able to change a price.", Guide: "staff", For: about(access.ManageStaff)},
		{Title: "Sell bundles", Text: "Put several products together, such as a gift box, at one price. When one sells, everything inside comes off your stock.", Guide: "bundles", For: about(access.EditProducts)},
		{Title: "Sell subscriptions", Text: "Customers can get coffee every two weeks or a box every month, and Slate places the orders and charges their card by itself.", Guide: "subscriptions", For: about(access.ViewSubscriptions), Desk: "subscriptions"},
		{Title: "Prices that include tax", Text: "If shoppers where you are expect the tax to be in the price, switch it on under Settings, then Tax.", Guide: "checkout", For: about(access.ManageSettings)},
		{Title: "Share repair guides on your website", Text: "Open a guide and choose Share it on your website. Customers see the steps, but never your notes, costs, or repairs.", Guide: "repair-guides", For: about(access.ManageWebsite), Desk: "repairs"},
		{Title: "Tell people about a post, event, or guide", Text: "Draft an email or a social post from the page of something you published. Slate fills in the title, picture, and link.", Guide: "website", For: about(access.ManageMarketing)},
		{Title: "Choose what syncs, and in which direction", Text: "For each connection, decide whether titles, prices, and stock go both ways, one way, or not at all.", Guide: "sync-rules", For: about(access.SetUpSync)},
		{Title: "Match products by title, and undo a wrong match", Text: "Under Sync, Matches lists products that look the same in two systems. You decide which ones are.", Guide: "sync", For: about(access.FollowSync)},
		{Title: "Refunds and tips from Square", Text: "A refund you give in Square shows up on its order here, and tips no longer count as sales.", Guide: "square", For: about(access.ViewOrders)},
	}},
	{"v0.1.0-beta.5", []Note{
		{Title: "Update Slate from here", Text: "The Updates page shows when a new version is out, and installs it for you.", Guide: "updating", For: about(access.ManageSystem)},
		{Title: "Delivery rates for each state", Text: "Charge more to ship to Hawaii than to Ohio, for example. A rate can name the states or provinces it's for.", Guide: "checkout", For: about(access.ManageSettings)},
		{Title: "Interrupted syncs pick up where they stopped", Text: "With Lightspeed, Shopify, and WooCommerce, a restart or a lost connection doesn't send a long sync back to the start anymore.", Guide: "sync-monitoring", For: about(access.ViewSync)},
	}},
	{"v0.1.0-beta.4", []Note{
		{Title: "A proper editor for descriptions", Text: "Products and collections have headings, lists, links, tables, and pictures now, without any HTML. It's still there if you want it.", Guide: "products", For: about(access.EditProducts)},
		{Title: "Modules sorted by kind of shop", Text: "Find what fits your shop on the Modules page, and switch it all on at once. Singles, events, and wholesale have a switch now too, so you can hide the ones you don't use.", Guide: "modules", For: about(access.ManageModules)},
	}},
	{"v0.1.0-beta.3", []Note{
		{Title: "Sell on Etsy", Text: "Pick the products to list, and Slate keeps their price, stock, and pictures up to date. Your Etsy orders come in too.", Guide: "etsy", For: about(access.ViewSync)},
		{Title: "Send paid orders to Bambuddy", Text: "When an order is paid, its prints go into Bambuddy's queue, and Slate tells you when it's ready to pack.", Guide: "bambuddy", For: about(access.ViewPrints), Desk: "prints"},
	}},
	{"v0.1.0-beta.2", []Note{
		{Title: "Collections that fill themselves", Text: "Give a collection a rule, such as a tag or a price, and every product that fits is in it. You can copy your collections from Shopify too.", Guide: "products", For: about(access.EditProducts)},
		{Title: "Show how many are left", Text: "Under Settings, choose whether shoppers see how many you have left: never, always, or only when there are a few.", For: about(access.ManageSettings)},
	}},
}
