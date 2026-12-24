package feature_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
)

const deletionToken = "0123456789abcdef0123456789abcdef"

// fakeEbay keeps items, groups and offers apart, like eBay's Inventory API
// does, and only sells what was published.
type fakeEbay struct {
	// The connector asks about several items at once.
	mutex sync.Mutex
	ctx   context.Context

	items, groups map[string]obj
	offers        []*ebayOffer
	locations     map[string]obj
	orders        []obj
	nextID        int
	grants        int

	// keepsCount makes sales leave the item's count alone. eBay doesn't say
	// whether they do.
	keepsCount bool
	// endsAtZero is an account without the out-of-stock option.
	endsAtZero bool
	publicKey  string
	writes     []string
	before     func(method, path string) httpclienttest.Answer
}

type ebayOffer struct {
	id, sku, listingID string
	body               obj
	live               bool
	sold               int64
	// before is how many were sold when the count was last written.
	before int64
}

func newFakeEbay(client *laraveltest.Client) *fakeEbay {
	return &fakeEbay{ctx: client.Context(), items: map[string]obj{}, groups: map[string]obj{}, locations: map[string]obj{}}
}

func (f *fakeEbay) offer(sku string) *ebayOffer {
	at := slices.IndexFunc(f.offers, func(o *ebayOffer) bool { return o.sku == sku })
	if at < 0 {
		return nil
	}

	return f.offers[at]
}

func (f *fakeEbay) count(sku string) int64 {
	return int64(f.items[sku]["availability"].(obj)["shipToLocationAvailability"].(obj)["quantity"].(float64))
}

func (f *fakeEbay) setCount(sku string, quantity int64) {
	f.items[sku]["availability"].(obj)["shipToLocationAvailability"].(obj)["quantity"] = float64(quantity)
}

func (f *fakeEbay) price(sku string) string {
	return f.offer(sku).body["pricingSummary"].(obj)["price"].(obj)["value"].(string)
}

// left is what shoppers can still buy.
func (f *fakeEbay) left(sku string) int64 {
	o := f.offer(sku)
	if o == nil || !o.live {
		return 0
	}

	if f.keepsCount {
		return f.count(sku) - (o.sold - o.before)
	}

	return f.count(sku)
}

func ebayAmount(value string) obj { return obj{"value": value, "currency": "USD"} }

// buy is a shopper who buys and pays right away.
func (f *fakeEbay) buy(sku string, units int64) obj {
	f.mutex.Lock()
	defer f.mutex.Unlock()

	o := f.offer(sku)
	if o == nil || !o.live || f.left(sku) < units {
		panic("the fake eBay has no " + sku + " left")
	}

	if o.sold += units; !f.keepsCount {
		f.setCount(sku, f.count(sku)-units)
	}
	if f.endsAtZero && f.left(sku) == 0 && !f.grouped(sku) {
		o.live = false
	}

	f.nextID++
	now := date.Now(f.ctx).UTC().Format("2006-01-02T15:04:05.000Z")
	order := obj{
		"orderId": fmt.Sprintf("12-%05d-67890", f.nextID), "creationDate": now, "lastModifiedDate": now, "orderPaymentStatus": "PAID",
		"orderFulfillmentStatus": "NOT_STARTED", "cancelStatus": obj{"cancelState": "NONE_REQUESTED"}, "buyer": obj{"username": "Card_Fan"},
		"pricingSummary": obj{
			"priceSubtotal": ebayAmount("22.00"), "priceDiscount": ebayAmount("-2.00"), "deliveryCost": ebayAmount("5.00"),
			"deliveryDiscount": ebayAmount("-1.00"), "total": ebayAmount("24.00"),
		},
		"paymentSummary": obj{"payments": []obj{{"paymentDate": now}}, "refunds": []obj{}},
		"fulfillmentStartInstructions": []obj{{"shippingStep": obj{"shippingServiceCode": "USPSGroundAdvantage", "shipTo": obj{
			"fullName": "Ada Lovelace", "email": "ada@members.ebay.com", "primaryPhone": obj{"phoneNumber": "555"},
			"contactAddress": obj{"addressLine1": "1 Main St", "city": "Hudsonville", "stateOrProvince": "MI", "postalCode": "49426", "countryCode": "US"},
		}}}},
		"lineItems": []obj{{
			"lineItemId": strconv.Itoa(f.nextID), "legacyItemId": o.listingID, "sku": sku, "title": "Sold on eBay", "quantity": units,
			"lineItemCost": ebayAmount("22.00"), "discountedLineItemCost": ebayAmount("20.00"), "lineItemFulfillmentStatus": "NOT_STARTED", "taxes": []obj{},
		}},
	}
	f.orders = append(f.orders, order)

	return order
}

