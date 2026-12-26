package feature_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
)

const etsyShop = 77

// fakeEtsy counts a sale off a listing by itself, and refuses listings with
// nothing left, like Etsy does.
type fakeEtsy struct {
	ctx context.Context

	listings []*etsyListing
	receipts []obj
	nextID   int64
	grants   int
	// challenge is what the sign-in started with.
	challenge string
	renewals  int
	uploads   int

	writes []string
	before func(method, path string, req *httpclienttest.Request) httpclienttest.Answer
}

type etsyListing struct {
	id, shop   int64
	state      string
	fields     url.Values
	images     []int64
	products   []obj
	attributes map[string]url.Values
	shows      []any
}

func newFakeEtsy(client *laraveltest.Client) *fakeEtsy {
	return &fakeEtsy{ctx: client.Context(), nextID: 1000}
}

func (f *fakeEtsy) id() int64 {
	f.nextID++

	return f.nextID
}

func (f *fakeEtsy) find(id string) *etsyListing {
	for _, l := range f.listings {
		if strconv.FormatInt(l.id, 10) == id {
			return l
		}
	}

	return nil
}

// having finds the listing that a SKU is in.
func (f *fakeEtsy) having(sku string) *etsyListing {
	for _, l := range f.listings {
		if l.product(sku) != nil {
			return l
		}
	}

	return nil
}

func (l *etsyListing) product(sku string) obj {
	for _, p := range l.products {
		if p["sku"] == sku {
			return p
		}
	}

	return nil
}

func offeringOf(p obj) obj { return p["offerings"].([]any)[0].(obj) }

func (l *etsyListing) count(sku string) int64 {
	return int64(offeringOf(l.product(sku))["quantity"].(float64))
}

func (l *etsyListing) total() (total int64) {
	for _, p := range l.products {
		total += int64(offeringOf(p)["quantity"].(float64))
	}

	return total
}

// left is what shoppers can still buy.
func (f *fakeEtsy) left(sku string) int64 {
	if l := f.having(sku); l != nil && l.state == "active" {
		return l.count(sku)
	}

	return 0
}

func etsyAmount(cents int64) obj {
	return obj{"amount": cents, "divisor": 100, "currency_code": "USD"}
}

// buy is a shopper who buys and pays right away.
func (f *fakeEtsy) buy(sku string, units int64) obj {
	if f.left(sku) < units {
		panic("the fake Etsy has no " + sku + " left")
	}

	l := f.having(sku)
	offeringOf(l.product(sku))["quantity"] = float64(l.count(sku) - units)
	if l.total() == 0 {
		l.state = "sold_out"
	}

	now := date.Now(f.ctx).Unix()
	order := obj{
		"receipt_id": f.id(), "status": "Paid", "is_paid": true, "is_shipped": false, "created_timestamp": now, "updated_timestamp": now,
		"name": "Ada Lovelace", "first_line": "1 Main St", "second_line": nil, "city": "Hudsonville", "state": "MI", "zip": "49426", "country_iso": "US",
		"buyer_email": nil, "message_from_buyer": "Please hurry", "gift_message": "",
		"grandtotal": etsyAmount(2650), "subtotal": etsyAmount(2000), "total_price": etsyAmount(2200), "total_shipping_cost": etsyAmount(400),
		"total_tax_cost": etsyAmount(150), "total_vat_cost": etsyAmount(0), "discount_amt": etsyAmount(200), "gift_wrap_price": etsyAmount(100),
		"refunds": []obj{},
		"transactions": []obj{{
			"transaction_id": f.id(), "listing_id": l.id, "title": "Sold on Etsy", "sku": sku, "quantity": units, "price": etsyAmount(2200 / units),
			"is_digital": false, "paid_timestamp": now, "shipped_timestamp": nil, "shipping_method": "Standard", "variations": []obj{},
		}},
	}
	f.receipts = append(f.receipts, order)

	return order
}

func etsyRefusal(status int, message string) httpclienttest.Answer {
	return httpclienttest.JSON(obj{"error": message}).WithStatus(status)
}

func form(req *httpclienttest.Request) url.Values {
	values := url.Values{}
	for name, value := range req.Data() {
		values.Set(name, fmt.Sprint(value))
	}

	return values
}

