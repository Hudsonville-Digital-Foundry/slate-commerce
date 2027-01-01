package mcp

const page = "Lists come in pages, and page asks for the next one."

var homeTools = []Tool{
	{
		Name: "home_get", Title: "See the Home page", Route: "GET /",
		Text: "Shows what the admin's Home page has: how the store is doing, what needs attention, and what is left to set up.",
	},
	{
		Name: "whats_new_list", Title: "See what's new in Slate", Route: "GET /whats-new",
		Text: "Lists what changed in each version of Slate, for what this person works with.",
	},
	{
		Name: "account_get", Title: "See their own account", Route: "GET /account", Pick: []string{"offered", "chosen"},
		Text: "Shows which alerts this person can get by email, and which they chose.",
	},
	{
		Name: "account_update_alerts", Title: "Choose their own alerts", Route: "PUT /account/alerts",
		Text:   "Sets which alerts this person gets by email.",
		Fields: map[string]string{"alerts": "All alerts they want: orders, low_stock, repairs, applications, or sync."},
	},
	{
		Name: "customers_find", Title: "Find a customer quickly", Route: "GET /lookups/customers",
		Text: "Finds a few customers by name, email address, or phone number, and returns their IDs.",
	},
	{
		Name: "customers_create", Title: "Add a customer", Route: "POST /lookups/customers", Adds: true,
		Text: "Adds a customer. Nobody gets an email about it.",
	},
	{
		Name: "variants_find", Title: "Find a variant quickly", Route: "GET /lookups/variants",
		Text: "Finds a few variants that can be on a shelf, by title, SKU, or barcode, and returns their IDs. It leaves out bundles.",
	},
	{
		Name: "goods_find", Title: "Find what a discount or a reward can be for", Route: "GET /lookups/goods",
		Text: "Finds a few products, tags, and collections by name. goods_id is the id that applies_to takes for a product or a collection.",
	},
}

const (
	addressText = "Where to send it. country is a code of two letters, and region is a state or province, such as MI."
	unitPrice   = "What one costs. Leave it out, or send null, for the customer's own price."
	itemUnits   = "How many of each, by the ID of the order's item, such as {\"12\": 1}."
	parcel      = "How large the parcel is, in the unit."
)

