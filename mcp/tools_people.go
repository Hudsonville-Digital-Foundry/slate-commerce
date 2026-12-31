package mcp

var discountFields = map[string]string{
	"value":             "For percentage, hundredths of a percent, so 1000 is 10%. For fixed_amount, an amount of money. For free_shipping, 0.",
	"codes":             "What shoppers type at checkout. It needs at least one.",
	"minimum_subtotal":  "What a cart has to be worth, or 0.",
	"usage_limit":       "How often it can be used in all, or null for no limit.",
	"title":             "What staff call it.",
	"applies_to":        "What it's good for, or an empty list for everything. Each one has a kind, which is product, tag, or collection, and an id, or a tag for a tag. goods_find looks them up.",
	"applies_to[].kind": "product, tag, or collection.", "applies_to[].id": "The ID of the product or the collection.", "applies_to[].tag": "The tag, when kind is tag.",
	"applies_to[].name": "Left out. Slate fills it in.", "highest_price": "The most that an item can cost to count, or 0 for no limit.",
	"most_off": "The most that comes off an order, or 0 for no limit.",
}

var customerTools = []Tool{
	{
		Name: "customers_list", Title: "List customers", Route: "GET /customers",
		Text: "Lists customers with what they spent. " + page, Fields: map[string]string{"search": "Part of a name, an email address, or a phone number."},
	},
	{
		Name: "customers_get", Title: "Open a customer", Route: "GET /customers/{customer}",
		Text: "Shows a customer with their orders, addresses, store credit, and whether they get marketing emails.",
	},
	{Name: "customers_update", Title: "Change a customer's note", Route: "PUT /customers/{customer}", Text: "Replaces the staff note about a customer."},
	{
		Name: "customers_change_credit", Title: "Change store credit", Route: "POST /customers/{customer}/credit", Needs: []string{"amount"},
		Text: "Takes off store credit that a customer spent in person, or corrects their balance.",
		Fields: map[string]string{
			"kind": "used when they spent it, which takes the amount off, or adjusted for a correction.", "amount": "For used, what they spent. For adjusted, what to add, or a negative number to take off.",
			"note": "Why, for the history.",
		},
	},
	{
		Name: "customers_set_marketing", Title: "Subscribe or unsubscribe a customer", Route: "PUT /customers/{customer}/subscription",
		Text: "Records that a customer asked staff to be added to a store's marketing emails, or taken off. Only the customer can give that consent.",
	},

	{Name: "discounts_list", Title: "List discounts", Route: "GET /discounts", Text: "Lists discounts with their codes and how often they were used. " + page},
	{
		Name: "discounts_create", Title: "Add a discount", Route: "POST /discounts", Adds: true, Fields: discountFields, Needs: []string{"codes", "title"}, Defaults: map[string]any{"active": true},
		Text: "Adds a discount code, which works right away unless active is false or starts_at is later.",
	},
	{
		Name: "discounts_update", Title: "Change a discount", Route: "PUT /discounts/{discount}", From: "/discounts discounts", Called: map[string]string{"codes": "codes[].code"}, Fields: discountFields,
		Text: "Changes a discount.",
	},
	{Name: "discounts_delete", Title: "Delete a discount", Route: "DELETE /discounts/{discount}", Text: "Deletes a discount. Its codes stop working."},

	{
		Name: "subscriptions_list", Title: "List subscriptions", Route: "GET /subscriptions",
		Text: "Lists the subscriptions of customers. " + page, Fields: map[string]string{"status": "active, paused, or canceled."},
	},
	{Name: "subscriptions_get", Title: "Open a subscription", Route: "GET /subscriptions/{subscription}", Text: "Shows a subscription, when its next order comes, and its orders so far."},
	{Name: "subscriptions_skip", Title: "Skip the next order", Route: "POST /subscriptions/{subscription}/skips", Reaches: true, Text: "Skips the next order of a subscription, and emails the customer."},
	{Name: "subscriptions_pause", Title: "Pause a subscription", Route: "POST /subscriptions/{subscription}/pause", Reaches: true, Text: "Pauses a subscription until someone resumes it, and emails the customer."},
	{Name: "subscriptions_resume", Title: "Resume a subscription", Route: "DELETE /subscriptions/{subscription}/pause", Reaches: true, Text: "Resumes a paused subscription, whose orders are charged again, and emails the customer."},
	{Name: "subscriptions_cancel", Title: "Cancel a subscription", Route: "POST /subscriptions/{subscription}/cancellation", Reaches: true, Text: "Ends a subscription for good, and emails the customer."},
	{Name: "subscription_plans_list", Title: "List subscription plans", Route: "GET /subscription-plans", Text: "Lists the ways that products can be subscribed to."},
	{
		Name: "subscription_plans_create", Title: "Add a subscription plan", Route: "POST /subscription-plans", Adds: true, Fields: planFields, Defaults: map[string]any{"active": true}, Needs: []string{"name", "count", "unit"},
		Text: "Adds a way to subscribe. Products get it with their plan_ids.",
	},
	{
		Name: "subscription_plans_update", Title: "Change a subscription plan", Route: "PUT /subscription-plans/{subscription_plan}", From: "/subscription-plans plans", Fields: planFields,
		Text: "Changes a plan for new subscribers.",
	},
	{
		Name: "subscription_plans_delete", Title: "Delete a subscription plan", Route: "DELETE /subscription-plans/{subscription_plan}",
		Text: "Deletes a plan. Subscriptions that have it go on.",
	},

	{Name: "wholesale_list_accounts", Title: "List business accounts", Route: "GET /wholesale", Text: "Lists the businesses that buy wholesale, and how many applications wait. " + page},
	{Name: "wholesale_get_account", Title: "Open a business account", Route: "GET /wholesale/accounts/{company}", Text: "Shows a business account with its people, orders, and price list."},
	{
		Name: "wholesale_create_account", Title: "Add a business account", Route: "POST /wholesale/accounts", Adds: true, Fields: companyFields,
		Text: "Adds a business account. The people who buy for it are added after that.",
	},
	{
		Name: "wholesale_update_account", Title: "Change a business account", Route: "PUT /wholesale/accounts/{company}", From: "/wholesale/accounts/{company} company", Fields: companyFields,
		Text: "Changes a business account, including what it pays and when.",
	},
	{Name: "wholesale_delete_account", Title: "Delete a business account", Route: "DELETE /wholesale/accounts/{company}", Text: "Deletes a business account without orders. Its people stay customers."},
	{
		Name: "wholesale_add_price_list_for_account", Title: "Give an account its own prices", Route: "POST /wholesale/accounts/{company}/price-list",
		Text: "Makes a price list for one account, on top of the one it has.",
	},
	{Name: "wholesale_add_person", Title: "Add a person to an account", Route: "POST /wholesale/accounts/{company}/people", Text: "Lets someone buy for a business account, by their email address."},
	{Name: "wholesale_remove_person", Title: "Remove a person from an account", Route: "DELETE /wholesale/accounts/{company}/people/{customer}", Text: "Takes someone off a business account. They stay a customer."},
	{
		Name: "wholesale_list_applications", Title: "List applications", Route: "GET /wholesale/applications",
		Text: "Lists businesses that asked for an account, and the settings for applications. " + page, Fields: map[string]string{"status": "pending, approved, or declined."},
	},
	{Name: "wholesale_get_application", Title: "Open an application", Route: "GET /wholesale/applications/{company_application}", Text: "Shows a business that asked for an account."},
	{
		Name: "wholesale_approve_application", Title: "Approve an application", Route: "POST /wholesale/applications/{company_application}/approval", Reaches: true, Fields: companyFields,
		Text: "Opens an account for a business that asked, and emails them.",
	},
	{
		Name: "wholesale_decline_application", Title: "Decline an application", Route: "POST /wholesale/applications/{company_application}/rejection", Reaches: true, Needs: []string{"tell"},
		Text: "Declines an application, and emails the business when tell is true.", Fields: map[string]string{"reply": "What the email says, besides that the answer is no."},
	},
	{Name: "wholesale_delete_application", Title: "Delete an application", Route: "DELETE /wholesale/applications/{company_application}", Text: "Deletes an application for good."},
	{
		Name: "wholesale_update_application_settings", Title: "Change how businesses apply", Route: "PUT /wholesale/applications/settings", From: "/wholesale/applications settings",
		Text: "Changes whether the store takes applications, the text above the form, and who gets an email about them.",
	},
	{Name: "wholesale_list_price_lists", Title: "List price lists", Route: "GET /wholesale/price-lists", Text: "Lists the price lists for businesses and stores. " + page},
	{Name: "wholesale_get_price_list", Title: "Open a price list", Route: "GET /wholesale/price-lists/{price_list}", Text: "Shows a price list, and the products with prices of their own. " + page},
	{
		Name: "wholesale_create_price_list", Title: "Add a price list", Route: "POST /wholesale/price-lists", Adds: true, Fields: priceListFields,
		Text: "Adds a price list.",
	},
	{
		Name: "wholesale_update_price_list", Title: "Change a price list", Route: "PUT /wholesale/price-lists/{price_list}", From: "/wholesale/price-lists/{price_list} price_list", Fields: priceListFields, Hide: []string{"based_on_id"},
		Text: "Changes a price list, for everyone who has it.",
	},
	{Name: "wholesale_delete_price_list", Title: "Delete a price list", Route: "DELETE /wholesale/price-lists/{price_list}", Text: "Deletes a price list that nobody has anymore."},
	{Name: "wholesale_get_product_prices", Title: "See a product's prices on a list", Route: "GET /wholesale/price-lists/{price_list}/products/{product}", Text: "Shows what a price list has for one product: prices, quantities, and cases."},
	{
		Name: "wholesale_set_product_prices", Title: "Set a product's prices on a list", Route: "PUT /wholesale/price-lists/{price_list}/products/{product}",
		Text: "Sets what a price list has for one product.",
		Fields: map[string]string{
			"items": "One for each variant that has something of its own.", "items[].prices": "The price of one, from a quantity on. An empty list uses the list's usual discount.",
			"items[].minimum_quantity": "The fewest that they can order.", "items[].case_quantity": "How many come in a case. They order whole cases.",
		},
		Needs: []string{"items[].variant_id", "items[].prices[].price", "items[].prices[].quantity"},
	},

	{Name: "rewards_get", Title: "See the points program", Route: "GET /rewards", Text: "Shows how customers earn points, the rewards, and the levels."},
	{Name: "rewards_get_customer", Title: "See a customer's points", Route: "GET /rewards/customers/{customer}", Text: "Shows a customer's points, level, and which rewards they can get."},
	{Name: "rewards_redeem", Title: "Give a reward", Route: "POST /rewards/customers/{customer}/redemptions", Needs: []string{"reward_id"}, Text: "Trades a customer's points for a reward.", Fields: map[string]string{"as_credit": "True to put it in their account for later: money becomes store credit, and anything else a coupon code for the website. False when staff give it in person now."}},
	{Name: "rewards_return_coupon", Title: "Take back a coupon", Route: "DELETE /rewards/customers/{customer}/coupons/{coupon}", Text: "Gives a customer their points back for a coupon that they haven't used. rewards_get_customer lists them. The code stops working."},
	{Name: "rewards_adjust_points", Title: "Correct a customer's points", Route: "POST /rewards/customers/{customer}/adjustments", Needs: []string{"points"}, Text: "Adds points to a customer, or takes them off with a negative number."},
	{
		Name: "rewards_update_program", Title: "Change the points program", Route: "PUT /rewards/program", From: "/rewards program", Text: "Changes how customers earn points.",
		Fields: map[string]string{"rate_milli": "Thousandths of a point for each dollar, so 1000 is one point.", "level_months": "How many months of spending count for a level, or 0 for all.", "skipped_connections": "Connected systems whose orders earn nothing."},
	},
	{Name: "rewards_set_birthday", Title: "Set a customer's birthday", Route: "PUT /rewards/customers/{customer}/birthday", Text: "Saves a customer's birthday.", Fields: map[string]string{"birthday": "A month and a day, such as 12-31."}},
	{Name: "rewards_set_referrer", Title: "Say who sent a customer", Route: "POST /rewards/customers/{customer}/referral", Text: "Records which customer brought this one. Both get points after the first order."},
	{Name: "rewards_create_level", Title: "Add a level", Route: "POST /rewards/levels", Adds: true, Fields: levelFields, Needs: []string{"spend", "multiplier_milli"}, Text: "Adds a level that customers reach by spending."},
	{Name: "rewards_update_level", Title: "Change a level", Route: "PUT /rewards/levels/{level}", From: "/rewards levels", Fields: levelFields, Text: "Changes a level."},
	{Name: "rewards_delete_level", Title: "Delete a level", Route: "DELETE /rewards/levels/{level}", Text: "Deletes a level. Customers keep the points they earned with it."},
	{Name: "rewards_create", Title: "Add a reward", Route: "POST /rewards", Adds: true, Fields: rewardFields, Needs: []string{"points"}, Defaults: map[string]any{"active": true}, Text: "Adds something that customers can get for their points."},
	{Name: "rewards_update", Title: "Change a reward", Route: "PUT /rewards/{reward}", From: "/rewards rewards", Fields: rewardFields, Text: "Changes a reward."},
	{Name: "rewards_delete", Title: "Delete a reward", Route: "DELETE /rewards/{reward}", Text: "Deletes a reward. Customers keep what they got for their points."},
}