func (f *fakeEtsy) answer(req *httpclienttest.Request) httpclienttest.Answer {
	path, values := query(req)
	path = strings.TrimPrefix(path, "/v3")

	if path == "/public/oauth/token" {
		body := form(req)
		sum := sha256.Sum256([]byte(body.Get("code_verifier")))

		switch {
		case body.Get("client_id") != "keystring":
			return etsyRefusal(401, "invalid_client")
		case body.Get("grant_type") == "refresh_token" && body.Get("refresh_token") != fmt.Sprintf("refresh-%d", f.grants):
			return etsyRefusal(400, "invalid_grant")
		case body.Get("grant_type") == "authorization_code" && base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge:
			return etsyRefusal(400, "invalid_grant")
		}
		f.grants++

		return httpclienttest.JSON(obj{"access_token": fmt.Sprintf("5.token-%d", f.grants), "refresh_token": fmt.Sprintf("refresh-%d", f.grants), "expires_in": 3600})
	}

	path = strings.TrimPrefix(path, "/application")

	if !req.HasHeader("x-api-key", "keystring:shared") {
		return etsyRefusal(403, "Shared secret is required in x-api-key header.")
	}
	if !req.HasHeader("Authorization", fmt.Sprintf("Bearer 5.token-%d", f.grants)) {
		return etsyRefusal(401, "invalid_token")
	}

	if f.before != nil {
		if answer := f.before(req.Method, path, req); answer != nil {
			return answer
		}
	}
	if req.Method != "GET" {
		f.writes = append(f.writes, req.Method+" "+path)
	}

	shop := "/shops/" + strconv.Itoa(etsyShop)

	switch path {
	case "/users/me":
		return httpclienttest.JSON(obj{"user_id": 5, "shop_id": etsyShop})
	case shop:
		return httpclienttest.JSON(obj{"shop_id": etsyShop, "shop_name": "HudsonvilleMakes", "currency_code": "USD"})
	case shop + "/receipts":
		return f.list(values)
	case shop + "/shipping-profiles":
		return httpclienttest.JSON(obj{"results": []obj{{"shipping_profile_id": 31, "title": "Small parcels"}}})
	case shop + "/policies/return":
		return httpclienttest.JSON(obj{"results": []obj{{"return_policy_id": 41, "accepts_returns": true, "accepts_exchanges": true, "return_deadline": 30}}})
	case shop + "/readiness-state-definitions":
		return httpclienttest.JSON(obj{"results": []obj{{"readiness_state_id": 51, "readiness_state": "ready_to_ship", "processing_days_display_label": "1-2 days"}}})
	case "/seller-taxonomy/nodes":
		return httpclienttest.JSON(obj{"results": []obj{
			{"id": 1, "name": "Home & Living", "children": []obj{{"id": 2, "name": "Kitchen & Dining", "children": []obj{{"id": 3, "name": "Mugs", "children": []obj{}}}}}},
			{"id": 9, "name": "Clothing", "children": []obj{}},
		}})
	case "/seller-taxonomy/nodes/3/properties":
		return httpclienttest.JSON(obj{"results": []obj{
			{"property_id": 200, "display_name": "Primary color", "supports_attributes": true, "possible_values": []obj{{"value_id": 1, "name": "Black", "scale_id": nil}, {"value_id": 2, "name": "Blue", "scale_id": nil}}},
			{"property_id": 300, "display_name": "Width", "supports_attributes": true, "possible_values": []obj{}},
		}})
	case shop + "/listings":
		return f.create(form(req))
	case "/listings/batch", "/listings/batch/inventory":
		return f.batch(path, strings.Split(values.Get("listing_ids"), ","))
	}

	owned, public := strings.CutPrefix(path, shop+"/listings/")
	if !public {
		owned = strings.TrimPrefix(path, "/listings/")
	}
	id, part, _ := strings.Cut(owned, "/")

	l := f.find(id)
	if l == nil {
		return etsyRefusal(404, "Resource not found")
	}

	switch {
	case part == "" && req.Method == "GET":
		return httpclienttest.JSON(l.node())
	case part == "" && req.Method == "PATCH":
		return f.change(l, form(req))
	case part == "images" && len(req.Files) == 1:
		f.uploads++

		return httpclienttest.JSON(obj{"listing_image_id": f.id()}).WithStatus(201)
	case part == "inventory" && req.Method == "GET":
		return httpclienttest.JSON(l.inventory())
	case part == "inventory" && req.Method == "PUT":
		return f.replace(l, req.Data(), values)
	case part == "variation-images":
		l.shows = req.Data()["variation_images"].([]any)

		return httpclienttest.JSON(obj{})
	case strings.HasPrefix(part, "properties/"):
		if req.Method == "DELETE" {
			delete(l.attributes, strings.TrimPrefix(part, "properties/"))

			return httpclienttest.Status(204)
		}
		l.attributes[strings.TrimPrefix(part, "properties/")] = form(req)

		return httpclienttest.JSON(obj{})
	}

	panic("the fake Etsy doesn't know " + req.Method + " " + path)
}

func (l *etsyListing) node() obj {
	return obj{"listing_id": l.id, "shop_id": l.shop, "state": l.state, "listing_type": "physical"}
}

func (l *etsyListing) inventory() obj {
	products, varies := []obj{}, []int64{}

	for _, p := range l.products {
		p = maps.Clone(p)
		offering := maps.Clone(offeringOf(p))
		offering["offering_id"], offering["is_deleted"] = 1, false
		offering["price"] = etsyAmount(int64(offering["price"].(float64)*100 + 0.5))
		p["product_id"], p["is_deleted"], p["offerings"] = 1, false, []obj{offering}
		products = append(products, p)

		varies = varies[:0]
		for _, property := range p["property_values"].([]any) {
			varies = append(varies, int64(property.(obj)["property_id"].(float64)))
		}
	}

	return obj{"products": products, "price_on_property": varies, "quantity_on_property": varies, "sku_on_property": varies, "readiness_state_on_property": []int64{}}
}