var orderTools = []Tool{
	{
		Name: "orders_list", Title: "List orders", Route: "GET /orders",
		Text: "Lists orders, the newest first, 25 at a time. " + page,
		Fields: map[string]string{
			"search":      "Part of the order number, or a whole email address or PO number.",
			"status":      "pending, open, completed, or canceled.",
			"payment":     "pending, authorized, partially_paid, paid, partially_refunded, refunded, voided, expired, or overdue.",
			"fulfillment": "unfulfilled, partial, or fulfilled.",
			"source":      "Where the order was placed, as the orders themselves say.",
			"store_id":    "Only the orders of one store.",
		},
	},
	{
		Name: "orders_get", Title: "Open an order", Route: "GET /orders/{order}",
		Text: "Shows an order with its items, payments, refunds, parcels, and labels.",
	},
	{
		Name: "orders_update", Title: "Change an order's note", Route: "PUT /orders/{order}", From: "/orders/{order} order", Optional: []string{"clear_attention"},
		Text: "Changes the staff note on an order, and can take its warning away.",
		Fields: map[string]string{
			"note": "The whole note, which only staff see.", "clear_attention": "True once someone took care of what the order's attention says.",
		},
	},
	{
		Name: "orders_send", Title: "Mark an order as sent", Route: "POST /orders/{order}/fulfillments", Reaches: true,
		Text: "Records that items were sent, and emails the customer. It doesn't buy a label.",
		Fields: map[string]string{
			"quantities": itemUnits + " Leave it out to send everything that is left.", "tracking_company": "The carrier.", "service": "What the carrier calls this kind of delivery, such as Express.",
		},
	},
	{
		Name: "orders_quote_label", Title: "Ask what a label costs", Route: "POST /orders/{order}/label-quotes", Reads: true,
		Text: "Asks the shipping provider for the prices of a parcel. It buys nothing.",
		Fields: map[string]string{
			"location_id": "Where the parcel leaves from.", "quantities": itemUnits + " Leave it out for everything that is left.",
			"length": parcel, "width": parcel, "height": parcel, "weight": "How heavy the parcel is, in weight_unit.",
		},
	},
	{
		Name: "orders_buy_label", Title: "Buy a shipping label", Route: "POST /orders/{order}/labels", Reaches: true,
		Text: "Buys a label, which costs the store money, marks the items as sent, and emails the customer.",
		Fields: map[string]string{
			"provider": "The provider from the quote.", "quote": "The quote's own ID.", "rate": "The ID of the price that was chosen.",
		},
	},
	{
		Name: "orders_void_label", Title: "Void a shipping label", Route: "DELETE /orders/{order}/labels/{label}", Reaches: true,
		Text: "Asks the provider for the money back for a label that isn't used. Its items have to be sent again.",
	},
	{
		Name: "orders_start", Title: "Look up what an order needs", Route: "GET /orders/create",
		Text:   "Shows what there is to know before entering an order for a customer: their address, their price list, and how they pay. Without a customer, it finds some to choose from.",
		Fields: map[string]string{"customer": "The customer's ID.", "search": "A name, a business, or an email address."},
	},
	{
		Name: "orders_find_variants", Title: "Find what to put on an order", Route: "GET /orders/variants",
		Text:   "Finds variants by title or SKU, also of drafts, with how many are free.",
		Fields: map[string]string{"customer": "The ID of the customer who the order is for."},
	},
	{
		Name: "orders_quote", Title: "Work out an order's total", Route: "POST /orders/quotes", Reads: true,
		Text:   "Works out prices, tax, and the total of an order without placing it.",
		Fields: map[string]string{"address": addressText, "lines[].unit_price": unitPrice, "shipping_total": "What the delivery costs."},
		Needs:  []string{"customer_id", "lines", "lines[].quantity", "lines[].variant_id"},
	},
	{
		Name: "orders_create", Title: "Place an order for a customer", Route: "POST /orders", Adds: true, Reaches: true,
		Text:   "Places an order for a customer, holds the stock for it, and emails them how to pay.",
		Fields: map[string]string{"address": addressText, "lines[].unit_price": unitPrice, "shipping_total": "What the delivery costs, or 0.", "note": "A note that only staff see."},
		Needs:  []string{"customer_id", "lines", "lines[].quantity", "lines[].variant_id", "address", "shipping_total"},
	},
	{
		Name: "orders_mark_paid", Title: "Record a payment", Route: "POST /orders/{order}/payments", Reaches: true,
		Text:   "Records that an order was paid outside of Slate, and emails the customer. It charges nobody.",
		Fields: map[string]string{"method": "check, transfer, cash, or other."},
	},
	{
		Name: "orders_remind", Title: "Remind a customer to pay", Route: "POST /orders/{order}/reminders", Reaches: true,
		Text: "Emails the customer again about an order that they still have to pay.",
	},
	{
		Name: "orders_refund", Title: "Refund an order", Route: "POST /orders/{order}/refunds", Reaches: true,
		Text: "Gives money back to the customer, to what they paid with or as store credit. This can't be undone.",
		Fields: map[string]string{
			"amount": "How much to give back.", "restock": itemUnits + " These go back on the shelf.", "as_credit": "True for store credit instead of money.",
		},
		Needs: []string{"amount"},
	},
	{
		Name: "orders_cancel", Title: "Cancel an order", Route: "POST /orders/{order}/cancel", Reaches: true,
		Text: "Cancels an order, puts its items back in stock, and gives the money back when it was paid. This can't be undone.",
	},
}

const (
	rulesText = "What has to be true of a product. field is tag, title, product_type, vendor, variant_title, price, compare_at_price, weight, or stock. " +
		"operator is is, is_not, contains, contains_not, starts_with, ends_with, more_than, less_than, is_set, or is_not_set. values are texts, with prices in the smallest unit and weights in grams."
	anyRule     = "True when one rule is enough, and false when all of them have to hold."
	handleText  = "The part of the address that is about this, such as blue-mug. Slate makes one up when it's empty."
	picturesOf  = "Images and videos, the main one first. An image needs an address on the web that anyone can open, or one that Slate has already."
	statusOf    = "draft, active, or archived. Shoppers only see active ones."
	optionsText = "The names of what shoppers choose between, such as [\"Size\", \"Color\"]. It's empty for a product with one variant."
)

