package feature_test

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
)

// systems pretends to be a Shopify store, a Lightspeed account, a WooCommerce
// store and an eBay seller. Each keeps what is written to it, like the real ones do.
type systems struct {
	*httpclienttest.Fake

	shopify    *fakeShopify
	lightspeed *fakeLightspeed
	woo        *fakeWoo
	ebay       *fakeEbay
	etsy       *fakeEtsy
}

func newSystems(client *laraveltest.Client) *systems {
	s := &systems{
		Fake:       httpclienttest.New(client).PreventStrayRequests(),
		shopify:    &fakeShopify{},
		lightspeed: &fakeLightspeed{refreshToken: "refresh-1", changed: map[string]bool{}},
		woo:        &fakeWoo{},
		ebay:       newFakeEbay(client),
		etsy:       newFakeEtsy(client),
	}

	s.Respond("my-shop.myshopify.com/*", httpclienttest.AnswerFunc(s.shopify.answer))
	s.Respond("lightspeedapp.com/*", httpclienttest.AnswerFunc(s.lightspeed.answer))
	s.Respond("woo.example.com/*", httpclienttest.AnswerFunc(s.woo.answer))

	s.Respond("*.ebay.com/*", httpclienttest.AnswerFunc(s.ebay.answer))
	s.Respond("api.etsy.com/*", httpclienttest.AnswerFunc(s.etsy.answer))

	return s
}

func query(req *httpclienttest.Request) (path string, values url.Values) {
	address, _ := url.Parse(req.URL)

	return address.Path, address.Query()
}

// Shopify

type fakeShopify struct {
	products []*shopifyProduct
	nextID   int
	tokens   int
	// orders are sorted by when they last changed.
	orders []obj
	// collections are as the API describes them, and moreCollections is what it
	// says about the rest of one's products.
	collections     []obj
	moreCollections obj
	// published are the products that are in each sales channel. Without access,
	// the app can't see the channels.
	published     map[string][]string
	hidesChannels bool
	// writes lists the mutations that were sent.
	writes []string
	// before runs ahead of a request. What it returns replaces the answer.
	before func(query string) httpclienttest.Answer
}

type shopifyProduct struct {
	id, title, description, vendor, kind, status string
	tags, images, options                        []string
	videos                                       []obj
	variants                                     []*shopifyVariant
}

type shopifyVariant struct {
	id, sku, barcode, price, before, cost string
	values                                []string
	stock                                 map[string]int64
}

func (f *fakeShopify) id(kind string) string {
	f.nextID++

	return fmt.Sprintf("gid://shopify/%s/%d", kind, f.nextID)
}

// add puts a product with one variant in the store, with stock in the main shop.
func (f *fakeShopify) add(title, sku, price string, stock int64) *shopifyProduct {
	p := &shopifyProduct{id: f.id("Product"), title: title, status: "ACTIVE", options: []string{"Title"}}
	p.vary(f, sku, price, stock, "Default Title")
	f.products = append(f.products, p)

	return p
}

func (p *shopifyProduct) vary(f *fakeShopify, sku, price string, stock int64, values ...string) *shopifyVariant {
	v := &shopifyVariant{id: f.id("ProductVariant"), sku: sku, price: price, values: values, stock: map[string]int64{"loc-main": stock}}
	p.variants = append(p.variants, v)

	return v
}

func (f *fakeShopify) variant(match func(*shopifyVariant) bool) *shopifyVariant {
	for _, p := range f.products {
		for _, v := range p.variants {
			if match(v) {
				return v
			}
		}
	}

	return nil
}

func (f *fakeShopify) sku(sku string) *shopifyVariant {
	return f.variant(func(v *shopifyVariant) bool { return v.sku == sku })
}

func nullable(text string) any {
	if text == "" {
		return nil
	}

	return text
}

