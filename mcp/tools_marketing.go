package mcp

const (
	segmentRules = "What someone has to be, up to 10 conditions that all hold. field is orders or spent with at_least or at_most, last_order or customer_since with within or before a number of days, " +
		"or product, country, or tag with is or is_not. value is text, with money in the smallest unit."
	planned = "When it goes out. Leave it out to send it now."
)

var campaignFields = map[string]string{
	"blocks": "The email from top to bottom, with up to 50 parts. kind is heading, text, image, button, product, discount, columns, space, or divider. heading uses text. text uses html with p, br, strong, em, u, s, ul, ol, li, and a, or plain text in text. " +
		"image uses image_url, text for what it shows, and url. button uses text and url. product uses product_ids, or source with newest or popular and a count, up to 12. per_row is up to 3, and button is the text of a button below each. " +
		"discount uses code, which has to be there already, and text above it. columns has two lists of parts in columns, which can't have columns themselves, and wide is left, right, or empty. " +
		"align is empty, center, or right. size is small, medium, or large, or bleed for an image from edge to edge. tone is the background: empty, soft, button, header, or own with a color such as #ffefce. " +
		"{first_name|there} becomes the first name, or there without one. An email with something in square brackets, as in templates, can't go out until that is filled in. Leave id out for a new part.",
	"marketing_segment_id": "The segment that gets it, or null for every subscriber.",
	"name":                 "What staff call it.", "preview_text": "The line that inboxes show after the subject.",
}

var stepFields = map[string]string{
	"body": "Plain text, with an empty line between paragraphs.", "delay_minutes": "How long after the trigger it goes out, so 1440 is a day.",
	"discount_code": "A code that is there already, or empty.", "shows_products": "True to show products below the text.",
}

var socialFields = map[string]string{
	"accounts": "Where to post, by the ID of each account, with a text of its own or an empty one to use the post's.",
	"action":   "Empty to keep a draft, schedule for scheduled_at, or now to post right away.",
	"images":   "Addresses on the web that anyone can open, or ones that Slate has already.",
}

var emailLook = map[string]string{
	"footer":    "What is at the bottom of every email.",
	"logo_id":   "The ID of a PNG or JPG for emails only, or null to use the store's own logo.",
	"logo_size": "small, medium, or large.",
	"texts":     "The store's own heading and message by email: order_confirmed, order_sent, and order_refunded. Empty ones keep the usual words.",
}

