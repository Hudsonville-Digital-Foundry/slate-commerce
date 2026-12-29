package catalog

import "github.com/microcosm-cc/bluemonday"

var harmless = allowDesign()

func allowDesign() *bluemonday.Policy {
	p := bluemonday.NewPolicy()

	p.AllowElements(
		"h1", "h2", "h3", "h4", "h5", "h6", "p", "br", "wbr", "hr", "blockquote", "q", "cite", "pre", "code", "kbd", "samp", "var",
		"strong", "b", "em", "i", "u", "s", "del", "ins", "sub", "sup", "small", "mark", "abbr", "time", "span", "font", "center",
		"ul", "ol", "li", "dl", "dt", "dd", "figure", "figcaption", "details", "summary", "address",
		"div", "section", "article", "aside", "header", "footer", "main", "nav", "picture",
		"table", "caption", "colgroup", "col", "thead", "tbody", "tfoot", "tr", "td", "th",
		"a", "img", "source", "video", "audio", "track", "iframe",
	)

	p.AllowStandardURLs()
	p.AllowURLSchemes("http", "https", "mailto", "tel")
	p.AllowDataURIImages()
	p.RequireNoFollowOnLinks(false)

	// None of these can run anything in a browser, styles included...
	p.AllowAttrs(
		"id", "class", "style", "title", "lang", "dir", "role", "align", "valign", "width", "height", "border", "color", "face", "size", "bgcolor",
		"cellpadding", "cellspacing", "colspan", "rowspan", "scope", "headers", "span", "start", "value", "type", "reversed", "datetime", "open",
		"aria-label", "aria-labelledby", "aria-describedby", "aria-hidden",
	).Globally()
	p.AllowDataAttributes()

	p.AllowAttrs("href", "name", "target", "rel").OnElements("a")
	p.AllowAttrs("cite").OnElements("blockquote", "q")
	p.AllowAttrs("src").OnElements("img", "source", "video", "audio", "track", "iframe")
	p.AllowAttrs("alt", "srcset", "sizes", "loading", "decoding").OnElements("img", "source")
	p.AllowAttrs("media").OnElements("source")
	p.AllowAttrs("poster", "controls", "autoplay", "loop", "muted", "playsinline", "preload").OnElements("video", "audio")
	p.AllowAttrs("kind", "srclang", "label", "default").OnElements("track")
	p.AllowAttrs("allow", "allowfullscreen", "frameborder", "loading", "referrerpolicy", "sandbox", "scrolling").OnElements("iframe")
	p.AllowNoAttrs().OnElements("a", "img", "span", "font", "div", "video", "audio", "iframe")

	return p
}

// WithoutScripts takes scripts and forms out of a description, and leaves its
// looks alone. docs/products.md says why.
func WithoutScripts(description string) string { return harmless.Sanitize(description) }
