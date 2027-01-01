package feature_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/branding"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// rowsOf returns what some tables hold, without what every save may change.
func rowsOf(t testing.TB, client *laraveltest.Client, tables []string) string {
	t.Helper()
	all := map[string][]string{}
	for _, table := range tables {
		rows, err := db.Select[string](client.Context(), `select (to_jsonb(t) - 'id' - 'created_at' - 'updated_at' - 'saved_at')::text from `+table+` t order by 1`)
		must(t, err)
		all[table] = rows
	}
	kept, err := json.MarshalIndent(all, "", " ")
	must(t, err)

	return string(kept)
}

// An update replaces a whole record, so the tool first looks up what the assistant
// left out. This finds a page that shows something in another way than its form
// takes it, because that would change without anyone asking.
func TestAnUpdateKeepsWhatNobodyMentioned(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	variant := sell(t, ctx, "Blue mug", 1800, 4)
	location := mainLocation(t, ctx)
	claude := connect(t, client, staff(client, models.RoleOwner), true)
	for _, id := range []string{"trade_ins", "consignment", "repairs", "events", "wholesale", "rewards", "subscriptions", "singles"} {
		claude.try("modules_update", obj{"module": id, "enabled": true})
	}

	customer := claude.do("customers_create", obj{"first_name": "Ada", "email": "ada@example.com", "phone": "+16165550123"})["id"]

	for _, c := range []struct {
		create string
		with   obj
		update string
		id     string
		tables []string
	}{
		{"products_create", obj{"title": "Tee", "vendor": "Acme", "tags": []string{"a", "b"}, "options": []string{"Size"}, "description": "<p>Soft</p>", "metafields": obj{"specs.fabric": "cotton"}, "condition": "refurbished", "status": "active",
			"variants": []obj{{"option_values": []string{"S"}, "price": 2000, "sku": "S", "barcode": "123", "cost": 700, "weight_grams": 150, "compare_at_price": 2500, "taxable": false}, {"option_values": []string{"M"}, "price": 2100, "track_inventory": false}}},
			"products_update", "product_id", []string{"products", "variants", "product_media"}},
		{"collections_create", obj{"title": "Mugs", "description": "<p>All</p>", "rules": []obj{{"field": "title", "operator": "contains", "values": []string{"mug"}}}, "sort": "title"}, "collections_update", "collection_id", []string{"collections"}},
		{"discounts_create", obj{"title": "Ten", "codes": []string{"TEN"}, "kind": "percentage", "value": 1000, "minimum_subtotal": 500, "applies_to": []obj{{"kind": "tag", "tag": "mugs"}, {"kind": "product", "id": variant.ProductID}}, "highest_price": 2000, "most_off": 300, "usage_limit": 9, "starts_at": "2026-12-01T10:00:00Z", "ends_at": "2027-12-01T10:00:00Z", "active": true}, "discounts_update", "discount_id", []string{"discounts", "discount_codes"}},
		{"subscription_plans_create", obj{"name": "Monthly", "count": 1, "unit": "month", "percent_off": 10, "active": true}, "subscription_plans_update", "subscription_plan_id", []string{"subscription_plans"}},
		{"wholesale_create_price_list", obj{"name": "Shops", "percent_off": 20, "minimum_order": 10000, "allows_discounts": true}, "wholesale_update_price_list", "price_list_id", []string{"price_lists"}},
		{"wholesale_create_account", obj{"name": "Corner Shop", "note": "Nice", "payment_days": 30, "tax_exempt": true, "tax_certificate": "A1"}, "wholesale_update_account", "company_id", []string{"companies"}},
		{"rewards_create_level", obj{"name": "Gold", "spend": 50000, "multiplier_milli": 1500}, "rewards_update_level", "level_id", []string{"reward_levels"}},
		{"rewards_create", obj{"name": "Five off", "points": 100, "amount": 500, "active": true}, "rewards_update", "reward_id", []string{"rewards"}},
		{"rewards_create", obj{"name": "Ten percent", "points": 100, "kind": "percentage", "percent_off": 1000, "applies_to": []obj{{"kind": "tag", "tag": "mugs"}}, "highest_price": 2000, "most_off": 300, "active": true}, "rewards_update", "reward_id", []string{"rewards"}},
		{"trade_ins_create", obj{"customer_id": customer, "location_id": location, "note": "Box", "items": []obj{{"title": "Game", "condition": "good", "product_type": "Games", "quantity": 2, "cash": 300, "credit": 400, "price": 900}}}, "trade_ins_update", "trade_in_id", []string{"trade_ins", "trade_in_items"}},
		{"consignments_create", obj{"customer_id": customer, "location_id": location, "ends_on": "2027-06-01", "waiting_days": 14, "note": "Fragile", "items": []obj{{"title": "Lamp", "condition": "good", "price": 5000, "quantity": 1, "share_ppm": 600000}}}, "consignments_update", "consignment_id", []string{"consignments", "consignment_items"}},
		{"repairs_create", obj{"customer_id": customer, "location_id": location, "device": "Console", "problem": "No picture", "due_on": "2027-01-15", "serial": "X1", "items": []obj{{"kind": "labor", "title": "Work", "price": 4000, "quantity": 1, "taxable": true}}}, "repairs_update", "repair_id", []string{"repairs", "repair_items"}},
		{"guides_create", obj{"title": "HDMI", "body": "Solder it.", "device": "Console", "fault": "No picture", "labor_title": "Work", "labor_minutes": 60, "labor_price": 4000, "parts": []obj{{"variant_id": variant.ID, "quantity": 1}}}, "guides_update", "repair_guide_id", []string{"repair_guides", "repair_guide_parts"}},
		{"suppliers_create", obj{"name": "Parts Co", "contact": "555"}, "suppliers_update", "supplier_id", []string{"suppliers"}},
		{"parts_create", obj{"title": "Port", "sku": "PORT", "cost": 300, "price": 900, "reorder_level": 2, "reorder_quantity": 5, "supplier_sku": "P-1"}, "parts_update", "part_id", []string{"parts"}},
		{"segments_create", obj{"name": "Big", "conditions": []obj{{"field": "orders", "operator": "at_least", "value": "2"}}}, "segments_update", "segment_id", []string{"marketing_segments"}},
		{"campaigns_create", obj{"name": "Sale", "subject": "It's on", "preview_text": "Look", "blocks": []obj{{"kind": "text", "text": "Hello"}, {"kind": "product", "product_id": variant.ProductID}}}, "campaigns_update", "campaign_id", []string{"marketing_campaigns"}},
		{"texts_create_campaign", obj{"name": "Sale", "body": "It's on"}, "texts_update_campaign", "campaign_id", []string{"text_campaigns"}},
		{"website_create_article", obj{"kind": "event", "title": "Draft night", "body": "<p>Come</p>", "tags": []string{"x"}, "summary": "Cards", "event": obj{"starts_at": "2027-02-01T18:00:00-05:00", "ends_at": "2027-02-01T21:00:00-05:00", "place": "Shop", "seats": 20, "price": 1500, "time_zone": "America/Detroit", "per_booking": 4}}, "website_update_article", "article_id", []string{"articles", "events", "article_revisions", "event_dates"}},
		{"redirects_create", obj{"from": "/old", "to": "/new"}, "redirects_update", "redirect_id", []string{"redirects"}},
		{"reports_create", obj{"name": "Sales", "chart": "line", "time_zone": "America/Detroit", "shared": true, "question": obj{"source": "orders", "figures": []obj{{"id": "sales"}}, "period": obj{"id": "last_30_days"}, "groups": []obj{{"field": "placed_at", "step": "day"}}}}, "reports_update", "report_id", []string{"reports"}},
		{"delivery_create_rate", obj{"name": "Mail", "amount": 500, "countries": []string{"US"}, "excluded_regions": []string{"HI"}, "maximum_weight_grams": 900, "minimum_subtotal": 100, "active": true}, "delivery_update_rate", "shipping_rate_id", []string{"shipping_rates"}},
		{"delivery_create_box", obj{"name": "Small", "length": 9.5, "width": 6, "height": 3, "unit": "in", "weight_grams": 80}, "delivery_update_box", "box_id", []string{"boxes"}},
		{"taxes_create_rate", obj{"name": "Tax", "country": "US", "region": "MI", "rate_ppm": 60000, "applies_to_shipping": true}, "taxes_update_rate", "tax_rate_id", []string{"tax_rates"}},
		{"locations_create", obj{"name": "Barn", "sells_online": true, "position": 3, "address": obj{"address1": "1 Main", "city": "Hudsonville", "region": "MI", "country": "US", "postal_code": "49426"}}, "locations_update", "location_id", []string{"locations"}},
		{"stores_create", obj{"name": "Sodas", "url": "https://sodas.example", "email": "hi@sodas.example", "reply_to": "yo@sodas.example"}, "stores_update", "store_id", []string{"stores"}},
	} {
		t.Run(c.update, func(t *testing.T) {
			claude := assistant{t, claude.client}
			claude.do(c.create, c.with)
			id, err := db.SelectOne[int64](ctx, "select max(id) from "+c.tables[0])
			must(t, err)

			before := rowsOf(t, client, c.tables)
			claude.do(c.update, obj{c.id: id})

			if after := rowsOf(t, client, c.tables); after != before {
				t.Errorf("it was\n%s\nand now it's\n%s", before, after)
			}
		})
	}
}