func (f *fakeEbay) grouped(sku string) bool {
	for _, group := range f.groups {
		if slices.Contains(group["variantSKUs"].([]any), any(sku)) {
			return true
		}
	}

	return false
}

func ebayRefusal(status int, message string) httpclienttest.Answer {
	return httpclienttest.JSON(obj{"errors": []obj{{"errorId": 25000 + status, "message": "Refused", "longMessage": message}}}).WithStatus(status)
}

func (f *fakeEbay) answer(req *httpclienttest.Request) httpclienttest.Answer {
	f.mutex.Lock()
	defer f.mutex.Unlock()

	path, values := query(req)

	if path == "/identity/v1/oauth2/token" {
		if !req.HasHeader("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("app-1:secret"))) {
			return httpclienttest.Status(401)
		}

		switch body := req.Data(); body["grant_type"] {
		case "client_credentials":
			return httpclienttest.JSON(obj{"access_token": "public", "expires_in": 7200})
		case "refresh_token":
			if body["refresh_token"] != "refresh" {
				return ebayRefusal(400, "invalid_grant")
			}
		case "authorization_code":
			if body["redirect_uri"] != "Slate-RuName" {
				return ebayRefusal(400, "invalid_request")
			}
		}

		f.grants++

		return httpclienttest.JSON(obj{
			"access_token": fmt.Sprintf("seller-%d", f.grants), "expires_in": 7200, "refresh_token": "refresh", "refresh_token_expires_in": 47304000,
		})
	}

	if f.before != nil {
		if answer := f.before(req.Method, path); answer != nil {
			return answer
		}
	}

	public := strings.HasPrefix(path, "/commerce/taxonomy") || strings.HasPrefix(path, "/sell/metadata") || strings.HasPrefix(path, "/commerce/notification")
	if public && !req.HasHeader("Authorization", "Bearer public") || !public && !req.HasHeader("Authorization", fmt.Sprintf("Bearer seller-%d", f.grants)) {
		return httpclienttest.Status(401)
	}

	if rest, ok := strings.CutPrefix(path, "/sell/inventory/v1/"); ok {
		if req.Method != "GET" {
			f.writes = append(f.writes, req.Method+" "+rest)

			if !req.HasHeader("Content-Language", "en-US") {
				return ebayRefusal(400, "Invalid value for header Content-Language.")
			}
		}

		return f.inventory(req.Method, rest, values, req.Data())
	}

	switch path {
	case "/commerce/identity/v1/user/":
		return httpclienttest.JSON(obj{"userId": "user-1", "username": "tcb-games"})
	case "/sell/fulfillment/v1/order":
		return f.list(values)
	case "/commerce/taxonomy/v1/get_default_category_tree_id":
		return httpclienttest.JSON(obj{"categoryTreeId": "0"})
	case "/commerce/taxonomy/v1/category_tree/0/get_category_suggestions":
		return httpclienttest.JSON(obj{"categorySuggestions": []obj{{
			"category": obj{"categoryId": "183454", "categoryName": "CCG Individual Cards"},
			"categoryTreeNodeAncestors": []obj{
				{"categoryId": "2536", "categoryName": "Collectible Card Games", "categoryTreeNodeLevel": 2},
				{"categoryId": "220", "categoryName": "Toys & Hobbies", "categoryTreeNodeLevel": 1},
			},
		}}})
	case "/commerce/taxonomy/v1/category_tree/0/get_item_aspects_for_category":
		return httpclienttest.JSON(obj{"aspects": []obj{
			{
				"localizedAspectName": "Game", "aspectConstraint": obj{"aspectRequired": true, "aspectMode": "SELECTION_ONLY", "itemToAspectCardinality": "SINGLE"},
				"aspectValues": []obj{{"localizedValue": "Pokémon TCG"}, {"localizedValue": "Magic: The Gathering"}},
			},
			{"localizedAspectName": "Features", "aspectConstraint": obj{"aspectMode": "FREE_TEXT", "itemToAspectCardinality": "MULTI"}},
		}})
	case "/sell/metadata/v1/marketplace/EBAY_US/get_item_condition_policies":
		return httpclienttest.JSON(obj{"itemConditionPolicies": []obj{{"categoryId": "183454", "itemConditions": []obj{
			{"conditionId": "2750", "conditionDescription": "Graded", "conditionDescriptors": []obj{
				{
					"conditionDescriptorId": "27501", "conditionDescriptorName": "Professional Grader", "conditionDescriptorConstraint": obj{"usage": "REQUIRED", "mode": "SELECTION_ONLY"},
					"conditionDescriptorValues": []obj{{"conditionDescriptorValueId": "275010", "conditionDescriptorValueName": "Professional Sports Authenticator (PSA)"}},
				},
				{
					"conditionDescriptorId": "27502", "conditionDescriptorName": "Grade", "conditionDescriptorConstraint": obj{"usage": "OPTIONAL", "mode": "SELECTION_ONLY"},
					"conditionDescriptorValues": []obj{{"conditionDescriptorValueId": "275020", "conditionDescriptorValueName": "10"}, {"conditionDescriptorValueId": "275022", "conditionDescriptorValueName": "9"}},
				},
				{"conditionDescriptorId": "27503", "conditionDescriptorName": "Certification Number", "conditionDescriptorConstraint": obj{"usage": "OPTIONAL", "mode": "FREE_TEXT"}},
			}},
			{"conditionId": "4000", "conditionDescription": "Ungraded", "conditionDescriptors": []obj{{
				"conditionDescriptorId": "40001", "conditionDescriptorName": "Card Condition", "conditionDescriptorConstraint": obj{"usage": "OPTIONAL", "mode": "SELECTION_ONLY"},
				"conditionDescriptorValues": []obj{{"conditionDescriptorValueId": "400010", "conditionDescriptorValueName": "Near mint or better"}, {"conditionDescriptorValueId": "400015", "conditionDescriptorValueName": "Lightly played (Excellent)"}},
			}}},
		}}}})
	case "/commerce/notification/v1/public_key/key-1":
		return httpclienttest.JSON(obj{"key": f.publicKey, "algorithm": "ECDSA", "digest": "SHA1"})
	}

	for _, kind := range []string{"fulfillment", "payment", "return"} {
		if path == "/sell/account/v1/"+kind+"_policy" {
			list := map[string]string{"fulfillment": "fulfillmentPolicies", "payment": "paymentPolicies", "return": "returnPolicies"}[kind]

			return httpclienttest.JSON(obj{"total": 1, list: []obj{{kind + "PolicyId": kind + "-1", "name": "Standard " + kind}}})
		}
	}

	panic("the fake eBay doesn't know " + req.Method + " " + path)
}

