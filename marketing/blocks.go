package marketing

import (
	"context"
	"iter"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/branding"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	maxBlocks   = 50
	maxText     = 10_000
	maxProducts = 12
)

// texts allows what the designer's editor can write, which mail apps can show.
var texts = func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("p", "br", "strong", "b", "em", "i", "u", "s", "ul", "ol", "li")
	p.AllowAttrs("href").OnElements("a")
	p.RequireParseableURLs(true)
	p.AllowURLSchemes("http", "https", "mailto", "tel")
	p.RequireNoFollowOnLinks(false)

	return p
}()

// every returns all blocks, those in columns after the block that has them.
func every(blocks []models.Block) iter.Seq[models.Block] {
	return func(yield func(models.Block) bool) {
		for _, block := range blocks {
			if !yield(block) {
				return
			}
			for _, column := range block.Columns {
				for _, nested := range column {
					if !yield(nested) {
						return
					}
				}
			}
		}
	}
}

// prepare checks what staff made in the designer, and leaves out what emails
// can't have. It doesn't mind what is still missing.
func prepare(ctx context.Context, blocks []models.Block) ([]models.Block, error) {
	made := make([]models.Block, len(blocks))

	for i, block := range blocks {
		block, err := prepareBlock(ctx, block)
		if err != nil {
			return nil, err
		}

		if block.Kind != models.BlockColumns {
			block.Columns = nil
			made[i] = block

			continue
		}

		if len(block.Columns) != 2 {
			return nil, &Problem{"blocks", "Columns come in pairs."}
		}

		columns := make([][]models.Block, len(block.Columns))
		for at, column := range block.Columns {
			columns[at] = []models.Block{}
			for _, nested := range column {
				if nested, err = prepareBlock(ctx, nested); err != nil {
					return nil, err
				}
				if nested.Kind == models.BlockColumns {
					return nil, &Problem{"blocks", "Columns can't have columns in them."}
				}
				nested.Tone, nested.Color, nested.Columns = "", "", nil
				columns[at] = append(columns[at], nested)
			}
		}
		block.Columns = columns
		made[i] = block
	}

	if len(slices.Collect(every(made))) > maxBlocks {
		return nil, &Problem{"blocks", "An email can have up to 50 parts."}
	}

	return made, nil
}

func prepareBlock(ctx context.Context, block models.Block) (models.Block, error) {
	block.URL = absolute(ctx, strings.TrimSpace(block.URL))
	if block.HTML != "" {
		block.HTML = strings.TrimSpace(texts.Sanitize(onAnchors(block.HTML, func(address string) string { return absolute(ctx, address) })))
	}

	if problem := checkBlock(ctx, block); problem != "" {
		return block, &Problem{"blocks", problem}
	}

	return block, nil
}

// absolute turns an address such as /products/mug into one that works in an
// email.
func absolute(ctx context.Context, address string) string {
	if strings.HasPrefix(address, "/") && !strings.HasPrefix(address, "//") {
		return store.From(ctx).SiteURL + address
	}

	return address
}

// checkBlock says what is wrong with a block, apart from what is still missing.
func checkBlock(ctx context.Context, block models.Block) string {
	kinds := []string{
		models.BlockHeading, models.BlockText, models.BlockImage, models.BlockButton, models.BlockProduct, models.BlockDivider,
		models.BlockSpace, models.BlockColumns, models.BlockDiscount,
	}

	switch {
	case !slices.Contains(kinds, block.Kind):
		return "Choose what to add."
	case len(block.Text) > maxText || len(block.HTML) > 2*maxText:
		return "A text is too long."
	case block.URL != "" && !isWebAddress(block.URL):
		return "Links have to start with https://"
	case len(block.ID) > 40 || strings.ContainsAny(block.ID, ": "):
		return "Load the page again, and try once more."
	case len(block.Products()) > maxProducts || block.Count < 0 || block.Count > maxProducts:
		return "Show up to 12 products together."
	case block.PerRow < 0 || block.PerRow > 3:
		return "Show up to 3 products next to each other."
	case len(block.Button) > 100 || len(block.Code) > 100:
		return "The text on a button or a code is too long."
	case block.Tone == models.ToneOwn && !branding.Color.MatchString(block.Color):
		return "Choose a color for the background."
	}

	if block.ImageURL != "" && !isWebAddress(block.ImageURL) {
		if _, ours := images.Name(ctx, block.ImageURL); !ours {
			return "Upload the image again."
		}
	}

	return ""
}