var productFields = map[string]string{
	"status": statusOf, "handle": handleText, "media": picturesOf, "options": optionsText,
	"description":                "HTML, such as <p> and <ul>.",
	"collection_ids":             "The collections that staff put it in. Collections with rules find products by themselves.",
	"plan_ids":                   "The ways to subscribe to it.",
	"store_ids":                  "The stores that sell it.",
	"subscription_only":          "True when shoppers can't buy it just once.",
	"tax_code":                   "One of the tax provider's codes, or empty for its usual one.",
	"condition":                  "new, used, or refurbished, for the feeds that Google and others read. Empty works it out from the option called Condition.",
	"variants":                   "Every variant that the product should have. One that is left out of the list is deleted.",
	"variants[].id":              "The ID of a variant that is there already, and nothing for a new one.",
	"variants[].option_values":   "One for each option, in the same order.",
	"variants[].cost":            "What the store pays for one, or null when nobody knows.",
	"variants[].bundle":          "What one of this is made of, by variant_id and quantity. Slate then works out its stock. Leave it out for a usual variant.",
	"variants[].image_url":       "One of the product's images, or empty.",
	"variants[].one_of_a_kind":   "True for a single copy with photos of its own, such as a graded card.",
	"variants[].photos":          "Photos of this very copy, for something that is one of a kind.",
	"variants[].track_inventory": "False for something that never runs out.",
}

var (
	productHidden   = []string{"id", "media[].thumbnail_url", "media[].video", "variants[].downloads", "variants[].photos[].thumbnail_url"}
	variantDefaults = map[string]any{"variants[].track_inventory": true, "variants[].requires_shipping": true, "variants[].taxable": true, "variants[].option_values": []any{}}
	collectionField = map[string]string{
		"rules": rulesText, "any_rule": anyRule, "handle": handleText, "description": "HTML, such as <p> and <ul>.",
		"sort": "newest, oldest, title, -title, price, or -price.",
	}
)

