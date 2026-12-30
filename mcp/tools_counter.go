package mcp

const (
	cardCondition = "nm, lp, mp, hp, or dmg, or empty for a graded card."
	lotShow       = "Nothing for what is in stock, all, or waiting for prices that someone has to look at."
	inTrade       = "What the store sells one for."
	wordCondition = "Such as Like New, Good, or Near Mint."
)

var copyFields = map[string]string{
	"copies[].condition": cardCondition, "copies[].price": "What one costs, or null to work it out from the market.",
	"copies[].follows_market": "True to change the price along with the market.", "copies[].grader": "Who graded it, such as PSA, with the grade in grade.",
	"copies[].photos": "Photos of a graded copy. Leave it out to keep the ones it has.",
	"lot_id":          "The lot of singles that it came in with, or 0.", "source": "The catalog that has the card, from singles_find_cards.", "source_id": "The card's ID in that catalog.",
	"card": "What the card is, for one that no catalog has.",
}

var singleTools = []Tool{
	{
		Name: "singles_list", Title: "List single cards", Route: "GET /singles",
		Text: "Lists trading cards with their condition, price, market price, and stock. " + page, Fields: map[string]string{"show": lotShow, "condition": cardCondition},
	},
	{Name: "singles_find_cards", Title: "Find a card in a catalog", Route: "GET /singles/create", Pick: []string{"games", "results", "problem", "locations", "conditions", "languages", "graders"}, Text: "Finds trading cards in the catalog of a game, to add one to the stock.", Fields: map[string]string{"set": "The code of a set.", "number": "The number on the card."}},
	{Name: "singles_get_card", Title: "See a card's prices", Route: "GET /singles/card", Text: "Shows a card's finishes, what it sells for on the market, and the copies that the store has."},
	{Name: "singles_create", Title: "Add cards to the stock", Route: "POST /singles", Adds: true, Fields: copyFields, Needs: []string{"copies", "copies[].quantity", "location_id"}, Text: "Adds copies of a card to the stock, which puts them on sale."},
	{Name: "singles_update", Title: "Change a card's price", Route: "PUT /singles/{single}", From: "/singles?show=all&id={single} singles", Called: map[string]string{"price": "variant.price"}, Text: "Changes the price of a card in one condition, or lets it follow the market."},
	{Name: "singles_follow_market", Title: "Let many prices follow the market", Route: "PUT /singles/following", Optional: []string{"condition", "game", "search", "show"}, Fields: map[string]string{"show": lotShow, "condition": cardCondition, "follow": "True to follow the market, and false to keep the prices as they are."}, Text: "Switches following the market on or off for every card that the filters find. Without filters, that is all of them."},
	{Name: "singles_get_pricing", Title: "See the price rules for cards", Route: "GET /singles/pricing", Text: "Shows how the store works out what it asks and pays for cards."},
	{Name: "singles_update_pricing", Title: "Change the price rules for cards", Route: "PUT /singles/pricing", Fields: map[string]string{"offer_rules[].from": "The lowest market price that this is for.", "offer_rules[].below": "The market price where it stops, or null.", "offer_rules[].cash_percent": "What the store pays in cash, or 0 for cards that it doesn't buy."}, From: "/singles/pricing rules", Text: "Changes how the store works out what it asks and pays for cards. Prices that follow the market change within minutes."},
	{Name: "singles_list_scans", Title: "See the pile of scanned cards", Route: "GET /singles/scans", Pick: []string{"scans", "lot", "locations"}, Text: "Lists the cards that this person scanned and hasn't added to the stock yet."},
	{Name: "singles_find_scan_card", Title: "Look up a card for the pile", Route: "GET /singles/scans/cards", Text: "Finds a card that the scanner got wrong."},
	{Name: "singles_update_scan", Title: "Correct a scanned card's details", Route: "PUT /singles/scans/{scan}", From: "/singles/scans?id={scan} scans", Fields: map[string]string{"condition": cardCondition}, Text: "Changes the condition, price, or quantity of a card in the pile."},
	{Name: "singles_set_scan_card", Title: "Correct which card was scanned", Route: "PUT /singles/scans/{scan}/card", Text: "Says which card a scan in the pile really is."},
	{Name: "singles_delete_scan", Title: "Take a card off the pile", Route: "DELETE /singles/scans/{scan}", Text: "Takes one scan off the pile."},
	{Name: "singles_clear_scans", Title: "Throw the pile away", Route: "DELETE /singles/scans", Text: "Throws away every scan in this person's pile. This can't be undone."},
	{Name: "singles_add_scans", Title: "Add the pile to the stock", Route: "POST /singles/scans/intake", Needs: []string{"location_id"}, Text: "Adds a part of the pile to the stock, and says how much is left. More calls add the rest."},
	{Name: "singles_offer_scans", Title: "Make an offer for the pile", Route: "POST /singles/scans/offer", Needs: []string{"customer_id", "location_id"}, Text: "Turns the pile into a trade-in offer for a customer. Nothing is paid yet."},
	{Name: "singles_list_lots", Title: "List lots of cards", Route: "GET /singles/lots", Text: "Lists cards that are sold together, with what they cost and brought in. " + page},
	{Name: "singles_get_lot", Title: "Open a lot", Route: "GET /singles/lots/{lot}", Text: "Shows a lot with its cards and totals.", Fields: map[string]string{"show": lotShow, "condition": cardCondition}},
	{Name: "singles_create_lot", Title: "Make a lot", Route: "POST /singles/lots", Adds: true, Fields: lotFields, Defaults: map[string]any{"percent": 100}, Needs: []string{"name"}, Text: "Makes an empty lot."},
	{Name: "singles_update_lot", Title: "Change a lot", Route: "PUT /singles/lots/{lot}", From: "/singles/lots/{lot} lot", Fields: lotFields, Text: "Changes a lot's name, note, or price."},
	{Name: "singles_delete_lot", Title: "Delete a lot", Route: "DELETE /singles/lots/{lot}", Text: "Deletes a lot. Its cards go back on sale."},
	{
		Name: "singles_add_to_lot", Title: "Put cards in a lot", Route: "POST /singles/lots/{lot}/cards", Text: "Puts cards of the store in a lot, which takes them off sale: one card by its variant, or everything that the filters find.",
		Fields: map[string]string{"variant_id": "One card, with quantity.", "keep": "How many copies of each stay in the store.", "most": "The most copies of each to take, or 0 for no limit.", "maximum_price": "Leaves out cards that cost more.", "show": lotShow, "condition": cardCondition},
	},
	{Name: "singles_set_lot_quantity", Title: "Change how many are in a lot", Route: "PUT /singles/lots/{lot}/cards/{card}", Text: "Sets how many copies of a card are in a lot, and 0 takes it out."},
	{Name: "singles_copy_lot", Title: "Copy a lot", Route: "POST /singles/lots/{lot}/copies", Adds: true, Text: "Makes a new lot with the same cards, as far as they are in stock."},
	{Name: "singles_sell_lot", Title: "Mark a lot as sold", Route: "POST /singles/lots/{lot}/sale", Needs: []string{"price"}, Text: "Records that a lot was sold outside of Slate, and takes its cards out of the stock."},
	{Name: "singles_undo_lot_sale", Title: "Undo the sale of a lot", Route: "DELETE /singles/lots/{lot}/sale", Text: "Puts the cards of a sold lot back in the stock."},
	{Name: "singles_quote_lot_order", Title: "Work out the order for a lot", Route: "POST /singles/lots/{lot}/order-quotes", Reads: true, Fields: map[string]string{"address": addressText}, Needs: []string{"customer_id"}, Text: "Works out what a customer pays for a lot with tax and delivery, without placing an order."},
	{Name: "singles_order_lot", Title: "Sell a lot with an order", Route: "POST /singles/lots/{lot}/order", Reaches: true, Fields: map[string]string{"address": addressText}, Needs: []string{"customer_id", "price", "address", "shipping_total"}, Text: "Places an order for a lot, and emails the customer how to pay."},
	{Name: "tcgplayer_get", Title: "See the TCGplayer file", Route: "GET /singles/tcgplayer", Text: "Shows the last file from TCGplayer, what sold there, and what would change."},
	{Name: "tcgplayer_update_settings", Title: "Change what goes to TCGplayer", Route: "PUT /singles/tcgplayer/settings", From: "/singles/tcgplayer settings", Fields: map[string]string{"percent": "What TCGplayer asks, compared to the store's price.", "keep": "How many copies of each stay out of it.", "most": "The most copies of each to list, or 0 for no limit."}, Text: "Changes which prices and quantities the file for TCGplayer has."},
	{Name: "tcgplayer_record_sales", Title: "Take TCGplayer sales off the stock", Route: "PUT /singles/tcgplayer/files/{file}/sales", Text: "Takes what sold on TCGplayer off the stock."},
	{Name: "tcgplayer_close_file", Title: "Say what became of the TCGplayer file", Route: "PUT /singles/tcgplayer/files/{file}", Text: "Records whether someone uploaded the file to TCGplayer, or dropped it.", Fields: map[string]string{"live": "True once it's uploaded, and false when it was dropped."}},
}