func (p *shopifyProduct) node() obj {
	options, media, variants := []obj{}, []obj{}, []obj{}
	for _, name := range p.options {
		options = append(options, obj{"name": name})
	}
	for _, address := range p.images {
		media = append(media, obj{"id": "media:" + address, "mediaContentType": "IMAGE", "status": "READY", "image": obj{"url": address + "?v=1"}})
	}
	media = append(media, p.videos...)

	for _, v := range p.variants {
		chosen := []obj{}
		for i, value := range v.values {
			chosen = append(chosen, obj{"name": p.options[i], "value": value})
		}

		item := obj{"id": "item:" + v.id, "tracked": true, "unitCost": nil}
		if v.cost != "" {
			item["unitCost"] = obj{"amount": v.cost}
		}

		variants = append(variants, obj{
			"id": v.id, "sku": v.sku, "price": v.price, "compareAtPrice": nullable(v.before), "barcode": nullable(v.barcode),
			"selectedOptions": chosen, "inventoryItem": item,
		})
	}

	last := obj{"hasNextPage": false, "endCursor": ""}

	return obj{
		"id": p.id, "title": p.title, "descriptionHtml": p.description, "vendor": p.vendor, "productType": p.kind, "tags": p.tags, "status": p.status,
		"options": options, "media": obj{"pageInfo": last, "nodes": media}, "variants": obj{"pageInfo": last, "nodes": variants},
	}
}

func (f *fakeShopify) answer(req *httpclienttest.Request) httpclienttest.Answer {
	if strings.HasSuffix(req.URL, "/admin/oauth/access_token") {
		f.tokens++

		return httpclienttest.JSON(obj{"access_token": fmt.Sprintf("token-%d", f.tokens), "expires_in": 86399})
	}

	body := req.Data()
	query := body["query"].(string)
	vars, _ := body["variables"].(obj)

	if f.before != nil {
		if answer := f.before(query); answer != nil {
			return answer
		}
	}

	if !req.HasHeader("X-Shopify-Access-Token", fmt.Sprintf("token-%d", f.tokens)) {
		return httpclienttest.Status(401)
	}

	return httpclienttest.JSON(obj{"data": f.run(query, vars)})
}