func (f *fakeEbay) list(values url.Values) httpclienttest.Answer {
	field, span, _ := strings.Cut(values.Get("filter"), ":[")
	from, to, _ := strings.Cut(strings.TrimSuffix(span, "]"), "..")
	name := map[string]string{"lastmodifieddate": "lastModifiedDate", "creationdate": "creationDate"}[field]

	if start, err := time.Parse(time.RFC3339, from); err != nil || date.Now(f.ctx).Sub(start) > 2*366*24*time.Hour {
		return ebayRefusal(400, "The start date is too long ago.")
	}

	found := slices.DeleteFunc(slices.Clone(f.orders), func(o obj) bool { return o[name].(string) < from || o[name].(string) > to })
	// The newest come first here, because eBay promises nothing...
	slices.Reverse(found)

	offset, _ := strconv.Atoi(values.Get("offset"))
	limit, _ := strconv.Atoi(values.Get("limit"))
	offset = min(offset, len(found))

	return httpclienttest.JSON(obj{"total": len(found), "orders": found[offset:min(offset+limit, len(found))]})
}

func (f *fakeEbay) inventory(method, path string, values url.Values, body obj) httpclienttest.Answer {
	kind, rest, _ := strings.Cut(path, "/")

	switch kind {
	case "location":
		if method == "GET" {
			if f.locations[rest] == nil {
				return ebayRefusal(404, "No location.")
			}

			return httpclienttest.JSON(f.locations[rest])
		}
		f.locations[rest] = body

		return httpclienttest.Status(204)
	case "inventory_item", "inventory_item_group":
		kept := f.items
		if kind == "inventory_item_group" {
			kept = f.groups
		}

		if method == "GET" {
			if kept[rest] == nil {
				return ebayRefusal(404, "Not found.")
			}

			return httpclienttest.JSON(kept[rest])
		}
		kept[rest] = body

		if o := f.offer(rest); o != nil {
			o.before = o.sold
		}

		return httpclienttest.Status(204)
	case "bulk_update_price_quantity":
		return f.bulk(body)
	case "offer":
		return f.offering(method, rest, values, body)
	}

	panic("the fake eBay doesn't know " + method + " " + path)
}