var lotFields = map[string]string{
	"cost": "What the store paid for it.", "percent": "What it costs, as a percentage of what its cards cost.", "price": "A price of its own, or null to use percent.", "buyer": "Who it is for.",
}

var counterTools = []Tool{
	{
		Name: "trade_ins_list", Title: "List trade-ins", Route: "GET /trade-ins",
		Text: "Lists what customers brought to trade, and what the store pays for used things. " + page, Fields: map[string]string{"status": "offered, accepted, or declined."},
	},
	{Name: "trade_ins_start", Title: "Look up what a trade-in needs", Route: "GET /trade-ins/create", Pick: []string{"rates", "locations", "offers"}, Text: "Shows the locations, and the rates that say what the store pays."},
	{Name: "trade_ins_get", Title: "Open a trade-in", Route: "GET /trade-ins/{trade_in}", Text: "Shows a trade-in with its items."},
	{Name: "trade_ins_create", Title: "Make a trade-in offer", Route: "POST /trade-ins", Adds: true, Fields: tradeInFields, Hide: []string{"items[].key"}, Needs: tradeInNeeds, Text: "Saves an offer for what a customer brought. Nothing is paid until it's decided."},
	{Name: "trade_ins_update", Title: "Change a trade-in offer", Route: "PUT /trade-ins/{trade_in}", From: "/trade-ins/{trade_in} trade_in", Fields: tradeInFields, Hide: []string{"items[].key"}, Needs: tradeInNeeds, Text: "Changes an offer that isn't decided yet. The items replace the ones that were there."},
	{Name: "trade_ins_decide", Title: "Finish a trade-in", Route: "POST /trade-ins/{trade_in}/decision", Needs: []string{"payout"}, Fields: map[string]string{"payout": "cash, credit, or check, or empty when the customer said no."}, Text: "Records what the customer decided. When they accept, the items go into stock, and credit goes on their account. This can't be undone."},
	{Name: "trade_ins_add_to_lot", Title: "Put a trade-in's cards in a lot", Route: "POST /trade-ins/{trade_in}/lot", Text: "Puts the single cards of an accepted trade-in in a lot."},
	{Name: "trade_ins_set_rate", Title: "Set what the store pays", Route: "POST /trade-in-rates", Needs: []string{"cash_ppm", "credit_ppm"}, Fields: map[string]string{"cash_ppm": "The part of the selling price that it pays in cash, so 400000 is 40%.", "credit_ppm": "The same for store credit.", "condition": wordCondition, "minimum_price": "Only for items that sell for this much or more.", "minimum_stock": "Only when the store has this many already."}, Text: "Sets what the store pays for a kind of item, also when there was a rate already."},
	{Name: "trade_ins_delete_rate", Title: "Delete a trade-in rate", Route: "DELETE /trade-in-rates/{trade_in_rate}", Text: "Deletes a rate, so the usual one counts again."},

	{Name: "consignments_list", Title: "List consignments", Route: "GET /consignments", Fields: map[string]string{"state": "selling, ended, or finished."}, Text: "Lists what the store sells for other people. " + page},
	{Name: "consignments_start", Title: "Look up what a consignment needs", Route: "GET /consignments/create", Pick: []string{"locations", "share_ppm", "waiting_days", "ends_on"}, Text: "Shows the locations, and the store's usual terms."},
	{Name: "consignments_get", Title: "Open a consignment", Route: "GET /consignments/{consignment}", Text: "Shows an agreement with its items, what sold, and what went back."},
	{
		Name: "consignments_create", Title: "Take in a consignment", Route: "POST /consignments", Adds: true, Hide: []string{"items[].key"}, Text: "Makes an agreement to sell things for a customer, and puts them in stock.",
		Fields: map[string]string{"items[].share_ppm": "The owner's part of a sale, so 600000 is 60%.", "items[].condition": wordCondition, "waiting_days": "How long after a sale the owner gets paid."},
		Needs:  []string{"customer_id", "location_id", "ends_on", "items", "items[].title", "items[].quantity", "items[].price", "items[].share_ppm", "waiting_days"},
	},
	{Name: "consignments_update", Title: "Change a consignment", Route: "PUT /consignments/{consignment}", From: "/consignments/{consignment} consignment", Called: map[string]string{"ends_on": "ends_at day"}, Text: "Changes when an agreement ends, its note, and how long the owner waits for their money."},
	{Name: "consignments_return_item", Title: "Give an item back", Route: "POST /consignment-items/{item}/returns", Needs: []string{"quantity"}, Hide: []string{"price"}, Text: "Records that the owner took items back, and takes them out of the stock."},
	{Name: "consignments_sell_item", Title: "Record a sale of an item", Route: "POST /consignment-items/{item}/sales", Needs: []string{"quantity", "price"}, Text: "Records that items sold outside of Slate, and what the owner has coming."},
	{Name: "consignments_set_share", Title: "Change the owner's part", Route: "PUT /consignment-items/{item}", Fields: map[string]string{"share_ppm": "The owner's part of a sale, so 600000 is 60%."}, Text: "Changes the owner's part of an item that hasn't sold yet."},
	{Name: "consignors_list", Title: "List owners of consigned items", Route: "GET /consignors", Text: "Lists the people whose items the store sells, with what it owes them."},
	{Name: "consignors_get", Title: "Open an owner's account", Route: "GET /consignors/{customer}", Text: "Shows what the store owes an owner, and what it paid. " + page},
	{Name: "consignors_record_payout", Title: "Record a payout", Route: "POST /consignors/{customer}/payouts", Needs: []string{"amount", "method"}, Fields: map[string]string{"method": "cash, check, or credit."}, Text: "Records that the store paid an owner. Paying with credit adds it to their store credit."},
	{Name: "consignors_correct", Title: "Correct an owner's balance", Route: "POST /consignors/{customer}/corrections", Needs: []string{"amount"}, Fields: map[string]string{"amount": "What to add, or a negative number to take off."}, Text: "Corrects what the store owes an owner."},
}