func (f *fakeShopify) run(query string, vars obj) obj {
	find := func(id any) *shopifyProduct {
		at := slices.IndexFunc(f.products, func(p *shopifyProduct) bool { return p.id == id })
		if at < 0 {
			return nil
		}

		return f.products[at]
	}
	done := obj{"userErrors": []obj{}}
	wrote := func(name string) { f.writes = append(f.writes, name) }

	switch {
	case strings.Contains(query, "orders(first"):
		// One to a page, for the same reason as below...
		found := changedSince(f.orders, "updatedAt", strings.Trim(strings.TrimPrefix(vars["filter"].(string), "updated_at:>="), "'"))
		from, _ := strconv.Atoi(fmt.Sprint(cmp.Or(vars["after"], any("0"))))
		to := min(from+1, len(found))

		return obj{"orders": obj{"pageInfo": obj{"hasNextPage": to < len(found), "endCursor": strconv.Itoa(to)}, "nodes": found[from:to]}}
	case strings.Contains(query, "currencyCode"):
		return obj{"shop": obj{"id": "gid://shopify/Shop/1", "name": "My Shop", "currencyCode": "USD"}}
	case strings.Contains(query, "locations(first"):
		return obj{"locations": obj{"nodes": []obj{{"id": "loc-main", "name": "Main Street"}, {"id": "loc-depot", "name": "Depot"}}}}
	case strings.Contains(query, "collections(first"):
		return obj{"collections": obj{"pageInfo": obj{"hasNextPage": false, "endCursor": ""}, "nodes": f.collections}}
	case strings.Contains(query, "collection(id"):
		return obj{"collection": f.moreCollections}
	case strings.Contains(query, "products(first"):
		// Two to a page, to have more than one...
		from, _ := strconv.Atoi(fmt.Sprint(cmp.Or(vars["after"], any("0"))))
		to := min(from+2, len(f.products))
		nodes := []obj{}
		for _, p := range f.products[from:to] {
			nodes = append(nodes, p.node())
		}

		return obj{"products": obj{"pageInfo": obj{"hasNextPage": to < len(f.products), "endCursor": strconv.Itoa(to)}, "nodes": nodes}}
	case strings.Contains(query, "inventoryLevels(first"):
		nodes := []obj{}
		for _, p := range f.products {
			for _, v := range p.variants {
				if quantity, ok := v.stock[vars["id"].(string)]; ok {
					nodes = append(nodes, obj{"item": obj{"variants": obj{"nodes": []obj{{"id": v.id}}}}, "quantities": []obj{{"quantity": quantity}}})
				}
			}
		}

		from, _ := strconv.Atoi(fmt.Sprint(cmp.Or(vars["after"], any("0"))))
		to := min(from+3, len(nodes))

		return obj{"location": obj{"inventoryLevels": obj{"pageInfo": obj{"hasNextPage": to < len(nodes), "endCursor": strconv.Itoa(to)}, "nodes": nodes[from:to]}}}
	case strings.Contains(query, "inventoryLevel(locationId"):
		v := f.item(vars["item"])
		if quantity, ok := v.stock[vars["location"].(string)]; ok {
			return obj{"inventoryItem": obj{"inventoryLevel": obj{"quantities": []obj{{"quantity": quantity}}}}}
		}

		return obj{"inventoryItem": obj{"inventoryLevel": nil}}
	case strings.Contains(query, "inventoryActivate"):
		wrote("inventoryActivate")
		f.item(vars["item"]).stock[vars["location"].(string)] = int64(vars["available"].(float64))

		return obj{"inventoryActivate": done}
	case strings.Contains(query, "inventorySetQuantities"):
		wrote("inventorySetQuantities")
		rows := vars["input"].(obj)["quantities"].([]any)
		for _, row := range rows {
			row := row.(obj)
			if f.item(row["inventoryItemId"]).stock[row["locationId"].(string)] != int64(row["changeFromQuantity"].(float64)) {
				return obj{"inventorySetQuantities": obj{"userErrors": []obj{{"code": "CHANGE_FROM_QUANTITY_STALE", "message": "Stale."}}}}
			}
		}
		for _, row := range rows {
			row := row.(obj)
			f.item(row["inventoryItemId"]).stock[row["locationId"].(string)] = int64(row["quantity"].(float64))
		}

		return obj{"inventorySetQuantities": done}
	case strings.Contains(query, "productUpdate("):
		wrote("productUpdate")
		input := vars["product"].(obj)
		p := find(input["id"])
		if p == nil {
			return obj{"productUpdate": obj{"userErrors": []obj{{"message": "Product does not exist"}}}}
		}
		p.change(input)

		return obj{"productUpdate": done}
	case strings.Contains(query, "productVariantsBulkUpdate"):
		wrote("productVariantsBulkUpdate")
		for _, input := range vars["variants"].([]any) {
			input := input.(obj)
			f.variant(func(v *shopifyVariant) bool { return v.id == input["id"] }).change(input)
		}

		return obj{"result": done}
	case strings.Contains(query, "productVariantsBulkCreate"):
		wrote("productVariantsBulkCreate")
		p := find(vars["id"])
		for _, input := range vars["variants"].([]any) {
			p.vary(f, "", "0.00", 0).change(input.(obj))
		}

		return obj{"result": done}
	case strings.Contains(query, "publications(first"):
		return obj{"publications": obj{"nodes": []obj{
			{"id": "pub-web", "channels": obj{"nodes": []obj{{"name": "Our site"}}}}, {"id": "pub-shop", "channels": obj{"nodes": []obj{{"name": "Shop"}}}},
		}}}
	case strings.Contains(query, "publishablePublish("):
		wrote("publishablePublish")
		if f.hidesChannels {
			return obj{"publishablePublish": obj{"userErrors": []obj{{"message": "Access denied."}}}}
		}
		if f.published == nil {
			f.published = map[string][]string{}
		}
		for _, input := range vars["input"].([]any) {
			channel := input.(obj)["publicationId"].(string)
			f.published[channel] = append(f.published[channel], find(vars["id"]).title)
		}

		return obj{"publishablePublish": done}
	case strings.Contains(query, "productSet("):
		wrote("productSet")
		input := vars["input"].(obj)

		var p *shopifyProduct
		if identifier, ok := vars["identifier"].(obj); ok {
			p = find(identifier["id"])
		} else {
			p = &shopifyProduct{id: f.id("Product")}
			f.products = append(f.products, p)
			for _, option := range input["productOptions"].([]any) {
				p.options = append(p.options, option.(obj)["name"].(string))
			}
			for _, input := range input["variants"].([]any) {
				p.vary(f, "", "0.00", 0).change(input.(obj))
			}
		}
		p.change(input)

		return obj{"productSet": obj{"product": obj{"id": p.id}, "userErrors": []obj{}}}
	case strings.Contains(query, "product(id: $id)"):
		if p := find(vars["id"]); p != nil {
			return obj{"product": p.node()}
		}

		return obj{"product": nil}
	}

	panic("the fake Shopify doesn't know " + query)
}