func isWebAddress(address string) bool {
	parsed, err := url.Parse(address)

	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != ""
}

// unfinished says what a block still needs before it can be sent.
func unfinished(block models.Block) string {
	if blank := leftover(block.Text + block.HTML + block.Button); blank != "" {
		return "Fill in " + blank + " first. It comes from the template."
	}

	switch block.Kind {
	case models.BlockHeading:
		if strings.TrimSpace(block.Text) == "" {
			return "Write a heading, or remove its part."
		}
	case models.BlockText:
		if !hasWords(block) {
			return "Write a text, or remove its part."
		}
	case models.BlockImage:
		if block.ImageURL == "" {
			return "Upload an image, or remove its part."
		}
	case models.BlockButton:
		if strings.TrimSpace(block.Text) == "" || block.URL == "" {
			return "A button needs a text and a link."
		}
	case models.BlockProduct:
		if block.Source == "" && len(block.Products()) == 0 {
			return "Choose a product, or remove its part."
		}
	case models.BlockDiscount:
		if block.Code == "" {
			return "Choose a discount code, or remove its part."
		}
	case models.BlockColumns:
		if len(slices.Concat(block.Columns...)) == 0 {
			return "Put something in your columns, or remove them."
		}
	}

	return ""
}

func hasWords(block models.Block) bool {
	if block.HTML == "" {
		return strings.TrimSpace(block.Text) != ""
	}

	return strings.TrimSpace(html.UnescapeString(tags.ReplaceAllString(block.HTML, ""))) != ""
}

var tags = regexp.MustCompile(`<[^>]*>`)

// addressesIn lists where the links in a campaign lead. It starts with one for
// each of its blocks, because emails from before the designer count them so.
func addressesIn(blocks []models.Block) []string {
	addresses := make([]string, len(blocks))
	for i, block := range blocks {
		addresses[i] = block.URL
	}

	add := func(address string) string {
		if isWebAddress(address) && !slices.Contains(addresses, address) {
			addresses = append(addresses, address)
		}

		return address
	}
	for block := range every(blocks) {
		add(block.URL)
		onAnchors(block.HTML, add)
	}

	return addresses
}

// onAnchors lets change rewrite the address of every link in a text.
func onAnchors(text string, change func(address string) string) string {
	return rewrite(text, func(node *html.Node) {
		if node.DataAtom != atom.A {
			return
		}
		for i, attribute := range node.Attr {
			if attribute.Key == "href" {
				node.Attr[i].Val = change(attribute.Val)
			}
		}
	})
}

// styled gives the parts of a text the space that mail apps would each choose
// differently.
func styled(text string) string {
	return rewrite(text, func(node *html.Node) {
		space := "12px"
		if node.NextSibling == nil {
			space = "0"
		}

		style := ""
		switch node.DataAtom {
		case atom.P:
			style = "margin: 0 0 " + space + ";"
			if node.Parent.DataAtom == atom.Li {
				style = "margin: 0;"
			}
		case atom.Ul, atom.Ol:
			style = "margin: 0 0 " + space + "; padding-left: 24px;"
		case atom.Li:
			style = "margin: 0 0 4px;"
		default:
			return
		}
		node.Attr = append(node.Attr, html.Attribute{Key: "style", Val: style})
	})
}

func rewrite(text string, each func(node *html.Node)) string {
	if text == "" {
		return ""
	}

	body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(text), body)
	if err != nil {
		return html.EscapeString(text)
	}
	for _, node := range nodes {
		body.AppendChild(node)
	}

	for node := range body.Descendants() {
		if node.Type == html.ElementNode {
			each(node)
		}
	}

	var out strings.Builder
	for node := range body.ChildNodes() {
		if err := html.Render(&out, node); err != nil {
			return html.EscapeString(text)
		}
	}

	return out.String()
}