func (f *fakeEbay) bulk(body obj) httpclienttest.Answer {
	for _, request := range body["requests"].([]any) {
		request := request.(obj)
		sku := request["sku"].(string)

		for _, change := range request["offers"].([]any) {
			change := change.(obj)

			o := f.offer(sku)
			if o == nil || o.id != change["offerId"] || !o.live {
				return ebayRefusal(400, "This offer isn't published.")
			}

			if price, ok := change["price"]; ok {
				o.body["pricingSummary"] = obj{"price": price}
			}

			if quantity, ok := change["availableQuantity"].(float64); ok {
				if quantity == 0 && f.endsAtZero {
					return httpclienttest.JSON(obj{"responses": []obj{{"sku": sku, "statusCode": 400, "errors": []obj{{"message": "The quantity must be more than 0."}}}}}).WithStatus(207)
				}
			}
		}

		if stock, ok := request["shipToLocationAvailability"].(obj); ok {
			f.setCount(sku, int64(stock["quantity"].(float64)))
			f.offer(sku).before = f.offer(sku).sold
		}
	}

	return httpclienttest.JSON(obj{"responses": []obj{{"statusCode": 200}}})
}

func (f *fakeEbay) publish(offers []*ebayOffer) httpclienttest.Answer {
	for _, o := range offers {
		product := f.items[o.sku]["product"].(obj)

		switch {
		case !f.grouped(o.sku) && len(product["imageUrls"].([]any)) == 0:
			return ebayRefusal(400, "Add a picture.")
		case f.items[o.sku]["condition"] == nil, o.body["categoryId"] == nil, f.locations[o.body["merchantLocationKey"].(string)] == nil:
			return ebayRefusal(400, "Something is missing.")
		case product["aspects"] == nil || product["aspects"].(obj)["Game"] == nil:
			return ebayRefusal(400, "The item specific Game is missing.")
		}
	}

	f.nextID++
	listingID := fmt.Sprintf("11000%d", f.nextID)
	for _, o := range offers {
		if o.live {
			listingID = o.listingID
		}
	}

	for _, o := range offers {
		if !o.live {
			o.live, o.sold, o.before, o.listingID = true, 0, 0, listingID
		}
	}

	return httpclienttest.JSON(obj{"listingId": listingID})
}

func (f *fakeEbay) offering(method, path string, values url.Values, body obj) httpclienttest.Answer {
	id, action, _ := strings.Cut(path, "/")

	if id == "publish_by_inventory_item_group" {
		offers := []*ebayOffer{}
		for _, sku := range f.groups[body["inventoryItemGroupKey"].(string)]["variantSKUs"].([]any) {
			offers = append(offers, f.offer(sku.(string)))
		}

		return f.publish(offers)
	}

	if id == "" && method == "POST" {
		sku := body["sku"].(string)
		if f.offer(sku) != nil {
			return ebayRefusal(400, "Offer entity already exists.")
		}
		if f.items[sku] == nil {
			return ebayRefusal(400, "The item doesn't exist.")
		}

		f.nextID++
		f.offers = append(f.offers, &ebayOffer{id: fmt.Sprintf("offer-%d", f.nextID), sku: sku, body: body})

		return httpclienttest.JSON(obj{"offerId": fmt.Sprintf("offer-%d", f.nextID)}).WithStatus(201)
	}

	if id == "" {
		o := f.offer(values.Get("sku"))
		if o == nil {
			return ebayRefusal(404, "This Offer is not available.")
		}

		return httpclienttest.JSON(obj{"total": 1, "offers": []obj{o.node()}})
	}

	at := slices.IndexFunc(f.offers, func(o *ebayOffer) bool { return o.id == id })
	if at < 0 {
		return ebayRefusal(404, "This Offer is not available.")
	}
	o := f.offers[at]

	switch {
	case action == "publish":
		return f.publish([]*ebayOffer{o})
	case action == "withdraw":
		o.live = false

		return httpclienttest.JSON(obj{"listingId": o.listingID})
	case method == "PUT":
		o.body = body

		return httpclienttest.Status(204)
	}

	return httpclienttest.JSON(o.node())
}

func (o *ebayOffer) node() obj {
	node := obj{"offerId": o.id, "status": "UNPUBLISHED"}
	for name, value := range o.body {
		node[name] = value
	}

	if o.live {
		node["status"] = "PUBLISHED"
		node["listing"] = obj{"listingId": o.listingID, "listingStatus": "ACTIVE", "soldQuantity": o.sold}
	}

	return node
}