func TestEveryLookUpWorks(t *testing.T) {
	client := tests.New(t)
	sell(t, client.Context(), "Blue mug", 1800, 4)
	claude := connect(t, client, staff(client, models.RoleOwner), true)
	for _, module := range claude.do("modules_list", obj{})["modules"].([]any) {
		claude.try("modules_update", obj{"module": module.(obj)["id"], "enabled": true})
	}

	// One person's assistants may only ask so much in a minute.
	claude = connect(t, client, staff(client, models.RoleOwner), false)
	for _, tool := range claude.ask("tools/list", nil)["result"].(obj)["tools"].([]any) {
		tool := tool.(obj)
		if tool["annotations"].(obj)["readOnlyHint"] != true || tool["inputSchema"].(obj)["required"] != nil {
			continue
		}
		if said, ok := claude.try(tool["name"].(string), obj{}); !ok && !strings.Contains(said, "is missing.") {
			t.Errorf("%s: %s", tool["name"], said)
		}
	}
}

// Settings and a few records that take more to set up keep what nobody mentioned too.
func TestAnUpdateOfSettingsKeepsWhatNobodyMentioned(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	location := mainLocation(t, ctx)
	_, bluesky := connectBluesky(t, client)
	removed := models.SocialAccount{StoreID: models.FirstStore, Network: "bluesky", Name: "@old", Account: "did:plc:2"}
	must(t, model.Create(ctx, &removed))

	owner := client.NewBrowser().ActingAs(new(staff(client, models.RoleOwner))).WithoutRedirects()
	logo := sendBrandFile(owner, "image", "logo.svg", drawing).AssertCreated().JSON[branding.File]()
	photo := sendBrandFile(owner, "image", "photo.png", pngLogo(t, 20)).AssertCreated().JSON[branding.File]()
	font := sendBrandFile(owner, "font", "font.ttf", fontWith("cmap", "fvar")).AssertCreated().JSON[branding.File]()

	claude := connect(t, client, staff(client, models.RoleOwner), true)
	for _, id := range []string{"events", "wholesale", "rewards", "singles", "social", "tcgplayer"} {
		claude.try("modules_update", obj{"module": id, "enabled": true})
	}
	last := func(table string) int64 {
		id, err := db.SelectOne[int64](ctx, "select max(id) from "+table)
		must(t, err)

		return id
	}

	claude.do("singles_create", obj{"location_id": location, "language": "en", "card": obj{"game": "Magic", "name": "Forest", "set_name": "Alpha", "number": "1"}, "copies": []obj{{"condition": "nm", "quantity": 2, "price": 450}}})
	claude.do("website_create_article", obj{"kind": "event", "title": "Draft night", "body": "<p>Come</p>", "event": obj{"starts_at": "2027-02-01T18:00:00-05:00", "place": "Shop", "seats": 20, "time_zone": "America/Detroit"}})
	claude.do("social_create", obj{"text": "New mugs", "link": "https://shop.example/mug", "accounts": []obj{{"id": bluesky.ID, "text": "Mugs, new"}, {"id": removed.ID}}})
	_, err := db.Exec(ctx, "update social_deliveries set social_account_id = null where social_account_id = ?", removed.ID)
	must(t, err)

	for _, c := range []struct {
		update string
		change obj
		keep   obj
		tables []string
	}{
		{"singles_update", obj{"single_id": last("card_variants"), "price": 500}, obj{"single_id": last("card_variants")}, []string{"card_variants", "variants"}},
		{"events_update_date", obj{"date_id": last("event_dates"), "seats": 12, "ends_at": "2027-02-01T21:00:00-05:00"}, obj{"date_id": last("event_dates")}, []string{"event_dates"}},
		{"website_update_branding", obj{"logo_id": logo.ID, "logo_png_id": photo.ID, "body_font_id": font.ID, "page_color": "#ffefce", "corners": "square"}, obj{}, []string{"brandings"}},
		{"website_update_emails", obj{"logo_id": photo.ID, "logo_size": "large", "centered": true, "pictures": false, "footer": "See you", "texts": obj{"order_sent": obj{"heading": "On its way", "message": "Thanks!"}}}, obj{}, []string{"email_designs"}},
		{"website_update_settings", obj{"product_path": "/p/{handle}", "stock_counts": "low", "low_stock": 4}, obj{}, []string{"storefront_settings"}},
		{"marketing_update_settings", obj{"sender": "ada@example.com", "reply_to": "ada@example.com", "postal_address": "1 Main", "signup_form": true}, obj{}, []string{"marketing_settings"}},
		{"texts_update_settings", obj{"birthdays": true, "birthday_text": "Happy birthday!", "rewards": false, "time_zone": "America/Detroit", "from_hour": 10}, obj{}, []string{"text_settings"}},
		{"wholesale_update_application_settings", obj{"takes_applications": true, "introduction": "Hi"}, obj{}, []string{"wholesale_settings"}},
		{"singles_update_pricing", obj{"percent": 95, "offer_rules": []obj{{"from": 0, "below": 100, "cash_percent": 10, "credit_percent": 20}}}, obj{}, []string{"card_pricing"}},
		{"tcgplayer_update_settings", obj{"percent": 105, "keep": 1}, obj{}, []string{"tcgplayer_settings"}},
		{"rewards_update_program", obj{"starts_at": "2026-12-01T00:00:00Z", "time_zone": "America/Detroit", "rate_milli": 1000, "join_points": 5, "birthday_points": 5, "friend_points": 5, "referrer_points": 5, "level_months": 12, "skipped_connections": []int{}}, obj{}, []string{"reward_programs"}},
	} {
		t.Run(c.update, func(t *testing.T) {
			claude := assistant{t, claude.client}
			claude.do(c.update, c.change)

			before := rowsOf(t, client, c.tables)
			claude.do(c.update, c.keep)
			if after := rowsOf(t, client, c.tables); after != before {
				t.Errorf("it was\n%s\nand now it's\n%s", before, after)
			}
		})
	}

	post := last("social_posts")
	claude.do("social_update", obj{"post_id": post, "text": "Newer mugs"})
	kept, err := model.Query[models.SocialDelivery]().WhereEq("social_post_id", post).Get(ctx)
	must(t, err)
	if len(kept) != 1 || *kept[0].SocialAccountID != bluesky.ID || kept[0].Text != "Mugs, new" {
		t.Fatalf("the post goes to %+v", kept)
	}
}