var (
	tradeInFields = map[string]string{"items[].variant_id": "The variant it is, or null for something that the store doesn't sell yet.", "items[].price": inTrade, "items[].cash": "What it pays for one in cash.", "items[].credit": "What it pays for one in store credit.", "items[].condition": wordCondition}
	tradeInNeeds  = []string{"customer_id", "location_id", "items", "items[].title", "items[].quantity", "items[].price", "items[].cash", "items[].credit"}
)

var repairFields = map[string]string{
	"items[].kind": "labor or part.", "items[].variant_id": "The part in stock that it uses, or null for one that isn't kept.", "due_on": "A day, such as 2027-03-24, or empty.",
	"deposit": "What the customer pays up front, or 0.", "guides": "The IDs of repair guides whose labor and parts to add.", "belongings": "What came with the device.",
	"problem": "What the customer says is wrong.", "findings": "What was wrong and what helped, for staff.", "notify": "True to tell the customer about it by email or text.",
	"text_phone": "Where the customer gets texts about it, or empty.", "technician_id": "Who repairs it, or null.",
}

var repairTools = []Tool{
	{Name: "repairs_list", Title: "List repairs", Route: "GET /repairs", Fields: map[string]string{"status": repairStatus}, Text: "Lists repairs. " + page},
	{Name: "repairs_start", Title: "Look up what a repair needs", Route: "GET /repairs/create", Pick: []string{"locations", "staff", "taxable", "taxes_included"}, Text: "Shows the locations and technicians to choose from."},
	{Name: "repairs_get", Title: "Open a repair", Route: "GET /repairs/{repair}", Text: "Shows a repair with its estimate, parts, payments, and history."},
	{Name: "repairs_create", Title: "Take in a repair", Route: "POST /repairs", Adds: true, Reaches: true, Fields: repairFields, Needs: []string{"customer_id", "location_id", "items[].kind", "items[].title", "items[].price", "items[].quantity", "items[].taxable"}, Text: "Takes in something to repair. The customer hears about it when notify is true."},
	{Name: "repairs_update", Title: "Change a repair", Route: "PUT /repairs/{repair}", From: "/repairs/{repair} repair", Called: map[string]string{"due_on": "due_at day", "guides": "/.guides[].id"}, Reaches: true, Fields: repairFields, Optional: []string{"notify", "due_on", "key"}, Needs: []string{"items[].kind", "items[].title", "items[].price", "items[].quantity", "items[].taxable"}, Text: "Changes a repair, such as its estimate. The items replace the ones that were there."},
	{Name: "repairs_set_status", Title: "Move a repair along", Route: "PUT /repairs/{repair}/status", Reaches: true, Fields: map[string]string{"status": repairStatus, "notify": "True to tell the customer by email or text."}, Text: "Changes where a repair stands. With notify, a customer whose repair is estimated is asked to approve it, and one whose repair is ready hears that they can pick it up."},
	{Name: "repairs_add_note", Title: "Add a note to a repair", Route: "POST /repairs/{repair}/notes", Adds: true, Text: "Adds a note to a repair's history, which only staff see."},
	{Name: "repairs_record_payment", Title: "Record a payment for a repair", Route: "POST /repairs/{repair}/payments", Needs: []string{"amount", "method"}, Fields: map[string]string{"method": "cash, check, credit, or register.", "amount": "What they paid, or a negative number for money that went back."}, Text: "Records that a customer paid for a repair. It charges nobody, except that credit comes off their store credit."},

	{Name: "guides_list", Title: "List repair guides", Route: "GET /guides", Text: "Lists the guides that staff wrote about repairs. " + page},
	{Name: "guides_get", Title: "Read a repair guide", Route: "GET /guides/{repair_guide}", Text: "Shows a repair guide with its labor, parts, and earlier versions."},
	{Name: "guides_match", Title: "Find help for a repair", Route: "GET /guides/matches", Text: "Finds guides and earlier repairs that look like a problem.", Fields: map[string]string{"repair": "The ID of the repair that this is for, or nothing."}},
	{Name: "guides_create", Title: "Write a repair guide", Route: "POST /guides", Adds: true, Fields: guideFields, Needs: []string{"title", "body"}, Text: "Adds a repair guide for staff."},
	{Name: "guides_update", Title: "Change a repair guide", Route: "PUT /guides/{repair_guide}", From: "/guides/{repair_guide}/edit guide", Called: map[string]string{"title": "article.current_revision.title", "body": "article.current_revision.body"}, Fields: guideFields, Text: "Changes a repair guide. Its earlier versions are kept."},
	{Name: "guides_delete", Title: "Delete a repair guide", Route: "DELETE /guides/{repair_guide}", Text: "Deletes a repair guide for good, also from the website."},

	{Name: "parts_list", Title: "List repair parts", Route: "GET /parts", Text: "Lists parts with their stock, suppliers, and how many repairs wait for. " + page},
	{Name: "parts_create", Title: "Add a part", Route: "POST /parts", Adds: true, Fields: partFields, Needs: []string{"cost"}, Text: "Adds a part, from a product or as a new one."},
	{Name: "parts_update", Title: "Change a part", Route: "PUT /parts/{part}", From: "/parts?id={part} parts", Optional: []string{"title", "sku", "price", "variant_id"}, Hide: []string{"title", "sku", "price", "variant_id"}, Fields: map[string]string{"reorder_level": partFields["reorder_level"], "cost": partFields["cost"]}, Text: "Changes a part's supplier, cost, and when to order more."},
	{Name: "parts_delete", Title: "Take a part off the list", Route: "DELETE /parts/{part}", Text: "Takes a product off the list of parts. The product stays."},
	{Name: "parts_list_orders", Title: "List orders for parts", Route: "GET /parts/orders", Text: "Lists what was ordered from suppliers. " + page},
	{Name: "parts_suggest_order", Title: "See which parts to order", Route: "GET /parts/orders/create", Text: "Suggests what to order, from what runs out and what repairs wait for."},
	{Name: "parts_get_order", Title: "Open an order for parts", Route: "GET /parts/orders/{part_order}", Text: "Shows what was ordered from a supplier, and what arrived."},
	{Name: "parts_create_order", Title: "Record an order for parts", Route: "POST /parts/orders", Adds: true, Needs: []string{"items", "items[].variant_id", "items[].quantity", "items[].cost", "location_id"}, Text: "Records what someone orders from a supplier. Slate doesn't send it to them."},
	{Name: "parts_receive_order", Title: "Receive parts", Route: "POST /parts/orders/{part_order}/receipts", Needs: []string{"items", "items[].id", "items[].quantity"}, Fields: map[string]string{"items[].id": "The ID of the item on the order."}, Text: "Records what arrived, and adds it to the stock."},
	{Name: "parts_close_order", Title: "Close an order for parts", Route: "DELETE /parts/orders/{part_order}", Text: "Stops waiting for what hasn't arrived."},
	{Name: "suppliers_create", Title: "Add a supplier", Route: "POST /suppliers", Adds: true, Text: "Adds a supplier of parts."},
	{Name: "suppliers_update", Title: "Change a supplier", Route: "PUT /suppliers/{supplier}", From: "/parts suppliers", Text: "Changes a supplier's name or how to reach them."},

	{Name: "prints_list", Title: "List what has to be printed", Route: "GET /prints", Text: "Lists open orders with 3D prints, the oldest first, and how each print is doing. " + page},
	{Name: "prints_start", Title: "Print an order", Route: "POST /orders/{order}/prints", Text: "Sends the prints of an order to the print queue."},
	{Name: "prints_retry", Title: "Print something again", Route: "POST /prints/{print_job}/retries", Text: "Sends one print to the queue again."},
	{Name: "prints_cancel", Title: "Don't print something", Route: "DELETE /prints/{print_job}", Text: "Takes one print out of the queue. One that already started keeps going."},
	{Name: "print_files_list", Title: "List print files", Route: "GET /print-files", Text: "Lists which file makes which product. " + page},
	{Name: "print_files_create", Title: "Add a print file", Route: "POST /print-files", Adds: true, Fields: printFields, Needs: []string{"variant_id"}, Defaults: map[string]any{"makes": 1, "needs": 1}, Text: "Says which file to print for a variant. Orders print it from then on."},
	{Name: "print_files_match", Title: "Match SKUs with Printago", Route: "POST /print-files/matches", Text: "Matches every variant whose SKU is the same in Printago."},
	{Name: "print_files_find", Title: "Find a file in Bambuddy", Route: "GET /print-files/library", Text: "Finds sliced files in Bambuddy."},
	{Name: "print_files_get_plates", Title: "See the plates of a file", Route: "GET /print-files/library/{file}", Text: "Lists the plates of a file in Bambuddy."},
	{Name: "print_files_update", Title: "Change a print file", Route: "PUT /print-files/{print_file}", From: "/print-files?id={print_file} files", Called: map[string]string{"sku": "file_name"}, Fields: printFields, Text: "Changes what is printed for a variant."},
	{Name: "print_files_delete", Title: "Stop printing from a file", Route: "DELETE /print-files/{print_file}", Text: "Stops printing a variant from a file. What is in the queue stays."},
}

