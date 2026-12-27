package reports

import "github.com/hudsonville-digital-foundry/slate-commerce/access"

const (
	marketingGroup = "Marketing"
	syncGroup      = "Sync"
)

var (
	flowKinds = []Option{
		{"abandoned_cart", "Abandoned cart"}, {"welcome", "Welcome"}, {"after_purchase", "After an order"}, {"review_request", "Review request"},
		{"win_back", "Win back"}, {"back_in_stock", "Back in stock"}, {"birthday", "Birthday"}, {"new_copy", "New copies"}, {"campaign", "Campaign"},
	}
	textKinds = []Option{
		{"campaign", "Campaign"}, {"birthday", "Birthday"}, {"reward", "Reward"}, {"invite", "Invitation"}, {"joined", "Welcome"},
		{"stopped", "Goodbye"}, {"help", "Help"}, {"order", "Order"}, {"repair", "Repair"}, {"code", "Code"},
	}
	postStates = []Option{{"draft", "Draft"}, {"waiting", "Waiting"}, {"posted", "Posted"}, {"failed", "Failed"}}
	syncKinds  = []Option{{"full", "Read everything"}, {"changes", "Read changes"}, {"send", "Sent changes"}}
	syncStates = []Option{{"running", "Running"}, {"succeeded", "Done"}, {"failed", "Failed"}}
)