func (f *fakeShopify) item(id any) *shopifyVariant {
	return f.variant(func(v *shopifyVariant) bool { return "item:"+v.id == id })
}

func (p *shopifyProduct) change(input obj) {
	for name, target := range map[string]*string{
		"title": &p.title, "descriptionHtml": &p.description, "vendor": &p.vendor, "productType": &p.kind, "status": &p.status,
	} {
		if value, ok := input[name]; ok {
			*target = value.(string)
		}
	}

	if tags, ok := input["tags"].([]any); ok {
		p.tags = nil
		for _, tag := range tags {
			p.tags = append(p.tags, tag.(string))
		}
	}

	if files, ok := input["files"].([]any); ok {
		p.images = nil
		p.videos = slices.DeleteFunc(p.videos, func(video obj) bool {
			return !slices.ContainsFunc(files, func(file any) bool { return file.(obj)["id"] == video["id"] })
		})
		for i, file := range files {
			if file.(obj)["id"] != nil {
				continue
			}

			// Shopify keeps its own copy, with an address of its own...
			p.images = append(p.images, fmt.Sprintf("https://cdn.shopify.com/%s-%d.jpg", p.id[len(p.id)-1:], i))
		}
	}
}

func (v *shopifyVariant) change(input obj) {
	for name, target := range map[string]*string{"price": &v.price, "compareAtPrice": &v.before, "barcode": &v.barcode, "sku": &v.sku} {
		if value, ok := input[name]; ok {
			*target, _ = value.(string)
		}
	}

	if item, ok := input["inventoryItem"].(obj); ok {
		if sku, ok := item["sku"]; ok {
			v.sku = sku.(string)
		}
		if cost, ok := item["cost"]; ok {
			v.cost, _ = cost.(string)
		}
	}

	if chosen, ok := input["optionValues"].([]any); ok {
		v.values = nil
		for _, option := range chosen {
			v.values = append(v.values, option.(obj)["name"].(string))
		}
	}
}

func price(amount string) obj { return obj{"shopMoney": obj{"amount": amount}} }

