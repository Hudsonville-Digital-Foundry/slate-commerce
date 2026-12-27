package policies

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
)

// owned are the records in the admin that belong to one store, by the start of
// their address. The query finds that store.
var owned = map[string]string{
	"/orders/{order}": "select store_id from orders where id = ?",
	"/products/{product}/listings/{connection}":     "select store_id from sync_connections where id = ?",
	"/listings/{connection}":                        "select store_id from sync_connections where id = ?",
	"/listings/{listing}":                           "select c.store_id from sync_listings l join sync_connections c on c.id = l.sync_connection_id where l.id = ?",
	"/collections/{collection}":                     "select store_id from collections where id = ?",
	"/singles/lots/{lot}":                           "select store_id from lots where id = ?",
	"/singles/scans/{scan}":                         "select store_id from card_scans where id = ?",
	"/singles/tcgplayer/files/{file}":               "select store_id from tcgplayer_files where id = ?",
	"/discounts/{discount}":                         "select store_id from discounts where id = ?",
	"/subscriptions/{subscription}":                 "select store_id from subscriptions where id = ?",
	"/wholesale/applications/{company_application}": "select store_id from company_applications where id = ?",
	"/rewards/{reward}":                             "select store_id from rewards where id = ?",
	"/rewards/levels/{level}":                       "select store_id from reward_levels where id = ?",
	"/trade-ins/{trade_in}":                         "select store_id from trade_ins where id = ?",
	"/trade-in-rates/{trade_in_rate}":               "select store_id from trade_in_rates where id = ?",
	"/consignments/{consignment}":                   "select store_id from consignments where id = ?",
	"/consignment-items/{item}":                     "select c.store_id from consignment_items i join consignments c on c.id = i.consignment_id where i.id = ?",
	"/repairs/{repair}":                             "select store_id from repairs where id = ?",
	"/prints/{print_job}":                           "select o.store_id from print_jobs j join orders o on o.id = j.order_id where j.id = ?",
	"/events/dates/{date}":                          ofDate,
	"/check-in/{date}":                              ofDate,
	"/events/bookings/{booking}":                    "select store_id from bookings where id = ?",
	"/marketing/flows/{flow}":                       "select store_id from marketing_flows where id = ?",
	"/marketing/steps/{step}":                       "select f.store_id from marketing_flow_steps s join marketing_flows f on f.id = s.marketing_flow_id where s.id = ?",
	"/marketing/campaigns/{campaign}":               "select store_id from marketing_campaigns where id = ?",
	"/marketing/segments/{segment}":                 "select store_id from marketing_segments where id = ?",
	"/marketing/texts/campaigns/{campaign}":         "select store_id from text_campaigns where id = ?",
	"/marketing/social/posts/{post}":                "select store_id from social_posts where id = ?",
	"/marketing/social/accounts/{account}":          "select store_id from social_accounts where id = ?",
	"/redirects/{redirect}":                         "select store_id from redirects where id = ?",
	"/settings/shipping-rates/{shipping_rate}":      "select store_id from shipping_rates where id = ?",
	"/site/releases/{release}":                      "select store_id from site_releases where id = ?",
	// Every store shares the repair guides that aren't on a website...
	"/website/articles/{article}": "select store_id from articles where id = ? and not (kind = 'guide' and published_revision_id is null)",
}

const ofDate = "select a.store_id from event_dates d join events e on e.id = d.event_id join articles a on a.id = e.article_id where d.id = ?"

// OwnerOf finds the query for the store that a page's record belongs to, and the
// name of its parameter in the address.
func OwnerOf(uri string) (query, parameter string) {
	uri = strings.TrimPrefix(uri, "/admin")
	for start, query := range owned {
		if uri == start || strings.HasPrefix(uri, start+"/") {
			return query, start[strings.LastIndex(start, "{")+1 : len(start)-1]
		}
	}

	return "", ""
}

// InTheirStores hides the records of stores that whoever is signed in doesn't work
// on. Lists leave them out by themselves.
var InTheirStores = web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
	may := access.From(r)
	query, parameter := OwnerOf(r.Route().URI)
	if may.Stores() == nil || query == "" {
		return next(r)
	}

	id, err := strconv.ParseInt(r.PathValue(parameter), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	found, err := db.Select[int64](r, query, id)
	if err != nil {
		return web.Fail(err)
	}
	if slices.ContainsFunc(found, func(store int64) bool { return !may.InStore(store) }) {
		return web.Abort(http.StatusNotFound)
	}

	return next(r)
})