// A list doesn't show everything at first, such as cards that are sold out.
func TestAnUpdateFindsWhatAListLeavesOut(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	newScanner(t, client)
	location := mainLocation(t, ctx)
	owner := staff(client, models.RoleOwner)
	claude := connect(t, client, owner, true)
	claude.try("modules_update", obj{"module": "singles", "enabled": true})

	card := obj{"game": "Magic", "name": "Forest", "set_name": "Alpha", "number": "1"}
	claude.do("singles_create", obj{"location_id": location, "language": "en", "card": card, "copies": []obj{{"condition": "nm", "quantity": 1, "price": 450}}})
	_, err := db.Exec(ctx, "update inventory_levels set on_hand = 0")
	must(t, err)
	single, err := model.Query[models.CardVariant]().First(ctx)
	must(t, err)
	claude.do("singles_update", obj{"single_id": single.ID, "price": 500})
	client.AssertDatabaseHas("variants", db.Values{"id": single.VariantID, "price": 500})
	claude.do("singles_follow_market", obj{"follow": true, "show": "all"})
	client.AssertDatabaseHas("card_variants", db.Values{"id": single.ID, "follows_market": true})

	lot := models.Lot{StoreID: 1, Name: "Binder", Status: models.LotOpen, Percent: 100}
	must(t, lots.Save(ctx, &lot))
	scan(client.NewBrowser().ActingAs(&owner), "one", url.Values{"lot": {text(lot.ID)}}).AssertOK()
	scanned, err := model.Query[models.CardScan]().First(ctx)
	must(t, err)
	claude.do("singles_update_scan", obj{"scan_id": scanned.ID, "quantity": 3})
	client.AssertDatabaseHas("card_scans", db.Values{"id": scanned.ID, "quantity": 3, "condition": "nm", "lot_id": lot.ID})
}