func (f *fakeEtsy) batch(path string, ids []string) httpclienttest.Answer {
	results := []obj{}

	for _, id := range ids {
		l := f.find(id)
		switch {
		case l == nil && strings.HasSuffix(path, "inventory"):
			return etsyRefusal(404, "Resource not found")
		case l == nil:
			continue
		}

		node := l.node()
		if strings.HasSuffix(path, "inventory") {
			node["inventory"] = l.inventory()
		}
		results = append(results, node)
	}

	return httpclienttest.JSON(obj{"count": len(results), "results": results})
}

func (f *fakeEtsy) create(fields url.Values) httpclienttest.Answer {
	for _, required := range []string{"quantity", "title", "description", "price", "who_made", "when_made", "taxonomy_id", "shipping_profile_id", "return_policy_id", "readiness_state_id"} {
		if fields.Get(required) == "" {
			return etsyRefusal(400, "Expected value for '"+required+"'")
		}
	}

	price, _ := strconv.ParseFloat(fields.Get("price"), 64)
	l := &etsyListing{id: f.id(), shop: etsyShop, state: "draft", fields: fields, attributes: map[string]url.Values{}, products: []obj{{
		"sku": "", "property_values": []any{}, "offerings": []any{obj{"price": price, "quantity": 1.0, "is_enabled": true, "readiness_state_id": 51.0}},
	}}}
	f.listings = append(f.listings, l)

	return httpclienttest.JSON(l.node()).WithStatus(201)
}

func (f *fakeEtsy) change(l *etsyListing, fields url.Values) httpclienttest.Answer {
	if ids := fields.Get("image_ids"); ids != "" {
		l.images = nil
		for id := range strings.SplitSeq(ids, ",") {
			number, _ := strconv.ParseInt(id, 10, 64)
			l.images = append(l.images, number)
		}
	}

	switch state := fields.Get("state"); {
	case state == "active" && fields.Get("title")+l.fields.Get("title") == "":
		return etsyRefusal(400, "A title is required.")
	case state == "active" && len(l.images) == 0:
		return etsyRefusal(400, "A listing needs an image to be published.")
	case state == "active" && l.fields.Get("who_made") == "someone_else" && l.fields.Get("is_supply") == "false":
		return etsyRefusal(400, "This item isn't eligible to be sold on Etsy.")
	case state == "active":
		if l.state == "sold_out" {
			f.renewals++
			offeringOf(l.products[0])["quantity"] = 1.0
		}
		l.state = "active"
	case state == "inactive":
		l.state = "inactive"
	}

	for name := range fields {
		if name != "state" {
			l.fields.Set(name, fields.Get(name))
		}
	}

	return httpclienttest.JSON(l.node())
}

func (f *fakeEtsy) replace(l *etsyListing, body obj, values url.Values) httpclienttest.Answer {
	if l.state == "sold_out" {
		return etsyRefusal(400, "The listing isn't editable.")
	}

	products, total := []obj{}, 0.0
	for _, p := range body["products"].([]any) {
		p := p.(obj)
		for _, readOnly := range []string{"product_id", "is_deleted"} {
			if _, ok := p[readOnly]; ok {
				return etsyRefusal(400, "Unknown field "+readOnly)
			}
		}

		properties := p["property_values"].([]any)
		if len(properties) > 2 && values.Get("max_variations_supported") != "3" {
			return etsyRefusal(400, "Too many variations.")
		}
		for _, property := range properties {
			property := property.(obj)
			value := property["values"].([]any)[0].(string)
			if strings.ContainsAny(value, "()") {
				return etsyRefusal(400, "Invalid characters.")
			}
			property["value_ids"] = []any{float64(len(value))}
		}

		total += offeringOf(p)["quantity"].(float64)
		products = append(products, p)
	}

	if total < 1 {
		return etsyRefusal(400, "The quantity cannot be less than 1.")
	}
	if total > 999 {
		return etsyRefusal(400, "The quantity cannot be more than 999.")
	}
	l.products = products

	return httpclienttest.JSON(l.inventory())
}

func (f *fakeEtsy) list(values url.Values) httpclienttest.Answer {
	from, _ := strconv.ParseInt(values.Get("min_last_modified"), 10, 64)
	offset, _ := strconv.Atoi(values.Get("offset"))
	limit, _ := strconv.Atoi(values.Get("limit"))

	updated := func(o obj) int64 { return o["updated_timestamp"].(int64) }
	found := slices.DeleteFunc(slices.Clone(f.receipts), func(o obj) bool { return updated(o) < from })
	slices.SortStableFunc(found, func(a, b obj) int { return int(updated(a) - updated(b)) })
	offset = min(offset, len(found))

	return httpclienttest.JSON(obj{"count": len(found), "results": found[offset:min(offset+limit, len(found))]})
}