var marketingTools = []Tool{
	{Name: "marketing_get", Title: "See how marketing is going", Route: "GET /marketing", Text: "Shows the automatic emails, the latest campaigns, and what they brought in."},
	{Name: "marketing_get_settings", Title: "See the marketing settings", Route: "GET /marketing/settings", Text: "Shows who marketing emails come from, and how people sign up for them."},
	{Name: "marketing_update_settings", Title: "Change the marketing settings", Route: "PUT /marketing/settings", From: "/marketing/settings settings", Text: "Changes who marketing emails come from, the postal address in them, and how people sign up."},
	{Name: "marketing_get_flow", Title: "Open an automatic email", Route: "GET /marketing/flows/{flow}", Text: "Shows a series of automatic emails, such as for abandoned carts, with results."},
	{Name: "marketing_set_flow", Title: "Switch automatic emails on or off", Route: "PUT /marketing/flows/{flow}", From: "/marketing/flows/{flow} flow", Reaches: true, Fields: map[string]string{"audience": "subscribers, or everyone for people who only bought something. The law differs by country."}, Text: "Switches a series of automatic emails on or off, and chooses who gets it. While it's on, customers get these emails."},
	{Name: "marketing_add_flow_email", Title: "Add an automatic email", Route: "POST /marketing/flows/{flow}/steps", Reaches: true, Fields: stepFields, Needs: []string{"delay_minutes", "body"}, Text: "Adds an email to an automatic series. While the series is on, customers get it."},
	{Name: "marketing_update_flow_email", Title: "Change an automatic email", Route: "PUT /marketing/steps/{step}", Reaches: true, Fields: stepFields, Text: "Changes an email of an automatic series. While the series is on, customers get the new one."},
	{Name: "marketing_delete_flow_email", Title: "Delete an automatic email", Route: "DELETE /marketing/steps/{step}", Text: "Deletes an email of an automatic series."},
	{Name: "marketing_test_flow_email", Title: "Try out an automatic email", Route: "POST /marketing/steps/{step}/tests", Adds: true, Text: "Sends an automatic email to the person who is connected, and to nobody else."},
	{Name: "campaigns_list", Title: "List email campaigns", Route: "GET /marketing/campaigns", Text: "Lists email campaigns with their results. " + page},
	{Name: "campaigns_get", Title: "Open an email campaign", Route: "GET /marketing/campaigns/{campaign}", Text: "Shows a campaign: its text while it's a draft, and its results after that."},
	{Name: "campaigns_create", Title: "Draft an email campaign", Route: "POST /marketing/campaigns", Adds: true, Fields: campaignFields, Text: "Saves an email to subscribers as a draft. It sends nothing."},
	{Name: "campaigns_list_templates", Title: "List templates for email campaigns", Route: "GET /marketing/campaigns/create", Text: "Lists the designs that an email campaign can start from, and the latest campaigns, which campaigns_copy copies."},
	{Name: "campaigns_create_from_template", Title: "Start an email campaign from a template", Route: "POST /marketing/templates/{template}/campaigns", Adds: true, Texts: []string{"template"}, Text: "Makes a draft from a template, with the store's own look and products. It sends nothing. campaigns_get shows its parts, and what is in square brackets has to be filled in."},
	{Name: "campaigns_update", Title: "Change an email campaign", Route: "PUT /marketing/campaigns/{campaign}", From: "/marketing/campaigns/{campaign} campaign", Fields: campaignFields, Text: "Changes a campaign that is still a draft. The blocks replace the ones that were there."},
	{Name: "campaigns_delete", Title: "Delete a draft campaign", Route: "DELETE /marketing/campaigns/{campaign}", Text: "Deletes a campaign that is still a draft."},
	{Name: "campaigns_copy", Title: "Copy an email campaign", Route: "POST /marketing/campaigns/{campaign}/copies", Adds: true, Text: "Makes a new draft with what another campaign says."},
	{Name: "campaigns_test", Title: "Try out an email campaign", Route: "POST /marketing/campaigns/{campaign}/tests", Adds: true, Text: "Sends a campaign to the person who is connected, and to nobody else."},
	{Name: "campaigns_send", Title: "Send an email campaign", Route: "POST /marketing/campaigns/{campaign}/schedule", Reaches: true, Fields: map[string]string{"scheduled_at": planned}, Text: "Sends a campaign to everyone in its segment, now or at a later time. Emails that went out can't be taken back."},
	{Name: "campaigns_stop", Title: "Stop an email campaign", Route: "DELETE /marketing/campaigns/{campaign}/schedule", Text: "Stops a campaign that is planned or going out. Emails that went out already stay sent."},
	{Name: "segments_list", Title: "List segments", Route: "GET /marketing/segments", Text: "Lists groups of customers that get campaigns, with how many people are in them. " + page},
	{Name: "segments_create", Title: "Add a segment", Route: "POST /marketing/segments", Adds: true, Fields: map[string]string{"conditions": segmentRules}, Text: "Saves a group of customers, which always has whoever fits."},
	{Name: "segments_count", Title: "Try out a segment", Route: "POST /marketing/segments/counts", Reads: true, Hide: []string{"name"}, Defaults: map[string]any{"name": "Count"}, Needs: []string{"conditions"}, Fields: map[string]string{"conditions": segmentRules}, Text: "Says how many subscribers some conditions find, without saving them."},
	{Name: "segments_update", Title: "Change a segment", Route: "PUT /marketing/segments/{segment}", From: "/marketing/segments segments", Fields: map[string]string{"conditions": segmentRules}, Text: "Changes a segment, also for campaigns that are planned."},
	{Name: "segments_delete", Title: "Delete a segment", Route: "DELETE /marketing/segments/{segment}", Text: "Deletes a segment. The customers in it stay."},
	{Name: "texts_get", Title: "See text messages", Route: "GET /marketing/texts", Text: "Shows the settings, campaigns, latest messages, and replies for text messages."},
	{Name: "texts_update_settings", Title: "Change the text message settings", Route: "PUT /marketing/texts/settings", From: "/marketing/texts settings", Called: map[string]string{"birthdays": "birthday_since set", "rewards": "reward_since set"}, Fields: map[string]string{"from_hour": "The first hour of the day for marketing texts, from 0 to 23.", "until_hour": "When they stop for the day.", "keyword": "What people text to join."}, Text: "Changes which texts go out by themselves, and when marketing texts may be sent."},
	{Name: "texts_stop_number", Title: "Stop texts to a phone number", Route: "POST /marketing/texts/stops", Text: "Ends all texts to someone who asked the store for that. Only they can sign up again."},
	{Name: "texts_create_campaign", Title: "Draft a text campaign", Route: "POST /marketing/texts/campaigns", Adds: true, Needs: []string{"body"}, Text: "Saves a text to subscribers as a draft. It sends nothing."},
	{Name: "texts_update_campaign", Title: "Change a text campaign", Route: "PUT /marketing/texts/campaigns/{campaign}", From: "/marketing/texts?campaign={campaign} campaigns", Text: "Changes a text campaign that is still a draft."},
	{Name: "texts_delete_campaign", Title: "Delete a text campaign", Route: "DELETE /marketing/texts/campaigns/{campaign}", Text: "Deletes a text campaign that is still a draft."},
	{Name: "texts_send_campaign", Title: "Send a text campaign", Route: "POST /marketing/texts/campaigns/{campaign}/schedule", Reaches: true, Fields: map[string]string{"scheduled_at": planned}, Text: "Texts everyone in the segment who agreed to it, now or later. Each text costs the store money, and can't be taken back."},
	{Name: "texts_stop_campaign", Title: "Stop a text campaign", Route: "DELETE /marketing/texts/campaigns/{campaign}/schedule", Text: "Stops a text campaign that is planned or going out."},
	{Name: "social_list", Title: "See the social media calendar", Route: "GET /marketing/social", Fields: map[string]string{"month": "Such as 2027-03, or nothing for this month."}, Text: "Lists a month of posts, the drafts, and the accounts to post on."},
	{Name: "social_suggest", Title: "Get a product ready to post", Route: "GET /marketing/social/products/{product}", Text: "Returns a product's title, link, and images for a post."},
	{Name: "social_get", Title: "Open a social media post", Route: "GET /marketing/social/posts/{post}", Text: "Shows a post, how it went on each network, and what each account allows."},
	{Name: "social_create", Title: "Write a social media post", Route: "POST /marketing/social/posts", Reaches: true, Fields: socialFields, Needs: []string{"text", "accounts"}, Text: "Saves a post as a draft, plans it, or posts it right away, depending on action."},
	{Name: "social_update", Title: "Change a social media post", Route: "PUT /marketing/social/posts/{post}", From: "/marketing/social/posts/{post} post", Called: map[string]string{"accounts[].id": "deliveries[].social_account_id", "accounts[].text": "deliveries[].text"}, Reaches: true, Fields: socialFields, Optional: []string{"action"}, Text: "Changes a post that isn't out yet. Without an action it becomes a draft again."},
	{Name: "social_delete", Title: "Delete a social media post", Route: "DELETE /marketing/social/posts/{post}", Text: "Deletes a post from the calendar. What is on a network already stays there."},
	{Name: "social_copy", Title: "Copy a social media post", Route: "POST /marketing/social/posts/{post}/copies", Adds: true, Text: "Makes a new draft with what another post says."},
	{Name: "social_unschedule", Title: "Take a post off the schedule", Route: "DELETE /marketing/social/posts/{post}/schedule", Text: "Makes a planned post a draft again."},
	{Name: "social_retry", Title: "Post again where it failed", Route: "POST /marketing/social/posts/{post}/retries", Reaches: true, Text: "Posts again on the networks where it didn't work."},
}

