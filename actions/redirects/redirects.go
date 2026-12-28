// Package redirects sends visitors of a store's old addresses to the new ones.
package redirects

import (
	"context"
	"errors"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	wildcard = "*"
	// A unique index in PostgreSQL can't hold much longer values...
	maxPath = 1000
	maxHops = 20
)

// Problem is something about a redirect that staff have to correct.
type Problem struct{ Field, Message string }

func (p *Problem) Error() string { return p.Message }

// Rule is an old address and where it leads now.
type Rule struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Usual holds the rules that fit most stores on another platform, for a
// storefront with the addresses that the Astro starter has.
var Usual = map[string][]Rule{
	"shopify": {
		{"/collections/*/products/*", "/products/*"},
		{"/collections", "/"},
		{"/collections/all", "/"},
		{"/blogs/*", "/blog"},
		{"/blogs/*/*", "/blog/*"},
	},
	"woocommerce": {
		{"/product/*", "/products/*"},
		{"/product-category/*", "/collections/*"},
		{"/product-category/*/*", "/collections/*"},
		{"/product-category/*/*/*", "/collections/*"},
		{"/shop", "/"},
	},
}

// keyOf is how a store's old address is kept. No two redirects may have the
// same path, so that of any store but the first starts with the store. Slate
// 0.1 takes that for an address that nobody visits.
func keyOf(storeID int64, path string) string { return prefix(storeID) + path }

func prefix(storeID int64) string {
	if storeID == models.FirstStore {
		return ""
	}

	return "store:" + strconv.FormatInt(storeID, 10)
}

// From is the old address of a redirect, as staff wrote it.
func From(redirect models.Redirect) string {
	return strings.TrimPrefix(redirect.Path, prefix(redirect.StoreID))
}

// AddUsual adds a platform's usual rules, and leaves the ones that are there
// alone. It returns how many it added.
func AddUsual(ctx context.Context, platform string) (int, error) {
	added := 0

	err := db.Transaction(ctx, func(ctx context.Context) error {
		for _, rule := range Usual[platform] {
			exists, err := model.Query[models.Redirect]().WhereEq("path", keyOf(store.From(ctx).ID, rule.From)).Exists(ctx)
			if err != nil {
				return err
			}
			if exists {
				continue
			}

			if err := Save(ctx, &models.Redirect{}, rule); err != nil {
				return err
			}
			added++
		}

		return nil
	})

	return added, err
}

// Put saves a rule, and replaces the one with the same old address. It
// returns whether the rule is new.
func Put(ctx context.Context, rule Rule) (created bool, err error) {
	from, err := cleanFrom(rule.From)
	if err != nil {
		return false, err
	}

	redirect, err := model.Query[models.Redirect]().WhereEq("path", keyOf(store.From(ctx).ID, from)).First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return false, err
	}

	created = redirect.ID == 0

	return created, Save(ctx, &redirect, rule)
}

// Move sends visitors of a page to its new address. A redirect from the new
// address is taken out, because there is a page now.
func Move(ctx context.Context, from, to string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		there, err := cleanFrom(to)
		if err != nil {
			return err
		}

		if _, err := model.Query[models.Redirect]().WhereEq("path", keyOf(store.From(ctx).ID, there)).Delete(ctx); err != nil {
			return err
		}

		_, err = Put(ctx, Rule{From: from, To: to})

		return err
	})
}

// Save checks a rule and keeps it in the redirect. A new one is for the store
// that ctx is about.
func Save(ctx context.Context, redirect *models.Redirect, rule Rule) error {
	from, err := cleanFrom(rule.From)
	if err != nil {
		return err
	}

	to, err := cleanTo(rule.To)
	if err != nil {
		return err
	}

	if redirect.ID == 0 {
		redirect.StoreID = store.From(ctx).ID
	}

	redirect.Path = keyOf(redirect.StoreID, from)
	redirect.Target = to
	redirect.Parts = len(split(from))
	redirect.Wildcards = countWildcards(from)

	if wanted := countWildcards(to); wanted > redirect.Wildcards {
		return &Problem{"to", "The new address can't have more * than the old one."}
	}

	if strings.EqualFold(from, to) {
		return &Problem{"to", "The new address is the same as the old one."}
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := models.Save(ctx, redirect.ID, redirect); err != nil {
			return err
		}

		return checkCircle(ctx, redirect.StoreID, from)
	})
	if db.IsUniqueViolation(err) {
		return &Problem{"from", "This address already has a redirect."}
	}

	return err
}

// checkCircle follows the redirects from an old address, and refuses ones
// that a browser would follow forever.
func checkCircle(ctx context.Context, storeID int64, from string) error {
	at := strings.ReplaceAll(from, wildcard, "x")
	seen := []string{at}

	for range maxHops {
		to, found, err := find(ctx, storeID, at)
		if err != nil || !found || !strings.HasPrefix(to, "/") {
			return err
		}

		if at, err = clean(to); err != nil {
			return nil
		}

		seen = append(seen, at)
		if slices.Contains(seen[:len(seen)-1], at) {
			break
		}
	}

	return &Problem{"to", "This goes round in circles: " + strings.Join(seen, " to ") + "."}
}

// Find returns where an old address of the store that ctx is about leads. The address may have a query,
// which the new one keeps. Exact addresses go before those with a *, and
// among those the one with the most parts goes first.
func Find(ctx context.Context, address string) (string, bool, error) {
	return find(ctx, store.From(ctx).ID, address)
}

