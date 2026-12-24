package bluesky

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/hudsonville-digital-foundry/slate-commerce/network"
)

// facet marks a part of a text, by its place in bytes. Bluesky finds no links
// by itself.
type facet struct {
	Index    span             `json:"index"`
	Features []map[string]any `json:"features"`
}

type span struct {
	Start int `json:"byteStart"`
	End   int `json:"byteEnd"`
}

var (
	links = regexp.MustCompile(`https?://[^\s<>"]+`)
	tags  = regexp.MustCompile(`(?:^|\s)(#[\p{L}\p{N}_]*\p{L}[\p{L}\p{N}_]*)`)
)

const shownLink = 30

// compose writes the text of a post. A link goes below it when there are
// images, because Bluesky shows either those or a link's card.
func compose(post network.Post) (string, []facet) {
	text, facets := post.Text, []facet{}

	for _, at := range links.FindAllStringIndex(text, -1) {
		address := strings.TrimRight(text[at[0]:at[1]], ".,;:!?)'")
		facets = append(facets, linked(at[0], at[0]+len(address), address))
	}

	for _, at := range tags.FindAllStringSubmatchIndex(text, -1) {
		facets = append(facets, facet{span{at[2], at[3]}, []map[string]any{
			{"$type": "app.bsky.richtext.facet#tag", "tag": text[at[2]+1 : at[3]]},
		}})
	}

	if len(post.Images) > 0 && post.Link != "" {
		if text != "" {
			text += "\n\n"
		}

		start := len(text)
		text += shorten(post.Link)
		facets = append(facets, linked(start, len(text), post.Link))
	}

	return text, facets
}

func linked(start, end int, address string) facet {
	return facet{span{start, end}, []map[string]any{{"$type": "app.bsky.richtext.facet#link", "uri": address}}}
}

// shorten is what people see of a link, which leads to all of it.
func shorten(link string) string {
	shown := link
	if parsed, err := url.Parse(link); err == nil {
		shown = host(link) + strings.TrimSuffix(parsed.Path, "/")
	}

	if utf8.RuneCountInString(shown) > shownLink {
		shown = string([]rune(shown)[:shownLink-1]) + "…"
	}

	return shown
}