func TestAnUpdateFindsAnOldTextCampaign(t *testing.T) {
	client := tests.New(t)
	claude := connect(t, client, staff(client, models.RoleOwner), true)
	claude.do("texts_create_campaign", obj{"name": "Sale", "body": "It's on"})
	old, err := model.Query[models.TextCampaign]().First(client.Context())
	must(t, err)
	for range 50 {
		must(t, model.Create(client.Context(), &models.TextCampaign{StoreID: old.StoreID, Name: "Later", Body: "Hi", Status: old.Status}))
	}

	claude.do("texts_update_campaign", obj{"campaign_id": old.ID, "name": "Big sale"})
	client.AssertDatabaseHas("text_campaigns", db.Values{"id": old.ID, "name": "Big sale", "body": "It's on"})
}

func TestAnUpdateOfARepairKeepsItsGuides(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	claude := connect(t, client, staff(client, models.RoleOwner), true)
	claude.try("modules_update", obj{"module": "repairs", "enabled": true})
	customer := claude.do("customers_create", obj{"first_name": "Ada", "email": "ada@example.com"})["id"]
	claude.do("guides_create", obj{"title": "HDMI", "body": "Solder it.", "device": "Console", "fault": "No picture"})
	guide, err := db.SelectOne[int64](ctx, "select max(id) from repair_guides")
	must(t, err)
	claude.do("repairs_create", obj{"customer_id": customer, "location_id": mainLocation(t, ctx), "device": "Console", "problem": "No picture", "guides": []int64{guide}})
	repair, err := db.SelectOne[int64](ctx, "select max(id) from repairs")
	must(t, err)

	claude.do("repairs_update", obj{"repair_id": repair, "note": "Call first"})
	client.AssertDatabaseHas("repairs", db.Values{"id": repair, "note": "Call first"})
	client.AssertDatabaseHas("repair_guide_uses", db.Values{"repair_id": repair, "repair_guide_id": guide})

	claude.do("repairs_update", obj{"repair_id": repair, "guides": []int64{}})
	client.AssertDatabaseCount("repair_guide_uses", 0)
}