var productTools = []Tool{
	{
		Name: "products_list", Title: "List products", Route: "GET /products",
		Text:   "Lists products with their variants, prices, and how many are free to sell. " + page,
		Fields: map[string]string{"search": "Part of a title, or a SKU or barcode.", "status": statusOf, "store_id": "Only what one store sells."},
	},
	{
		Name: "products_get", Title: "Open a product", Route: "GET /products/{product}", Pick: []string{"product", "listings", "plans", "gone", "is_card"},
		Text: "Shows everything about a product. Its stock is in inventory_list.",
	},
	{
		Name: "products_create", Title: "Add a product", Route: "POST /products", Adds: true, From: "/products/create product",
		Text:   "Adds a product, as a draft unless status says otherwise. Its stock starts at 0.",
		Fields: productFields, Hide: productHidden, Defaults: variantDefaults, Needs: []string{"title", "variants[].price"},
	},
	{
		Name: "products_update", Title: "Change a product", Route: "PUT /products/{product}", From: "/products/{product} product",
		Text:   "Changes a product, and what shoppers see right away when it's active. A variant with an id keeps what the call says nothing about.",
		Fields: productFields, Hide: productHidden, Defaults: variantDefaults, Needs: []string{"variants[].price"},
		Optional: []string{"collection_ids", "plan_ids", "store_ids", "subscription_only", "tax_code", "condition"},
	},
	{
		Name: "products_delete", Title: "Delete a product", Route: "DELETE /products/{product}",
		Text: "Deletes a product for good. Earlier orders keep it. Setting its status to archived hides it instead.",
	},
	{
		Name: "products_preview", Title: "Get a product's address in the shop", Route: "GET /products/{product}/preview",
		Text: "Returns the address of a product's page in the shop. While it's a draft, the address has a token that shows it anyway.",
	},
	{
		Name: "videos_create", Title: "Link a video", Route: "POST /videos", Adds: true, Hide: []string{"video"}, Needs: []string{"link"},
		Text: "Takes a link to YouTube or Vimeo, and returns the url to put in a product's media.",
	},
	{Name: "videos_get", Title: "See how a video is doing", Route: "GET /videos/{video}", Text: "Shows whether a video is ready to play."},
	{Name: "videos_retry", Title: "Convert a video again", Route: "POST /videos/{video}/conversions", Text: "Tries again after converting a video failed."},
	{
		Name: "tax_codes_list", Title: "List tax codes", Route: "GET /tax-codes",
		Text: "Lists the tax provider's codes for kinds of products.",
	},
	{
		Name: "products_get_listing", Title: "See a marketplace listing", Route: "GET /products/{product}/listings/{connection}",
		Text:   "Shows how a product is for sale on a marketplace such as eBay, or what it would need.",
		Fields: map[string]string{"variant": "The ID of one variant, or nothing for the whole product."},
	},
	{
		Name: "listings_find_categories", Title: "Find a marketplace category", Route: "GET /listings/{connection}/categories",
		Text: "Finds categories of a marketplace by name.",
	},
	{
		Name: "listings_get_requirements", Title: "See what a category asks for", Route: "GET /listings/{connection}/requirements",
		Text: "Shows which details a marketplace wants for a category.", Fields: map[string]string{"category": "The category's ID."},
	},
	{
		Name: "products_list_on_marketplace", Title: "Sell a product on a marketplace", Route: "PUT /products/{product}/listings/{connection}", Reaches: true, Optional: []string{"variant_id"},
		Text: "Puts a product up for sale on a marketplace, or changes how it is listed there. Anyone can see it.",
	},
	{
		Name: "products_end_listing", Title: "End a marketplace listing", Route: "DELETE /listings/{listing}", Reaches: true,
		Text: "Takes a product off sale on a marketplace. It stays in Slate.",
	},

	{Name: "collections_list", Title: "List collections", Route: "GET /collections", Text: "Lists the collections that products are in."},
	{
		Name: "collections_get", Title: "Open a collection", Route: "GET /collections/{collection}", Pick: []string{"collection", "products"},
		Text: "Shows a collection, its rules, and its products. " + page,
	},
	{
		Name: "collections_create", Title: "Add a collection", Route: "POST /collections", Adds: true, Fields: collectionField, Defaults: map[string]any{"sort": "newest"},
		Text: "Adds a collection. With rules, it fills itself with the products that fit.",
	},
	{
		Name: "collections_update", Title: "Change a collection", Route: "PUT /collections/{collection}", From: "/collections/{collection} collection", Fields: collectionField,
		Text: "Changes a collection.",
	},
	{Name: "collections_delete", Title: "Delete a collection", Route: "DELETE /collections/{collection}", Text: "Deletes a collection. Its products stay."},
	{
		Name: "collections_count", Title: "Try out rules", Route: "POST /collections/counts", Reads: true, Needs: []string{"rules"},
		Text: "Says how many products some rules would find, without saving them.", Fields: map[string]string{"rules": rulesText, "any_rule": anyRule},
	},
	{Name: "collections_add_product", Title: "Put a product in a collection", Route: "POST /collections/{collection}/products", Text: "Puts a product in a collection."},
	{
		Name: "collections_remove_product", Title: "Take a product out of a collection", Route: "DELETE /collections/{collection}/products/{product}",
		Text: "Takes a product out of a collection. One that the rules find stays.",
	},

	{
		Name: "inventory_list", Title: "List stock", Route: "GET /inventory",
		Text:   "Lists variants with their stock at each location: on_hand is what's on the shelf, and reserved is promised to orders. " + page,
		Fields: map[string]string{"search": "Part of a title, or a SKU or barcode."},
	},
	{
		Name: "inventory_get", Title: "See what happened to stock", Route: "GET /inventory/{variant}",
		Text: "Lists every change to the stock of one variant, with who did it and why.",
	},
	{
		Name: "inventory_set", Title: "Set a stock count", Route: "PUT /inventory", Optional: []string{"reason"},
		Text:   "Sets how many of a variant are on the shelf at one location. Connected systems get the new count too.",
		Fields: map[string]string{"on_hand": "The new count, and not the difference.", "reason": "Why it changed, for the history."},
	},

	{
		Name: "reviews_list", Title: "List product reviews", Route: "GET /reviews",
		Text: "Lists what customers wrote about products. " + page, Fields: map[string]string{"status": "pending, published, or rejected."},
	},
	{
		Name: "reviews_update", Title: "Publish or answer a review", Route: "PUT /reviews/{review}", From: "/reviews?id={review} reviews", Reaches: true,
		Text: "Publishes or rejects a review, and sets the store's reply below it. Anyone can read a published review.",
	},
	{Name: "reviews_delete", Title: "Delete a review", Route: "DELETE /reviews/{review}", Text: "Deletes a review for good."},
}