func find(ctx context.Context, storeID int64, address string) (string, bool, error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", false, nil
	}

	asked, err := clean(u.Path)
	if err != nil || asked == "/" {
		return "", false, nil
	}

	parts := split(asked)
	found, err := model.Query[models.Redirect]().WhereEq("store_id", storeID).
		WhereRaw("(wildcards = 0 and path = ? or wildcards > 0 and parts <= ?)", keyOf(storeID, strings.ToLower(asked)), len(parts)).
		OrderByRaw("wildcards > 0, parts desc, wildcards, id").
		Get(ctx)
	if err != nil {
		return "", false, err
	}

	for _, redirect := range found {
		values, ok := match(split(From(redirect)), parts)
		if !ok {
			continue
		}

		to, ok := fill(redirect.Target, values, u.RawQuery)
		if !ok {
			continue
		}

		// A rule such as /products/* to /products/gone also fits its own new address...
		if target, err := url.Parse(to); err == nil && target.Host == "" {
			if cleaned, err := clean(target.Path); err == nil && strings.EqualFold(cleaned, asked) {
				continue
			}
		}

		return to, true, nil
	}

	return "", false, nil
}

// match returns what each * stands for. One at the end stands for everything
// that follows.
func match(pattern, parts []string) ([]string, bool) {
	last := len(pattern) - 1
	if len(parts) < len(pattern) || (len(parts) > len(pattern) && pattern[last] != wildcard) {
		return nil, false
	}

	var values []string
	for i, want := range pattern {
		switch {
		case want == wildcard && i == last:
			values = append(values, escape(parts[i:]))
		case want == wildcard:
			values = append(values, escape(parts[i:i+1]))
		case want != strings.ToLower(parts[i]):
			return nil, false
		}
	}

	return values, true
}

// fill puts the values in place of each * in the target. When the target has
// fewer, it gets the last ones.
func fill(target string, values []string, query string) (string, bool) {
	address, rest := cutPath(target)
	parts := strings.Split(address, "/")
	values = values[len(values)-min(len(values), countWildcards(address)):]

	for i, part := range parts {
		if part == wildcard && len(values) > 0 {
			parts[i], values = values[0], values[1:]
		}
	}

	to, err := url.Parse(strings.Join(parts, "/") + rest)
	if err != nil {
		return "", false
	}

	switch {
	case to.RawQuery == "":
		to.RawQuery = query
	case query != "":
		to.RawQuery += "&" + query
	}

	return to.String(), true
}

func escape(parts []string) string {
	escaped := make([]string, len(parts))
	for i, part := range parts {
		escaped[i] = url.PathEscape(part)
	}

	return strings.Join(escaped, "/")
}

func cleanFrom(from string) (string, error) {
	from = strings.TrimSpace(from)
	u, err := url.Parse(from)

	switch {
	case from == "":
		return "", &Problem{"from", "Enter the old address."}
	case err != nil:
		return "", &Problem{"from", "This isn't an address."}
	case u.Host == "" && !strings.HasPrefix(from, "/"):
		return "", &Problem{"from", "Start the old address with a / or https://."}
	case u.RawQuery != "" || u.Fragment != "":
		return "", &Problem{"from", "Leave out the part of the old address from the ? or # on. Slate doesn't look at it."}
	}

	cleaned, err := clean(u.Path)

	switch {
	case err != nil:
		return "", &Problem{"from", "This isn't an address."}
	case cleaned == "/":
		return "", &Problem{"from", "The home page can't be redirected."}
	case len(cleaned) > maxPath:
		return "", &Problem{"from", "This address is too long."}
	case strings.Count(cleaned, wildcard) != countWildcards(cleaned):
		return "", &Problem{"from", "A * has to be a whole part of the address, such as /product/*."}
	}

	return strings.ToLower(cleaned), nil
}

func cleanTo(to string) (string, error) {
	to = strings.TrimSpace(to)
	u, err := url.Parse(to)

	switch {
	case to == "":
		return "", &Problem{"to", "Enter the new address."}
	case err != nil || strings.ContainsRune(to, '\\'):
		return "", &Problem{"to", "This isn't an address."}
	case len(to) > maxPath:
		return "", &Problem{"to", "This address is too long."}
	case strings.Contains(u.Host, wildcard):
		return "", &Problem{"to", "Name the website that the new address is on. A * only works after it."}
	case u.Host != "" && (u.Scheme == "https" || u.Scheme == "http"):
	case u.Host != "" || !strings.HasPrefix(to, "/") || strings.HasPrefix(to, "//"):
		return "", &Problem{"to", "Start the new address with a / or https://."}
	}

	address, _ := cutPath(to)
	if strings.Count(address, wildcard) != countWildcards(address) {
		return "", &Problem{"to", "A * has to be a whole part of the address, such as /products/*."}
	}

	return to, nil
}

var errPath = errors.New("not a path")

// clean gives every way to write a path the same form, apart from capitals.
func clean(p string) (string, error) {
	if !utf8.ValidString(p) || strings.ContainsRune(p, 0) {
		return "", errPath
	}

	return path.Clean("/" + p), nil
}

func split(p string) []string { return strings.Split(strings.TrimPrefix(p, "/"), "/") }

func countWildcards(address string) int {
	address, _ = cutPath(address)
	count := 0

	for part := range strings.SplitSeq(address, "/") {
		if part == wildcard {
			count++
		}
	}

	return count
}

// cutPath splits an address before its query or fragment.
func cutPath(address string) (before, after string) {
	if i := strings.IndexAny(address, "?#"); i >= 0 {
		return address[:i], address[i:]
	}

	return address, ""
}