var (
	planFields      = map[string]string{"unit": "day, week, month, or year.", "count": "How many units are between orders.", "percent_off": "Hundredths of a percent, so 1000 is 10%."}
	companyFields   = map[string]string{"payment_days": "How many days they have to pay, or 0 to pay at checkout.", "price_list_id": "What they pay, or null for the usual prices.", "tax_exempt": "True when they don't pay sales tax.", "tax_certificate": "The number on their tax certificate."}
	priceListFields = map[string]string{"percent_off": "Hundredths of a percent, so 1000 is 10%.", "minimum_order": "What an order has to be worth, or 0.", "allows_discounts": "True when discount codes work on top."}
	levelFields     = map[string]string{"spend": "What a customer has to spend to reach it.", "multiplier_milli": "Thousandths, so 1500 is one and a half times the points."}
	rewardFields    = map[string]string{
		"points": "What it costs.", "kind": "amount for money off or something that staff hand over, percentage, or free_item.",
		"amount": "For amount, what it's worth in money, or 0 for something that staff hand over.", "percent_off": "For percentage, hundredths of a percent, so 1000 is 10%.",
		"applies_to":        "What it's good for, or an empty list for everything. Each one has a kind, which is product, tag, or collection, and an id, or a tag for a tag. goods_find looks them up.",
		"applies_to[].kind": "product, tag, or collection.", "applies_to[].id": "The ID of the product or the collection.", "applies_to[].tag": "The tag, when kind is tag.",
		"applies_to[].name": "Left out. Slate fills it in.", "highest_price": "The most that an item can cost to count, or 0 for no limit.",
		"most_off": "For percentage, the most that comes off, or 0 for no limit.",
	}
)