// order makes a paid online order for one line of two mugs.
func (f *fakeShopify) order(name, at, total string, v *shopifyVariant) obj {
	id := strconv.Itoa(5000 + len(f.orders))
	line := obj{
		"title": "Mug", "variantTitle": "Blue", "sku": v.sku, "quantity": 2, "currentQuantity": 2, "unfulfilledQuantity": 2, "requiresShipping": true,
		"variant": obj{"id": v.id}, "originalUnitPriceSet": price("12.00"), "discountAllocations": []obj{{"allocatedAmountSet": price("2.00")}},
		"taxLines": []obj{{"priceSet": price("1.50")}},
	}
	o := obj{
		"id": "gid://shopify/Order/" + id, "legacyResourceId": id, "name": name, "test": false,
		"createdAt": at, "processedAt": at, "updatedAt": at, "cancelledAt": nil,
		"displayFinancialStatus": "PAID", "displayFulfillmentStatus": "UNFULFILLED", "currencyCode": "USD", "email": "Ada@Example.com",
		"phone": nil, "note": "Gift", "discountCode": "WELCOME", "app": obj{"name": "Online Store"}, "retailLocation": nil,
		"shippingLine": obj{"title": "Standard"}, "billingAddress": nil,
		"shippingAddress": obj{"firstName": "Ada", "lastName": "Lovelace", "address1": "1 Main St", "city": "Detroit", "provinceCode": "MI", "zip": "48201", "countryCodeV2": "US"},
		"totalPriceSet":   price(total), "totalTaxSet": price("1.50"), "totalDiscountsSet": price("2.00"), "totalShippingPriceSet": price("5.00"),
		"totalRefundedSet": price("0.00"), "lineItems": obj{"pageInfo": obj{"hasNextPage": false}, "nodes": []obj{line}},
	}
	f.orders = append(f.orders, o)

	return o
}

// changedSince filters records by a time written as text.
func changedSince(records []obj, field, since string) []obj {
	found := []obj{}
	for _, r := range records {
		if at, ok := r[field].(string); !ok || strings.TrimSuffix(at, "Z") >= strings.TrimSuffix(since, "Z") {
			found = append(found, r)
		}
	}

	return found
}

// Lightspeed

type fakeLightspeed struct {
	sales []obj
	// account is the one that was signed in to, or 77.
	account      string
	items        []*lightspeedItem
	matrices     map[string]string
	refreshToken string
	grants       int
	// refusal is what every request for a token gets instead of one.
	refusal obj
	// changed holds the items that count as changed since the last read, and
	// moved those of which only the stock did.
	changed map[string]bool
	moved   []string
	writes  []obj
	before  func(method, path string) httpclienttest.Answer
	// pageSize is how many items fit on a page, or 0 for all of them. reads
	// lists where each request for a page of them started.
	pageSize int
	reads    []string
}

type lightspeedItem struct {
	id, title, sku, upc, price, cost, vendor, matrix, size string
	onHand, reserved                                       int64
}

func (f *fakeLightspeed) add(title, sku, price string, onHand int64) *lightspeedItem {
	i := &lightspeedItem{id: strconv.Itoa(len(f.items) + 1), title: title, sku: sku, price: price, cost: "0", matrix: "0", onHand: onHand}
	f.items = append(f.items, i)
	f.changed[i.id] = true

	return i
}

func (i *lightspeedItem) node() obj {
	quantity := strconv.FormatInt(i.onHand, 10)
	sellable := strconv.FormatInt(max(0, i.onHand-i.reserved), 10)

	n := obj{
		"itemID": i.id, "itemType": "default", "description": i.title, "systemSku": "2100" + i.id, "customSku": i.sku, "manufacturerSku": "", "upc": i.upc, "ean": "",
		"defaultCost": i.cost, "itemMatrixID": i.matrix, "archived": "false",
		"Prices":    obj{"ItemPrice": []obj{{"amount": i.price, "useTypeID": "1", "useType": "Default"}, {"amount": "1", "useTypeID": "2", "useType": "MSRP"}}},
		"ItemShops": obj{"ItemShop": []obj{{"itemShopID": "0", "shopID": "0", "qoh": quantity}, {"itemShopID": "9" + i.id, "shopID": "1", "qoh": quantity, "sellable": sellable}}},
	}
	if i.vendor != "" {
		n["Manufacturer"] = obj{"manufacturerID": "5", "name": i.vendor}
	}
	if i.size != "" {
		n["ItemAttributes"] = obj{"attribute1": i.size, "attribute2": "", "attribute3": ""}
	}

	return n
}