// reachSources are about people who hear from the store, and about other
// systems that Slate works with.
var reachSources = []Source{
	{
		ID: "marketing_emails", Name: "Marketing emails", Help: "One row for each marketing email that went out to someone.", Group: marketingGroup,
		needs: access.ViewMarketing, from: "marketing_messages y", store: "y.store_id", Date: "sent_at",
		joins: map[string]string{
			"store": ofRecord["store"],
			"about": "left join marketing_campaigns g on g.id = y.marketing_campaign_id left join marketing_flows f on f.id = y.marketing_flow_id",
			"order": "left join orders o on o.id = y.order_id",
		},
		where:  "y.status = 'sent'",
		tables: []string{"marketing_messages", "orders"},
		Figures: []Figure{
			{ID: "sent", Name: "Emails sent", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "clicked", Name: "Emails clicked", Kind: Number, Adds: true, sql: "count(y.clicked_at)"},
			{ID: "clicked_share", Name: "Clicked", Kind: Percent, sql: "100.0 * count(y.clicked_at) / nullif(count(*), 0)"},
			{ID: "unsubscribed", Name: "Unsubscribed", Kind: Number, Adds: true, sql: "count(y.unsubscribed_at)"},
			{ID: "orders", Name: "Orders after a click", Kind: Number, Adds: true, sql: "count(y.order_id)"},
			{ID: "sales", Name: "Sales after a click", Kind: Money, Adds: true, sql: "coalesce(sum(o.total - o.refunded_total) filter (where " + settled + "), 0)", join: "order", needs: access.ViewSales},
		},
		Fields: []Field{
			{ID: "sent_at", Name: "Sent on", Kind: Time, sql: "y.sent_at"},
			{ID: "subject", Name: "Subject", Kind: Text, sql: "y.subject"},
			{ID: "campaign", Name: "Campaign", Kind: Text, sql: "g.name", join: "about"},
			{ID: "kind", Name: "Kind", Kind: Choice, Options: flowKinds, sql: "coalesce(f.kind, 'campaign')", join: "about"},
			{ID: "email", Name: "Sent to", Kind: Text, sql: "y.email", needs: access.ViewCustomers},
			{ID: "clicked", Name: "Clicked", Kind: YesNo, sql: "y.clicked_at is not null"},
			{ID: "unsubscribed", Name: "Unsubscribed", Kind: YesNo, sql: "y.unsubscribed_at is not null"},
			aboutStore,
		},
	},
	{
		ID: "texts", Name: "Texts", Help: "One row for each text that went out to someone.", Group: marketingGroup,
		needs: access.ViewMarketing, from: "text_messages y", store: "y.store_id", Date: "sent_at",
		joins:  map[string]string{"store": ofRecord["store"], "campaign": "left join text_campaigns g on g.id = y.text_campaign_id"},
		where:  "y.status = 'sent'",
		tables: []string{"text_messages"},
		Figures: []Figure{
			{ID: "sent", Name: "Texts sent", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "people", Name: "People texted", Kind: Number, sql: "count(distinct y.phone)"},
		},
		Fields: []Field{
			{ID: "sent_at", Name: "Sent on", Kind: Time, sql: "y.sent_at"},
			{ID: "kind", Name: "Kind", Kind: Choice, Options: textKinds, sql: "y.kind"},
			{ID: "campaign", Name: "Campaign", Kind: Text, sql: "g.name", join: "campaign"},
			{ID: "body", Name: "Text", Kind: Text, sql: "y.body"},
			{ID: "phone", Name: "Sent to", Kind: Text, sql: "y.phone", needs: access.ViewCustomers},
			aboutStore,
		},
	},
	{
		ID: "signups", Name: "Marketing signups", Help: "One row each time that someone agreed to your marketing or stopped it.", Group: marketingGroup,
		needs: access.ViewMarketing, store: "y.store_id", Date: "created_at",
		from: "(select store_id, email as contact, granted, source, created_at, 'email' as channel from marketing_consents " +
			"union all select store_id, phone, granted, source, created_at, 'text' from text_consents where kind = 'marketing') y",
		joins:  map[string]string{"store": ofRecord["store"]},
		tables: []string{"marketing_consents", "text_consents"},
		Figures: []Figure{
			{ID: "joined", Name: "Signed up", Kind: Number, Adds: true, sql: "count(*) filter (where y.granted)"},
			{ID: "left", Name: "Stopped", Kind: Number, Adds: true, sql: "count(*) filter (where not y.granted)"},
			{ID: "change", Name: "Signed up, less those who stopped", Kind: Number, Adds: true, sql: "count(*) filter (where y.granted) - count(*) filter (where not y.granted)"},
		},
		Fields: []Field{
			{ID: "created_at", Name: "Date", Kind: Time, sql: "y.created_at"},
			{ID: "channel", Name: "For", Kind: Choice, Options: []Option{{"email", "Email"}, {"text", "Texts"}}, sql: "y.channel"},
			{ID: "agreed", Name: "Signed up", Kind: YesNo, sql: "y.granted"},
			{ID: "source", Name: "Where", Kind: Text, sql: "replace(initcap(left(y.source, 1)) || substr(y.source, 2), '_', ' ')"},
			{ID: "contact", Name: "Email or phone", Kind: Text, sql: "y.contact", needs: access.ViewCustomers},
			aboutStore,
		},
	},
	{
		ID: "posts", Name: "Social posts", Help: "One row for each post on each of your accounts.", Group: marketingGroup,
		needs: access.ViewMarketing, from: "social_deliveries t join social_posts y on y.id = t.social_post_id", store: "y.store_id", Date: "posted_at",
		joins:  map[string]string{"store": ofRecord["store"]},
		tables: []string{"social_deliveries", "social_posts"},
		Figures: []Figure{
			{ID: "posted", Name: "Posts", Kind: Number, Adds: true, sql: "count(*) filter (where t.status = 'posted')"},
			{ID: "waiting", Name: "Posts waiting", Kind: Number, Adds: true, sql: "count(*) filter (where t.status = 'waiting')"},
			{ID: "failed", Name: "Posts that failed", Kind: Number, Adds: true, sql: "count(*) filter (where t.status = 'failed')"},
		},
		Fields: []Field{
			{ID: "posted_at", Name: "Date", Kind: Time, sql: "coalesce(t.posted_at, t.due_at, y.scheduled_at, t.created_at)"},
			{ID: "network", Name: "Network", Kind: Text, sql: "initcap(replace(t.network, '_', ' '))"},
			{ID: "account", Name: "Account", Kind: Text, sql: "t.account_name"},
			{ID: "status", Name: "Status", Kind: Choice, Options: postStates, sql: "t.status"},
			{ID: "text", Name: "Text", Kind: Text, sql: "coalesce(nullif(t.text, ''), y.text)"},
			{ID: "url", Name: "Link", Kind: Text, sql: "t.url"},
			{ID: "problem", Name: "Problem", Kind: Text, sql: "t.reason"},
			aboutStore,
		},
	},
	{
		ID: "sync_runs", Name: "Sync runs", Help: "One row each time that Slate synced with another system and there was something to do.", Group: syncGroup,
		needs: access.ViewSync, from: "sync_jobs t join sync_connections n on n.id = t.sync_connection_id", Date: "started_at",
		tables: []string{"sync_jobs", "sync_connections"},
		Figures: []Figure{
			{ID: "runs", Name: "Runs", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "failed_runs", Name: "Runs that failed", Kind: Number, Adds: true, sql: "count(*) filter (where t.status = 'failed')"},
			{ID: "received", Name: "Changes received", Kind: Number, Adds: true, sql: "coalesce(sum(t.received), 0)"},
			{ID: "sent", Name: "Changes sent", Kind: Number, Adds: true, sql: "coalesce(sum(t.sent), 0)"},
			{ID: "orders", Name: "Orders copied", Kind: Number, Adds: true, sql: "coalesce(sum(t.orders), 0)"},
			{ID: "failed", Name: "Changes that failed", Kind: Number, Adds: true, sql: "coalesce(sum(t.failed), 0)"},
		},
		Fields: []Field{
			{ID: "started_at", Name: "Started", Kind: Time, sql: "t.started_at"},
			{ID: "finished_at", Name: "Finished", Kind: Time, sql: "t.finished_at"},
			{ID: "connection", Name: "System", Kind: Text, sql: "n.name"},
			{ID: "kind", Name: "Kind", Kind: Choice, Options: syncKinds, sql: "t.kind"},
			{ID: "status", Name: "Status", Kind: Choice, Options: syncStates, sql: "t.status"},
			{ID: "seconds", Name: "Seconds it took", Kind: Number, sql: "round(extract(epoch from t.finished_at - t.started_at))"},
			{ID: "error", Name: "Problem", Kind: Text, sql: "t.error"},
		},
	},
	{
		ID: "sync_problems", Name: "Sync problems", Help: "One row for each product or variant that has a problem in another system right now.", Group: syncGroup,
		needs: access.ViewSync, from: "sync_records t join sync_connections n on n.id = t.sync_connection_id join sync_products k on k.id = t.sync_product_id",
		where:  "(t.error <> '' or t.note <> '')",
		tables: []string{"sync_records", "sync_connections"},
		Figures: []Figure{
			{ID: "problems", Name: "Problems", Kind: Number, Adds: true, sql: "count(*)"},
			{ID: "products", Name: "Products with a problem", Kind: Number, sql: "count(distinct t.sync_product_id)"},
		},
		Fields: []Field{
			{ID: "connection", Name: "System", Kind: Text, sql: "n.name"},
			{ID: "product", Name: "Product", Kind: Text, sql: "k.fields->>'title'"},
			{ID: "problem", Name: "Problem", Kind: Text, sql: "coalesce(nullif(t.error, ''), t.note)"},
			{ID: "variant", Name: "About a variant", Kind: YesNo, sql: "t.sync_variant_id is not null"},
			{ID: "since", Name: "Changed", Kind: Time, sql: "t.updated_at"},
		},
	},
}