const repairStatus = "received, estimated, working, waiting_for_parts, ready, picked_up, or canceled."

var (
	guideFields = map[string]string{"body": "HTML, such as <p> and <ol>.", "note": "For staff only, also when the guide is on the website.", "device": "What it's about, such as Nintendo Switch.", "fault": "What's wrong with it.", "labor_price": "What the labor costs the customer."}
	partFields  = map[string]string{"variant_id": "A product that the store has, or null to add one with title, sku, and price.", "cost": "What the supplier asks.", "reorder_level": "Order more when this few are left, or null.", "reorder_quantity": "How many to order at a time."}
	printFields = map[string]string{"service": "bambuddy or printago.", "file_id": "The file in Bambuddy.", "plate": "Which plate of the file.", "makes": "How many pieces come out of one print.", "needs": "How many of those one product needs.", "sku": "The SKU in Printago."}
)

var eventTools = []Tool{
	{Name: "events_list", Title: "List event dates", Route: "GET /events", Fields: map[string]string{"past": "True for what's over, the latest first."}, Text: "Lists when events take place, and how many tickets are gone. " + page},
	{Name: "events_get_date", Title: "Open an event date", Route: "GET /events/dates/{date}", Text: "Shows one date of an event with everyone who has a ticket."},
	{Name: "events_book", Title: "Put someone on the list", Route: "POST /events/dates/{date}/bookings", Reaches: true, Needs: []string{"name", "quantity"}, Text: "Gives someone tickets for a date without charging them, and emails the tickets when there is an email address."},
	{Name: "events_get_check_in", Title: "See who is here", Route: "GET /check-in/{date}", Pick: []string{"date", "guests"}, Text: "Lists the guests of a date, and who has checked in."},
	{Name: "events_check_in", Title: "Check guests in", Route: "POST /check-in/{date}/scans", Needs: []string{"scans", "scans[].code", "scans[].at", "scans[].key"}, Fields: map[string]string{"scans[].code": "The code of the ticket, from the guest list.", "scans[].key": "Any unique text. Taking a check-in back uses the same one.", "scans[].at": "When they came in.", "scans[].out": "True to take a check-in back."}, Text: "Checks tickets in at the door, or takes a check-in back."},
	{Name: "events_add_date", Title: "Add a date to an event", Route: "POST /website/articles/{article}/dates", Adds: true, Reaches: true, Text: "Adds a date to an event, besides those that it repeats on."},
	{Name: "events_update_date", Title: "Move an event date", Route: "PUT /events/dates/{date}", From: "/events/dates/{date}", Called: map[string]string{"starts_at": "date.starts_at", "ends_at": "date.ends_at"}, Reaches: true, Fields: map[string]string{"seats": "How many people fit, or null for no limit."}, Text: "Changes when one date starts and ends, and how many people fit. The website shows it right away."},
	{Name: "events_cancel_date", Title: "Cancel an event date", Route: "POST /events/dates/{date}/cancellation", Reaches: true, Text: "Cancels a date, and emails everyone who has a ticket."},
	{Name: "events_restore_date", Title: "Put a canceled date back on", Route: "DELETE /events/dates/{date}/cancellation", Reaches: true, Text: "Puts a canceled date on again, and emails everyone who has a ticket."},
	{Name: "events_cancel_booking", Title: "Cancel a booking", Route: "DELETE /events/bookings/{booking}", Reaches: true, Text: "Cancels all tickets of a booking, and emails the guest. Money that was paid for them goes back with orders_refund."},
	{Name: "events_cancel_ticket", Title: "Cancel one ticket", Route: "DELETE /events/bookings/{booking}/tickets/{ticket}", Reaches: true, Text: "Cancels one ticket of a booking."},
}