func TestAnUpdateOfADashboardKeepsItsReports(t *testing.T) {
	client := tests.New(t)
	claude := connect(t, client, staff(client, models.RoleOwner), true)
	ready := claude.do("reports_list", obj{})["ready"].([]any)[0].(obj)["id"]
	claude.do("dashboards_create", obj{"ready": ready, "time_zone": "America/Detroit"})
	id, err := db.SelectOne[int64](client.Context(), "select max(id) from dashboards")
	must(t, err)

	claude.do("dashboards_update", obj{"dashboard_id": id, "shared": true})
	tables := []string{"dashboard_tiles"}
	before := rowsOf(t, client, tables)
	claude.do("dashboards_update", obj{"dashboard_id": id, "name": "Evenings"})
	client.AssertDatabaseHas("dashboards", db.Values{"id": id, "name": "Evenings", "shared": true})
	if after := rowsOf(t, client, tables); after != before || !strings.Contains(after, "report_id") {
		t.Errorf("it was\n%s\nand now it's\n%s", before, after)
	}
}

func TestAssistantsStartCampaignsFromATemplate(t *testing.T) {
	client := tests.New(t)
	sell(t, client.Context(), "Blue mug", 1800, 4)
	claude := connect(t, client, staff(client, models.RoleOwner), true)
	tables := []string{"marketing_campaigns"}

	for _, template := range claude.do("campaigns_list_templates", obj{})["templates"].([]any) {
		claude.do("campaigns_create_from_template", obj{"template": template.(obj)["id"]})
		id, err := db.SelectOne[int64](client.Context(), "select max(id) from marketing_campaigns")
		must(t, err)

		before := rowsOf(t, client, tables)
		claude.do("campaigns_update", obj{"campaign_id": id})
		if after := rowsOf(t, client, tables); after != before {
			t.Errorf("it was\n%s\nand now it's\n%s", before, after)
		}
	}
	if count, err := model.Query[models.MarketingCampaign]().Count(client.Context()); err != nil || count < 3 {
		t.Fatalf("%d campaigns: %v", count, err)
	}
}