func (f *fakeLightspeed) answer(req *httpclienttest.Request) httpclienttest.Answer {
	path, values := query(req)

	if path == "/auth/oauth/token" {
		body := req.Data()
		if f.refusal != nil {
			return httpclienttest.JSON(f.refusal).WithStatus(400)
		}
		// The address was never part of the request for the code, so it doesn't
		// fit that request...
		if _, sent := body["redirect_uri"]; sent {
			return httpclienttest.JSON(obj{"error": "invalid_request", "hint": "Check the `redirect_uri` parameter"}).WithStatus(400)
		}
		if body["grant_type"] == "refresh_token" && body["refresh_token"] != f.refreshToken {
			return httpclienttest.Status(400)
		}

		f.grants++
		f.refreshToken = fmt.Sprintf("refresh-%d", f.grants+1)

		return httpclienttest.JSON(obj{"access_token": fmt.Sprintf("access-%d", f.grants), "refresh_token": f.refreshToken, "expires_in": 3600})
	}

	if f.before != nil {
		if answer := f.before(req.Method, path); answer != nil {
			return answer
		}
	}

	if !req.HasHeader("Authorization", fmt.Sprintf("Bearer access-%d", f.grants)) {
		return httpclienttest.Status(401)
	}

	if path == "/API/V3/Account.json" {
		return httpclienttest.JSON(obj{"Account": obj{"accountID": cmp.Or(f.account, "77"), "name": "Corner Shop POS"}})
	}

	resource := strings.TrimSuffix(strings.TrimPrefix(path, "/API/V3/Account/77/"), ".json")
	kind, id, _ := strings.Cut(resource, "/")
	count := obj{"@attributes": obj{"count": "1", "next": "", "previous": ""}}
	page := func(records []obj) httpclienttest.Answer {
		// A list of one arrives as an object, and an empty one not at all...
		switch len(records) {
		case 0:
		case 1:
			count[kind] = records[0]
		default:
			count[kind] = records
		}

		return httpclienttest.JSON(count)
	}

	switch {
	case kind == "Shop":
		return page([]obj{{"shopID": "1", "name": "Main Street", "archived": "false"}})
	case kind == "Sale":
		return page(changedSince(f.sales, "timeStamp", strings.TrimPrefix(values.Get("timeStamp"), ">,")))
	case kind == "ItemMatrix" && req.Method == "GET":
		records := []obj{}
		for id, title := range f.matrices {
			records = append(records, obj{"itemMatrixID": id, "description": title, "ItemAttributeSet": obj{"attributeName1": "Size", "attributeName2": "", "attributeName3": ""}})
		}

		return page(records)
	case kind == "InventoryLog":
		records := []obj{}
		for _, id := range f.moved {
			records = append(records, obj{"itemID": id, "shopID": "1", "qohChange": "-1"})
		}

		return page(records)
	case kind == "Item" && id == "" && req.Method == "GET":
		records := []obj{}
		last, resumed := strings.CutPrefix(cmp.Or(values.Get("after"), values.Get("itemID")), ">,")
		if !values.Has("timeStamp") {
			f.reads = append(f.reads, last)
		}

		for _, i := range f.items {
			if resumed {
				if number(i.id) > number(last) {
					records = append(records, i.node())
				}

				continue
			}

			listed := strings.Contains(","+strings.Trim(strings.TrimPrefix(values.Get("itemID"), "IN,"), "[]")+",", ","+i.id+",")

			if values.Has("itemID") && !listed || values.Has("timeStamp") && !f.changed[i.id] || values.Has("itemMatrixID") && values.Get("itemMatrixID") != i.matrix {
				continue
			}

			records = append(records, i.node())
		}

		if f.pageSize > 0 && len(records) > f.pageSize {
			records = records[:f.pageSize]
			next := url.Values{"after": {">," + records[f.pageSize-1]["itemID"].(string)}}
			count["@attributes"].(obj)["next"] = "https://api.lightspeedapp.com" + path + "?" + next.Encode()
		}

		return page(records)
	case kind == "Item":
		body := req.Data()
		if req.Method != "GET" {
			f.writes = append(f.writes, body)
		}

		var item *lightspeedItem
		if id == "" {
			item = f.add("", "", "0", 0)
		} else {
			at, _ := strconv.Atoi(id)
			item = f.items[at-1]
		}

		if req.Method != "GET" {
			item.change(body)
		}

		return httpclienttest.JSON(obj{"Item": item.node()})
	}

	panic("the fake Lightspeed doesn't know " + req.Method + " " + path)
}

