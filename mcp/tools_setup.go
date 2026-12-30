package mcp

import (
	"context"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

const (
	periods     = "today, yesterday, last_7_days, last_30_days, last_90_days, last_12_months, this_week, last_week, this_month, last_month, this_quarter, this_year, last_year, or all."
	periodQuery = periods + " custom takes from and to."
	question    = "What the report asks. reports_list_sources has the sources, with the fields, figures, and ways to compare that each one takes."
	zone        = "Such as America/Detroit."
)

var reportFields = map[string]string{
	"chart": "number, line, bars, or table.", "question": question, "time_zone": zone, "shared": "True to let other staff see it.",
}

var mailingFields = map[string]string{
	"every": "day, week, or month.", "day": "The day of the week, where 1 is Monday, or of the month. It's 1 for every day.", "hour": "From 0 to 23.", "time_zone": zone,
	"period": periods + " Empty uses the report's own.", "staff_ids": "Which staff get it.", "addresses": "Other email addresses that get it.", "store_id": "Only the figures of one store, or null for all.",
}

var reportTools = []Tool{
	{Name: "reports_list", Title: "List reports", Route: "GET /reports", Text: "Lists the reports and dashboards that this person can see, and the ready-made ones."},
	{Name: "reports_get", Title: "Open a report", Route: "GET /reports/{report}", Text: "Shows what a report asks, and who gets it by email. reports_run has its figures."},
	{Name: "reports_run", Title: "Run a report", Route: "GET /reports/{report}/answer", Fields: map[string]string{"period": periodQuery, "from": "A day, such as 2027-03-01.", "to": "A day, such as 2027-03-31."}, Text: "Returns the figures of a saved report."},
	{Name: "reports_list_sources", Title: "See what reports can be about", Route: "GET /reports/create", Text: "Lists what a report can ask: the sources, with their fields and figures.", Hide: []string{"copy", "dashboard"}},
	{Name: "reports_find_values", Title: "Find what a filter can have", Route: "GET /reports/suggestions", Text: "Finds the values that a field has, for a filter."},
	{Name: "reports_ask", Title: "Ask about the figures", Route: "POST /reports/previews", Reads: true, Fields: map[string]string{"chart": reportFields["chart"], "question": question, "time_zone": zone}, Hide: []string{"name", "description", "shared"}, Defaults: map[string]any{"name": "Question", "chart": "table", "time_zone": "UTC"}, Needs: []string{"question"}, Text: "Answers a question about sales, orders, products, stock, or customers without saving a report."},
	{Name: "reports_create", Title: "Save a report", Route: "POST /reports", Adds: true, Fields: reportFields, Needs: []string{"name", "chart", "question", "time_zone"}, Text: "Saves a report, on a dashboard too when dashboard_id is set."},
	{Name: "reports_update", Title: "Change a report", Route: "PUT /reports/{report}", From: "/reports/{report} report", Fields: reportFields, Hide: []string{"dashboard_id"}, Optional: []string{"dashboard_id"}, Text: "Changes a report, also on dashboards."},
	{Name: "reports_delete", Title: "Delete a report", Route: "DELETE /reports/{report}", Text: "Deletes a report, and takes it off dashboards."},
	{Name: "reports_email", Title: "Email a report regularly", Route: "POST /reports/{report}/emails", Reaches: true, Fields: mailingFields, Needs: []string{"every", "hour", "time_zone"}, Defaults: map[string]any{"day": 1}, Text: "Sends a report by email every day, week, or month."},
	{Name: "reports_update_email", Title: "Change a regular email", Route: "PUT /report-emails/{email}", Reaches: true, Fields: mailingFields, Text: "Changes when a report or dashboard is emailed, and to whom."},
	{Name: "reports_delete_email", Title: "Stop a regular email", Route: "DELETE /report-emails/{email}", Text: "Stops emailing a report or dashboard."},
	{Name: "reports_test_email", Title: "Try out a regular email", Route: "POST /report-emails/{email}/tests", Adds: true, Text: "Sends the email to the person who is connected, and to nobody else."},
	{Name: "dashboards_get", Title: "Open a dashboard", Route: "GET /dashboards/{dashboard}", Fields: map[string]string{"period": periods}, Text: "Shows which reports are on a dashboard. reports_run has the figures of each."},
	{Name: "dashboards_create", Title: "Make a dashboard", Route: "POST /dashboards", Adds: true, Fields: boardFields, Needs: []string{"time_zone"}, Text: "Makes a dashboard, empty or from a ready-made one."},
	{Name: "dashboards_update", Title: "Change a dashboard", Route: "PUT /dashboards/{dashboard}", From: "/dashboards/{dashboard} dashboard", Called: map[string]string{"tiles": "/.tiles"}, Fields: map[string]string{"shared": boardFields["shared"], "tiles": boardFields["tiles"]}, Hide: []string{"ready", "time_zone"}, Text: "Changes the name of a dashboard, who sees it, and its reports."},
	{Name: "dashboards_delete", Title: "Delete a dashboard", Route: "DELETE /dashboards/{dashboard}", Text: "Deletes a dashboard. Its reports stay."},
	{Name: "dashboards_email", Title: "Email a dashboard regularly", Route: "POST /dashboards/{dashboard}/emails", Reaches: true, Fields: mailingFields, Needs: []string{"every", "hour", "time_zone"}, Defaults: map[string]any{"day": 1}, Text: "Sends a dashboard by email every day, week, or month."},
}

var boardFields = map[string]string{
	"ready": "The ID of a ready-made dashboard from reports_list, or empty. It brings its own name and reports, and only the person who is connected sees it until dashboards_update shares it.", "time_zone": zone, "shared": "True to let other staff see it.",
	"tiles": "The reports in order. width is from 1 to 4, where 4 is the whole row.",
}

const pairs = "Pairs of variants, up to 100, by the IDs that Slate knows them by under Sync."

var additionFields = map[string]string{"mode": "nothing, new, or all.", "rules": rulesText, "any_rule": anyRule, "live": "True to put them on sale there right away, and false to add them as drafts."}

var syncTools = []Tool{
	{Name: "sync_get", Title: "See how sync is doing", Route: "GET /sync", Text: "Shows the connected systems, what is running, and what needs attention."},
	{Name: "sync_list_products", Title: "List synced products", Route: "GET /sync/products", Fields: map[string]string{"show": "waiting, refused, alone, missing, paused, or nothing for all."}, Text: "Lists products as sync knows them. " + page},
	{Name: "sync_get_product", Title: "Open a synced product", Route: "GET /sync/products/{product}", Hide: []string{"match"}, Text: "Shows what each connected system has for a product, and the changes that went between them."},
	{Name: "sync_pause_product", Title: "Pause a product's sync", Route: "PUT /sync/products/{product}", Text: "Stops or resumes keeping one product the same everywhere."},
	{Name: "sync_retry_product", Title: "Send a product again", Route: "POST /sync/products/{product}/retries", Text: "Sends what failed for a product again."},
	{Name: "sync_list_selling", Title: "See where products are sold", Route: "GET /sync/selling", Fields: map[string]string{"connection": "The ID of the system that show is about.", "show": "With a connection: absent, there, wanted, unwanted, or fitting."}, Text: "Lists products with the connected systems that they are for sale in. " + page},
	{Name: "sync_set_selling", Title: "Choose where products are sold", Route: "POST /sync/selling", Reaches: true, Hide: []string{"everything", "selection"}, Needs: []string{"product_ids", "choices[].choice", "choices[].connection_id"}, Fields: map[string]string{"product_ids": "The products to change, up to 1,000.", "choices": "For each system, on, off, or rules to leave it to the connection's own rules."}, Text: "Puts products on sale in connected systems, or keeps them out."},
	{Name: "sync_list_matches", Title: "List likely matches", Route: "GET /sync/matches", Text: "Lists products in different systems that are probably the same. " + page},
	{Name: "sync_list_shared_codes", Title: "List products that share a code", Route: "GET /sync/matches/shared", Text: "Lists products whose code belongs to several others. " + page},
	{Name: "sync_match", Title: "Match two variants", Route: "POST /sync/matches", Needs: []string{"variant_id", "other_id"}, Text: "Says that two variants are the same, so that sync keeps them the same."},
	{Name: "sync_accept_matches", Title: "Accept likely matches", Route: "POST /sync/matches/suggested", Fields: map[string]string{"pairs": pairs}, Text: "Says that the products of each pair are the same."},
	{Name: "sync_reject_matches", Title: "Reject likely matches", Route: "POST /sync/matches/distinct", Fields: map[string]string{"pairs": pairs}, Text: "Says that the products of each pair aren't the same, so they aren't suggested again."},
	{Name: "sync_sort_shared_codes", Title: "Sort out products that share a code", Route: "POST /sync/matches/shared", Text: "Says which of the products that share a code are the same, and which aren't."},
	{Name: "sync_unmatch", Title: "Undo a match", Route: "POST /sync/matches/separate", Needs: []string{"product_id", "connection_id", "external_id"}, Text: "Makes what a connected system has a product of its own again."},
	{Name: "sync_compare", Title: "See how far systems differ", Route: "GET /sync/comparison", Fields: map[string]string{"show": "late for differences that are over but took too long."}, Text: "Lists where connected systems had something else than they should, and for how long. " + page},
	{Name: "sync_list_jobs", Title: "List sync jobs", Route: "GET /sync/jobs", Fields: map[string]string{"status": "running, succeeded, or failed."}, Text: "Lists what sync did lately. " + page},
	{Name: "sync_get_job", Title: "Open a sync job", Route: "GET /sync/jobs/{job}", Text: "Shows one sync job with the changes it made. " + page},
	{Name: "sync_check_now", Title: "Look for changes now", Route: "POST /sync/connections/{connection}/reads", Fields: map[string]string{"everything": "True to read everything again, which can take a while."}, Text: "Makes a connection look for changes now."},
	{Name: "sync_get_connection", Title: "Open a connection", Route: "GET /sync/connections/{connection}", Pick: []string{"connection", "locations", "places", "adding"}, Text: "Shows how a connected system is set up, without its passwords and keys."},
	{Name: "sync_list_channels", Title: "List a system's sales channels", Route: "GET /sync/connections/{connection}/channels", Text: "Asks a connected system where its products can be on sale."},
	{Name: "sync_switch_connection", Title: "Switch parts of a connection on or off", Route: "PUT /sync/connections/{connection}/switches", Optional: []string{"enabled", "sends", "orders", "chosen"}, Reaches: true, Fields: map[string]string{"enabled": "False to pause the connection.", "sends": "True to let Slate change products and stock there.", "orders": "True to copy its orders to Slate.", "chosen": "With sends, true to send only the products that staff chose."}, Text: "Pauses or resumes a connection, sending to it, or copying its orders. It takes one switch at a time."},
	{Name: "sync_set_additions", Title: "Choose which products a system gets", Route: "PUT /sync/connections/{connection}/additions", From: "/sync/connections/{connection} adding", Reaches: true, Fields: additionFields, Text: "Changes which products a connected system gets by itself."},
	{Name: "sync_count_additions", Title: "Try out which products a system gets", Route: "POST /sync/connections/{connection}/additions/counts", Reads: true, Fields: additionFields, Needs: []string{"mode"}, Text: "Says how many products would be added to a system, without saving anything."},
	{Name: "sync_approve", Title: "Let held changes through", Route: "POST /sync/connections/{connection}/approvals", Reaches: true, Text: "Lets changes through that sync held back because there were unusually many. Look at sync_get for what they are."},
	{Name: "sync_set_places", Title: "Match a system's locations", Route: "PUT /sync/connections/{connection}/places", Needs: []string{"places"}, Fields: map[string]string{"places": "Each of its places with a location of Slate, a new_name to add one, or neither to leave it out."}, Text: "Says which location in Slate goes with which place in a connected system."},
	{Name: "sync_get_rules", Title: "See the sync rules", Route: "GET /sync/rules", Hide: []string{"draft"}, Text: "Shows for each field which system decides, and how changes travel."},
	{Name: "sync_update_rules", Title: "Change the sync rules", Route: "PUT /sync/rules", Fields: map[string]string{"rules": "Every rule. connection_id is the system that decides, or null for Slate. mode is off, one_way, or two_ways. directions says for each connection's ID whether the field goes in, out, both, or none."}, Needs: []string{"rules[].field"}, Text: "Changes which system decides about each field. A wrong rule can overwrite what other systems have."},
}

var (
	placeFields = map[string]string{"address": "The address that parcels leave from, or empty fields for a place that sends none.", "sells_online": "True when the website can sell what is there.", "position": "Which location sends first, from the lowest number."}
	rateFields  = map[string]string{"countries": "Codes of two letters, or an empty list for everywhere.", "regions": "States or provinces, such as MI, or an empty list for all.", "excluded_regions": "States or provinces that don't get this rate.", "minimum_subtotal": "What a cart has to be worth, or 0.", "maximum_weight_grams": "The heaviest cart, or null."}
	taxFields   = map[string]string{"rate_ppm": "Parts per million, so 60000 is 6%.", "country": "A code of two letters.", "region": "A state or province, or empty for the whole country."}
	storeFields = map[string]string{"url": "The address of its own domain.", "site_url": "Where the website is, when that's somewhere else.", "price_list_id": "What shoppers pay, or null for the usual prices."}
)

var setupTools = []Tool{
	{Name: "delivery_get", Title: "See delivery rates and boxes", Route: "GET /settings", Text: "Lists what delivery costs shoppers, and the boxes that parcels go in."},
	{Name: "delivery_create_rate", Title: "Add a delivery rate", Route: "POST /settings/shipping-rates", Adds: true, Fields: rateFields, Needs: []string{"amount"}, Defaults: map[string]any{"active": true}, Text: "Adds a delivery rate, which shoppers can choose right away."},
	{Name: "delivery_update_rate", Title: "Change a delivery rate", Route: "PUT /settings/shipping-rates/{shipping_rate}", From: "/settings shipping_rates", Fields: rateFields, Text: "Changes a delivery rate for new orders."},
	{Name: "delivery_delete_rate", Title: "Delete a delivery rate", Route: "DELETE /settings/shipping-rates/{shipping_rate}", Text: "Deletes a delivery rate."},
	{Name: "delivery_create_box", Title: "Add a box", Route: "POST /settings/boxes", Adds: true, Text: "Adds a size of box to pick when buying labels."},
	{Name: "delivery_update_box", Title: "Change a box", Route: "PUT /settings/boxes/{box}", From: "/settings boxes", Text: "Changes a box."},
	{Name: "delivery_delete_box", Title: "Delete a box", Route: "DELETE /settings/boxes/{box}", Text: "Deletes a box."},
	{Name: "taxes_get", Title: "See tax rates", Route: "GET /settings/taxes", Text: "Lists the tax rates, and whether prices have the tax in them."},
	{Name: "taxes_set_included", Title: "Say whether prices include tax", Route: "PUT /settings/taxes", Text: "Says whether the prices of the store have the tax in them. This changes what every shopper pays."},
	{Name: "taxes_create_rate", Title: "Add a tax rate", Route: "POST /settings/tax-rates", Adds: true, Fields: taxFields, Needs: []string{"rate_ppm"}, Text: "Adds a tax rate, which new orders pay right away."},
	{Name: "taxes_update_rate", Title: "Change a tax rate", Route: "PUT /settings/tax-rates/{tax_rate}", From: "/settings/taxes tax_rates", Fields: taxFields, Text: "Changes a tax rate for new orders."},
	{Name: "taxes_delete_rate", Title: "Delete a tax rate", Route: "DELETE /settings/tax-rates/{tax_rate}", Text: "Deletes a tax rate. New orders don't pay it anymore."},
	{Name: "locations_list", Title: "List locations", Route: "GET /settings/locations", Text: "Lists the places where the store keeps stock."},
	{Name: "locations_create", Title: "Add a location", Route: "POST /settings/locations", Adds: true, Fields: placeFields, Text: "Adds a place where the store keeps stock."},
	{Name: "locations_update", Title: "Change a location", Route: "PUT /settings/locations/{location}", From: "/settings/locations locations", Fields: placeFields, Text: "Changes a location."},
	{Name: "locations_delete", Title: "Delete a location", Route: "DELETE /settings/locations/{location}", Text: "Deletes a location that has no stock."},
	{Name: "email_test", Title: "Send a test email", Route: "POST /email/tests", Adds: true, Text: "Sends a test email to the person who is connected, and says what is wrong when that fails."},
	{Name: "stores_list", Title: "List stores", Route: "GET /stores", Text: "Lists the stores that this Slate runs, with their addresses."},
	{Name: "stores_create", Title: "Add a store", Route: "POST /stores", Adds: true, Fields: storeFields, Text: "Adds a store that shares its products, stock, and customers with the others."},
	{Name: "stores_update", Title: "Change a store", Route: "PUT /stores/{store}", From: "/stores others", Fields: storeFields, Text: "Changes the name and addresses of a store that isn't the first one."},
	{Name: "modules_list", Title: "List modules", Route: "GET /modules", Hide: []string{"industry"}, Pick: []string{"modules"}, Text: "Lists what Slate can do besides the basics, what is on, and the settings, without passwords and keys."},
	{Name: "modules_update", Title: "Switch a module on or off", Route: "PUT /modules/{module}", From: "/modules modules", Texts: []string{"module"}, Reaches: true, Refuses: secrets, Fields: map[string]string{"values": "Settings to change, by key. Passwords and keys can only be entered in the admin."}, Text: "Switches a module on or off, or changes its settings. Switching off a way to pay takes it away from shoppers."},
	{Name: "modules_switch_on_industry", Title: "Switch on a kind of store's modules", Route: "POST /modules/industries/{industry}", Texts: []string{"industry"}, Text: "Switches on what one kind of store has a use for: games, secondhand, repairs, printing, or wholesale."},
	{Name: "setup_get_step", Title: "See a step of the setup", Route: "GET /setup/{step}", Texts: []string{"step"}, Text: "Shows a step of the guided setup, by its ID from home_get."},
	{Name: "setup_skip_step", Title: "Skip a step of the setup", Route: "PUT /setup/{step}/waiver", Texts: []string{"step"}, Text: "Takes a step off the list of what is left to set up."},
	{Name: "setup_restore_step", Title: "Put a step of the setup back", Route: "DELETE /setup/{step}/waiver", Texts: []string{"step"}, Text: "Puts a skipped step back on the list."},
	{Name: "imports_list", Title: "See what was imported", Route: "GET /import", Text: "Lists imports from files and other platforms, with what went wrong. Files are uploaded in the admin."},
	{Name: "imports_copy_collections", Title: "Copy collections from a connected system", Route: "POST /import/collections", Adds: true, Text: "Copies the collections of a connected system, such as Shopify."},
	{Name: "staff_list", Title: "List staff", Route: "GET /staff", Pick: []string{"users", "roles"}, Text: "Lists who works here, and their roles."},
	{Name: "staff_list_roles", Title: "List roles", Route: "GET /staff/roles", Text: "Lists the roles, and what each one may do."},
	{Name: "monitor_get", Title: "See how the server is doing", Route: "GET /monitor", Text: "Shows memory, disk, the database, and background work."},
	{Name: "updates_get", Title: "See whether Slate is up to date", Route: "GET /updates", Text: "Shows which version of Slate runs, and whether there is a newer one. Updates are installed in the admin."},
	{Name: "updates_check", Title: "Look for a new version", Route: "POST /updates/looks", Adds: true, Text: "Looks for a new version of Slate now. It installs nothing."},
	{Name: "backups_get", Title: "See how backups are going", Route: "GET /backups", Pick: []string{"plan", "backups", "state"}, Text: "Shows when backups are made, the last ones, whether their copies arrived, and what is wrong, if anything. The schedule and the places are set up in the admin."},
	{Name: "backups_make", Title: "Make a backup now", Route: "POST /backups", Adds: true, Text: "Asks the server for a backup, which it copies to its other places. The store stays open. backups_get follows it."},
	{Name: "integrations_list", Title: "See API keys and webhooks", Route: "GET /integrations", Text: "Lists the names of API keys, the webhooks, and the events that didn't arrive."},
	{Name: "integrations_retry_event", Title: "Send a webhook event again", Route: "POST /integrations/deliveries/{delivery}/retry", Text: "Sends an event again that a webhook didn't get."},
	{Name: "site_get", Title: "See the site's releases", Route: "GET /site", Text: "Lists the versions of the website that were uploaded, and which one is live."},
	{Name: "site_activate_release", Title: "Go back to another release", Route: "POST /site/releases/{release}/activate", Reaches: true, Text: "Makes another uploaded version of the website the live one, right away."},
}

// secrets turns away what only belongs in the admin. Whatever is in a conversation may
// be kept by whoever runs the assistant.
func secrets(ctx context.Context, parts map[string]string, given map[string]any) error {
	m, ok := module.From(ctx).Find(parts["module"])
	if !ok {
		return nil
	}

	for _, field := range m.Info().Settings {
		if _, sent := asObject(given["values"])[field.Key]; sent && field.Kind == module.Secret {
			return mistaken("%s is a secret, so nobody should put it in a conversation. Someone can enter it in the admin, under Modules.", field.Label)
		}
	}

	return nil
}