func TestAssistantsTryOutHowEmailsLook(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "resend", "RESEND_API_KEY": "re_1"}))
	sent := mailtest.New(client)
	claude := connect(t, client, staff(client, models.RoleOwner), true)

	claude.do("website_test_email", obj{"email": "order_sent", "footer": "Open on Saturdays"})
	sent.AssertSent(func(_ mails.Order, e *mail.Email) bool {
		return strings.HasPrefix(e.Subject, "Test: ") && strings.Contains(e.HTML, "Open on Saturdays")
	})
	client.AssertDatabaseCount("email_designs", 0)
}

func TestAnUpdateOfAPrintFileKeepsWhatNobodyMentioned(t *testing.T) {
	for service, file := range map[string]obj{
		"bambuddy": {"file_id": 2, "plate": 2, "makes": 3, "needs": 2},
		"printago": {"service": "printago", "sku": "STAND"},
	} {
		t.Run(service, func(t *testing.T) {
			client := tests.New(t)
			if service == "printago" {
				newPrintago(t, client, "false")
			} else {
				newBambuddy(t, client)
			}
			claude := connect(t, client, staff(client, models.RoleOwner), true)

			file["variant_id"] = sell(t, client.Context(), "Chess set", 1000, 0).ID
			claude.do("print_files_create", file)
			id, err := db.SelectOne[int64](client.Context(), "select max(id) from print_files")
			must(t, err)

			before := rowsOf(t, client, []string{"print_files"})
			claude.do("print_files_update", obj{"print_file_id": id})
			if after := rowsOf(t, client, []string{"print_files"}); after != before {
				t.Errorf("it was\n%s\nand now it's\n%s", before, after)
			}
		})
	}
}