func number(id string) int {
	n, _ := strconv.Atoi(id)

	return n
}

func (i *lightspeedItem) change(body obj) {
	for name, target := range map[string]*string{"description": &i.title, "customSku": &i.sku, "upc": &i.upc, "defaultCost": &i.cost} {
		if value, ok := body[name]; ok {
			*target = value.(string)
		}
	}

	if prices, ok := body["Prices"].(obj); ok {
		i.price = prices["ItemPrice"].([]any)[0].(obj)["amount"].(string)
	}

	if shops, ok := body["ItemShops"].(obj); ok {
		i.onHand, _ = strconv.ParseInt(shops["ItemShop"].([]any)[0].(obj)["qoh"].(string), 10, 64)
	}
}

// WooCommerce

type fakeWoo struct {
	products []obj
	orders   []obj
	// changed is what a read of recent changes finds.
	changed []any
	hooks   []obj
	terms   []obj
	nextID  int
	writes  []string
	// pageSize is how many products fit on a page, or 0 for all of them, and
	// reads lists the pages that were asked for.
	pageSize int
	reads    []string
	before   func(page string) httpclienttest.Answer
}

func (f *fakeWoo) id() int {
	f.nextID++

	return f.nextID
}

func (f *fakeWoo) add(title, sku, price string, stock int64) obj {
	p := obj{
		"id": f.id(), "name": title, "type": "simple", "status": "publish", "description": "", "sku": sku, "global_unique_id": "",
		"regular_price": price, "sale_price": "", "on_sale": false, "manage_stock": true, "stock_quantity": stock,
		"images": []any{}, "attributes": []any{}, "tags": []any{}, "brands": []any{}, "categories": []any{},
	}
	f.products = append(f.products, p)

	return p
}

func (f *fakeWoo) sku(sku string) obj {
	for _, p := range f.products {
		if p["sku"] == sku {
			return p
		}

		variations, _ := p["children"].([]obj)
		for _, v := range variations {
			if v["sku"] == sku {
				return v
			}
		}
	}

	return nil
}

func set(target, changes obj) {
	for name, value := range changes {
		target[name] = value
	}

	sale, _ := target["sale_price"].(string)
	target["on_sale"] = sale != ""
}

