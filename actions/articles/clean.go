package articles

import (
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
)

var (
	player = regexp.MustCompile(`^https://(www\.youtube(-nocookie)?\.com/embed/|player\.vimeo\.com/video/)[\w-]+(\?[\w=&;-]*)?$`)
	number = regexp.MustCompile(`^\d{1,5}$`)
)

var allowed = allow()

func allow() *bluemonday.Policy {
	p := bluemonday.NewPolicy()

	p.AllowElements(
		"h1", "h2", "h3", "h4", "h5", "h6", "p", "br", "hr", "blockquote", "pre", "code",
		"strong", "b", "em", "i", "u", "s", "del", "sub", "sup", "ul", "ol", "li", "figure", "figcaption",
	)
	p.AllowTables()
	p.AllowAttrs("start").Matching(number).OnElements("ol")

	p.AllowStandardURLs()
	p.AllowURLSchemes("http", "https", "mailto", "tel")
	p.RequireNoFollowOnLinks(false)
	p.AllowAttrs("href").OnElements("a")

	p.AllowAttrs("src", "alt").OnElements("img")
	p.AllowAttrs("width", "height").Matching(number).OnElements("img")
	p.AllowAttrs("src").Matching(player).OnElements("iframe")
	p.AllowAttrs("title").OnElements("iframe")

	return p
}

// Clean leaves only the HTML that text, pictures, and videos of YouTube and
// Vimeo need. Scripts, styles, forms and everything else are taken out.
func Clean(body string) string { return strings.TrimSpace(allowed.Sanitize(body)) }