var articleFields = map[string]string{
	"kind": "post, page, or event.", "body": "HTML, such as <p>, <h2>, and <ul>.", "summary": "A line or two for lists.", "handle": handleText,
	"publish":      "True to show the public what is saved now. Otherwise the change stays a draft, and the site shows what was published before.",
	"published_at": "When it goes public, or null for right away.", "event": "Only for kind event. admission is open or tickets, repeats is empty, weekly, fortnightly, or monthly, and seats is null for no limit.",
	"image_url": "An address on the web that anyone can open, or one that Slate has already.",
}

var websiteTools = []Tool{
	{Name: "website_list_articles", Title: "List posts and pages", Route: "GET /website", Fields: map[string]string{"kind": "post, page, event, or guide."}, Text: "Lists what the website shows of one kind, with drafts. " + page},
	{Name: "website_get_article", Title: "Open a post or page", Route: "GET /website/articles/{article}", Text: "Shows a blog post, page, event, or guide the way it was saved last."},
	{Name: "website_create_article", Title: "Write a post or page", Route: "POST /website/articles", Adds: true, Reaches: true, Fields: articleFields, Needs: []string{"title", "body"}, Text: "Writes a blog post, page, or event. It stays a draft unless publish is true."},
	{Name: "website_update_article", Title: "Change a post or page", Route: "PUT /website/articles/{article}", From: "/website/articles/{article} article", Reaches: true, Fields: articleFields, Optional: []string{"publish"}, Text: "Changes a blog post, page, or event. The public sees the change once publish is true."},
	{Name: "website_delete_article", Title: "Delete a post or page", Route: "DELETE /website/articles/{article}", Text: "Deletes a blog post, page, or event for good."},
	{Name: "website_unpublish_article", Title: "Take a post or page offline", Route: "DELETE /website/articles/{article}/publication", Text: "Takes an article off the website, and keeps it as a draft."},
	{Name: "website_draft_campaign", Title: "Draft an email about an article", Route: "POST /website/articles/{article}/campaigns", Adds: true, Text: "Makes a draft of an email campaign about an article."},
	{Name: "website_draft_social_post", Title: "Draft a social media post about an article", Route: "POST /website/articles/{article}/social-posts", Adds: true, Text: "Makes a draft of a social media post about an article."},
	{Name: "website_get_branding", Title: "See the store's look", Route: "GET /website/branding", Text: "Shows the logo, colors, and fonts of the checkout, emails, and other pages for customers."},
	{Name: "website_update_branding", Title: "Change the store's look", Route: "PUT /website/branding", From: "/website/branding look", Called: map[string]string{"logo_id": "logo.id", "logo_png_id": "logo_png.id", "icon_id": "icon.id", "heading_font_id": "heading_font.id", "body_font_id": "body_font.id"}, Reaches: true, Fields: map[string]string{"logo_id": "The ID of the logo, or null for none.", "logo_png_id": "The ID of the logo as a PNG or JPG, for mail apps that don't show an SVG, or null.", "icon_id": "The ID of the icon, or null for none.", "heading_font_id": "The ID of the font, or null for the usual one.", "body_font_id": "The ID of the font, or null for the usual one.", "page_color": "Such as #ffffff."}, Text: "Changes the look of the checkout, emails, and other pages for customers, right away. New files are uploaded in the admin."},
	{Name: "website_get_emails", Title: "See how emails look", Route: "GET /website/emails", Text: "Shows the logo and footer of the emails to customers, and the store's own words in the ones about orders."},
	{Name: "website_update_emails", Title: "Change how emails look", Route: "PUT /website/emails", From: "/website/emails design", Called: map[string]string{"logo_id": "logo.id"}, Hide: []string{"email"}, Optional: []string{"email"}, Reaches: true, Fields: emailLook, Text: "Changes the logo, the footer, and the store's own words in emails to customers, from the next email on. website_test_email shows it first."},
	{Name: "website_test_email", Title: "Try out how emails look", Route: "POST /website/emails/tests", Adds: true, From: "/website/emails design", Called: map[string]string{"logo_id": "logo.id"}, Needs: []string{"email"}, Fields: emailLook, Text: "Sends an example of order_confirmed, order_sent, or order_refunded to the person who is connected, and to nobody else. Changes in the call show in that one, and aren't saved."},
	{Name: "website_get_settings", Title: "See the website settings", Route: "GET /website/settings", Text: "Shows where product pages are, and whether shoppers see how many are left."},
	{Name: "website_update_settings", Title: "Change the website settings", Route: "PUT /website/settings", From: "/website/settings settings", Fields: map[string]string{"product_path": "Where the site has its product pages, with {handle} in it.", "low_stock": "From how many left stock counts as low."}, Text: "Changes where product pages are, and whether shoppers see how many are left."},
	{Name: "redirects_list", Title: "List redirects", Route: "GET /redirects", Text: "Lists old addresses and where they lead now. " + page},
	{Name: "redirects_create", Title: "Add a redirect", Route: "POST /redirects", Adds: true, Needs: []string{"from", "to"}, Text: "Sends visitors of an old address to a new one."},
	{Name: "redirects_add_usual", Title: "Add the usual redirects", Route: "POST /redirects/usual", Adds: true, Text: "Adds the redirects that fit most stores that come from another platform."},
	{Name: "redirects_update", Title: "Change a redirect", Route: "PUT /redirects/{redirect}", From: "/redirects?id={redirect} redirects", Called: map[string]string{"from": "path", "to": "target"}, Text: "Changes a redirect."},
	{Name: "redirects_delete", Title: "Delete a redirect", Route: "DELETE /redirects/{redirect}", Text: "Deletes a redirect. Its old address stops working."},
}