func (f *fakeWoo) answer(req *httpclienttest.Request) httpclienttest.Answer {
	path, values := query(req)
	path = strings.TrimPrefix(path, "/wp-json/wc/v3")
	parts := strings.Split(strings.Trim(path, "/"), "/")

	if req.Method != "GET" {
		f.writes = append(f.writes, req.Method+" "+path)
	}

	find := func(list []obj, id string) obj {
		for _, p := range list {
			if fmt.Sprint(p["id"]) == id {
				return p
			}
		}

		return nil
	}

	switch {
	case path == "/settings/general/woocommerce_currency":
		return httpclienttest.JSON(obj{"value": "USD"})
	case path == "/orders":
		found := changedSince(f.orders, "date_modified_gmt", values.Get("modified_after"))
		for i, o := range found {
			found[i] = obj{"status": "processing", "total": "0", "date_modified_gmt": "2026-12-22T12:00:00"}
			for name, value := range o {
				found[i][name] = value
			}
		}

		return httpclienttest.JSON(found)
	case path == "/webhooks" && req.Method == "GET":
		return httpclienttest.JSON(append([]obj{}, f.hooks...))
	case path == "/webhooks":
		f.hooks = append(f.hooks, req.Data())

		return httpclienttest.JSON(obj{"id": 1})
	case (path == "/products/tags" || path == "/products/brands") && req.Method == "GET":
		return httpclienttest.JSON(append([]obj{}, f.terms...))
	case path == "/products/tags" || path == "/products/brands":
		f.terms = append(f.terms, obj{"id": f.id(), "name": req.Data()["name"]})

		return httpclienttest.JSON(f.terms[len(f.terms)-1])
	case path == "/products" && req.Method == "GET":
		found := []obj{}
		for _, p := range f.products {
			if values.Has("modified_after") && !slices.Contains(f.changed, p["id"]) {
				continue
			}
			if values.Has("include") && !slices.Contains(strings.Split(values.Get("include"), ","), fmt.Sprint(p["id"])) {
				continue
			}

			found = append(found, p)
		}

		if f.pageSize == 0 || values.Has("modified_after") || values.Has("include") {
			return httpclienttest.JSON(found)
		}

		if f.before != nil {
			if answer := f.before(values.Get("page")); answer != nil {
				return answer
			}
		}
		f.reads = append(f.reads, values.Get("page"))

		pages := (len(found) + f.pageSize - 1) / f.pageSize
		from := min((number(values.Get("page"))-1)*f.pageSize, len(found))

		return httpclienttest.JSON(found[from:min(from+f.pageSize, len(found))]).WithHeader("X-WP-TotalPages", strconv.Itoa(pages))
	case path == "/products":
		p := f.add("", "", "", 0)
		set(p, req.Data())

		return httpclienttest.JSON(p)
	case len(parts) == 2 && req.Method == "GET":
		if p := find(f.products, parts[1]); p != nil {
			return httpclienttest.JSON(p)
		}

		return httpclienttest.JSON(obj{"code": "woocommerce_rest_product_invalid_id", "message": "Invalid ID."}).WithStatus(404)
	case len(parts) == 2:
		p := find(f.products, parts[1])
		set(p, req.Data())

		return httpclienttest.JSON(p)
	}

	p := find(f.products, parts[1])
	children, _ := p["children"].([]obj)

	switch {
	case len(parts) == 3 && req.Method == "GET":
		return httpclienttest.JSON(append([]obj{}, children...))
	case len(parts) == 4 && parts[3] == "batch":
		body := req.Data()
		for _, input := range body["create"].([]any) {
			child := obj{"id": f.id(), "manage_stock": true, "stock_quantity": 0, "sale_price": "", "global_unique_id": ""}
			set(child, input.(obj))
			children = append(children, child)
		}
		for _, input := range body["update"].([]any) {
			set(find(children, fmt.Sprint(input.(obj)["id"])), input.(obj))
		}
		p["children"] = children

		return httpclienttest.JSON(obj{"create": []obj{}, "update": []obj{}})
	case len(parts) == 4:
		child := find(children, parts[3])
		if req.Method == "PUT" {
			set(child, req.Data())
		}

		return httpclienttest.JSON(child)
	}

	panic("the fake WooCommerce doesn't know " + req.Method + " " + path)
}

func quantity(t testing.TB, p obj) int64 {
	t.Helper()

	encoded, err := json.Marshal(p["stock_quantity"])
	must(t, err)

	var count int64
	must(t, json.Unmarshal(encoded, &count))

	return count
}
