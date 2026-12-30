package marketing

import (
	"context"
	"html/template"
	"path"
	"slices"
	"strings"

	"go.laravel.com/mail"
	"golang.org/x/net/html"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	// The room between the edges of an email, and between those of its parts.
	fullWidth = 600
	partWidth = fullWidth - 2*36
	// gutter is the room between two columns.
	gutter = 24
	// edge is the room at the top and the bottom of parts with one background.
	edge = 32
)

// Newsletter is a campaign, filled in for one person.
type Newsletter struct {
	Subject        string
	PreviewText    string
	Blocks         []Shown
	UnsubscribeURL string
	Store          string
	PostalAddress  string
	// Designs is for the designer, which has to know which part is which.
	Designs bool

	envelope
}

// Bands are the blocks, together with those next to them that have the same
// background. Mail apps could otherwise leave a thin line in between.
func (n Newsletter) Bands() [][]Shown {
	bands := [][]Shown{}
	for i, block := range n.Blocks {
		if i > 0 && alike(n.Blocks[i-1], block) {
			bands[len(bands)-1] = append(bands[len(bands)-1], block)
		} else {
			bands = append(bands, []Shown{block})
		}
	}

	return bands
}

// Shown is a block with everything that the email needs of it.
type Shown struct {
	models.Block

	HTML     template.HTML
	URL      string
	ImageURL string
	Code     string
	Rows     [][]Tile
	Columns  []Column
	// Todo is what the designer shows in place of a part that isn't finished.
	Todo string
	// Top and Bottom are the room around it, in pixels, and Width what it has.
	Top    int
	Bottom int
	Width  int
}

// Column has blocks below each other.
type Column struct {
	Percent int
	Blocks  []Shown
}

// Bleeds is true for an image from edge to edge.
func (s Shown) Bleeds() bool { return s.Kind == models.BlockImage && s.Size == models.SizeBleed }

// ImageWidth is how wide an image is, in pixels.
func (s Shown) ImageWidth() int {
	switch {
	case s.Bleeds():
		return fullWidth
	case s.Size == models.SizeSmall:
		return s.Width / 3
	case s.Size == models.SizeMedium:
		return s.Width * 2 / 3
	}

	return s.Width
}

// Share is how wide each product in a row is, in percent, with 3 in between.
func (s Shown) Share() int {
	per := max(1, s.PerRow)

	return (100 - 3*(per-1)) / per
}

// TileWidth is that in pixels.
func (s Shown) TileWidth() int {
	per := max(1, s.PerRow)

	return (s.Width - (per-1)*16) / per
}

// Blanks fill up a last row, so that its products are as wide as the others.
func (s Shown) Blanks(row []Tile) []struct{} { return make([]struct{}, max(1, s.PerRow)-len(row)) }

func (n Newsletter) Build() mail.Message {
	return n.address(mail.Message{Subject: n.Subject, View: "mails.marketing-campaign", Data: n})
}

// reader is who a campaign is filled in for, and where its links lead them.
type reader struct {
	firstName string
	email     string
	follow    func(address string) string
	product   func(models.Product) string
	// designs is true for staff who are still working on it.
	designs bool
}

// layOut fills in a campaign. It leaves out blocks that aren't finished, unless
// it's for the designer, and products that aren't for sale anymore.
func layOut(ctx context.Context, campaign models.MarketingCampaign, to reader) (Newsletter, error) {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return Newsletter{}, err
	}

	around, err := envelopeOf(ctx, settings)
	if err != nil {
		return Newsletter{}, err
	}

	blocks, err := layOutAll(ctx, campaign.Blocks.V, to, partWidth)
	space(blocks, edge)

	return Newsletter{
		Subject: Greet(campaign.Subject, to.firstName), PreviewText: Greet(campaign.PreviewText, to.firstName), Blocks: blocks,
		Store: store.From(ctx).Name, PostalAddress: settings.PostalAddress, Designs: to.designs, envelope: around,
	}, err
}

func layOutAll(ctx context.Context, blocks []models.Block, to reader, width int) ([]Shown, error) {
	all := []Shown{}

	for _, block := range blocks {
		shown, err := layOutBlock(ctx, block, to, width)
		if err != nil {
			return nil, err
		}
		if shown.Todo == "" || to.designs {
			all = append(all, shown)
		}
	}

	return all, nil
}

func layOutBlock(ctx context.Context, block models.Block, to reader, width int) (Shown, error) {
	shown := Shown{Block: block, Width: width}
	shown.Text = Greet(block.Text, to.firstName)
	if block.URL != "" {
		shown.URL = to.follow(block.URL)
	}

	var err error

	switch block.Kind {
	case models.BlockHeading:
		if strings.TrimSpace(shown.Text) == "" {
			shown.Todo = "Write a heading"
		}
	case models.BlockText:
		if !hasWords(block) {
			shown.Todo = "Write something"
		}
		text := Greet(block.HTML, html.EscapeString(to.firstName))
		shown.HTML = template.HTML(styled(onAnchors(text, func(address string) string { //nolint:gosec // prepare cleaned it.
			if !isWebAddress(address) {
				return address
			}

			return to.follow(address)
		})))
	case models.BlockImage:
		if block.ImageURL == "" {
			shown.Todo = "Add an image"
		}
		shown.ImageURL, err = imageFor(ctx, block.ImageURL, 2*shown.ImageWidth())
	case models.BlockButton:
		if strings.TrimSpace(shown.Text) == "" {
			shown.Text, shown.Todo = "Button", "Write what the button says"
		}
	case models.BlockProduct:
		shown.Rows, shown.Todo, err = productsFor(ctx, block, to, shown.TileWidth())
	case models.BlockDiscount:
		if block.Code == "" {
			shown.Todo = "Choose a discount code"

			break
		}
		if shown.Code, err = working(ctx, block.Code); shown.Code == "" {
			shown.Todo = "The code " + block.Code + " doesn't work right now"
		}
	case models.BlockColumns:
		shown.Columns, err = columnsFor(ctx, block, to, width)
		if !slices.ContainsFunc(shown.Columns, func(column Column) bool { return len(column.Blocks) > 0 }) {
			shown.Todo = "Put something in here"
		}
	}

	return shown, err
}

func columnsFor(ctx context.Context, block models.Block, to reader, width int) ([]Column, error) {
	percents := map[string][]int{"left": {60, 40}, "right": {40, 60}}[block.Wide]
	if percents == nil {
		percents = []int{50, 50}
	}

	columns := []Column{}
	for i, nested := range block.Columns {
		blocks, err := layOutAll(ctx, nested, to, width*percents[i]/100-gutter/2)
		if err != nil {
			return nil, err
		}

		space(blocks, 0)
		columns = append(columns, Column{Percent: percents[i], Blocks: blocks})
	}

	return columns, nil
}

// productsFor returns rows of products, or says why there are none.
func productsFor(ctx context.Context, block models.Block, to reader, width int) (rows [][]Tile, todo string, err error) {
	ids, todo := block.Products(), "These products aren't for sale anymore"
	count := block.Count
	if count == 0 {
		count = 3
	}

	switch block.Source {
	case models.ProductsNewest:
		ids, err = newest(ctx, count)
		todo = "Your newest products show up here, once you have some for sale"
	case models.ProductsPopular:
		ids, err = popular(ctx, to.email, count)
		todo = "Your best sellers show up here, once you have products for sale"
	default:
		if len(ids) == 0 {
			todo = "Choose your products"
		}
	}
	if err != nil {
		return nil, "", err
	}

	tiles, err := tilesOf(ctx, ids, 2*width, to.product)
	if err != nil || len(tiles) == 0 {
		return nil, todo, err
	}

	return slices.Collect(slices.Chunk(tiles, max(1, block.PerRow))), "", nil
}

// imageFor is the address of an image that staff uploaded, in a size and a kind
// that mail apps can show. A GIF keeps moving.
func imageFor(ctx context.Context, address string, width int) (string, error) {
	if address == "" {
		return "", nil
	}

	full := store.From(ctx).Absolute(address)
	if strings.EqualFold(path.Ext(address), ".gif") {
		return full, nil
	}

	stored, err := images.Find(ctx, address)
	if err != nil || stored == nil || len(stored.Widths.V) == 0 {
		return full, err
	}

	return images.ForMail(ctx, models.ProductMedium{StoredImage: stored}, width), nil
}

// space puts room between blocks: more before something new than between things
// that belong together. Blocks with one background have more at its edges.
func space(blocks []Shown, edge int) {
	for i := range blocks {
		block := &blocks[i]
		if block.Bleeds() && block.Todo == "" {
			continue
		}

		if i == 0 || !alike(blocks[i-1], *block) {
			block.Top = edge
		} else {
			block.Top = between(blocks[i-1].Kind, block.Kind)
		}
		if i == len(blocks)-1 || !alike(*block, blocks[i+1]) {
			block.Bottom = edge
		}
	}
}

// alike says whether blocks share a background. An image from edge to edge has
// none.
func alike(a, b Shown) bool {
	return a.Tone == b.Tone && a.Color == b.Color && !a.Bleeds() && !b.Bleeds()
}

func between(above, below string) int {
	switch {
	case above == models.BlockSpace || below == models.BlockSpace:
		return 0
	case above == models.BlockDivider || below == models.BlockDivider:
		return 28
	case above == models.BlockHeading:
		return 10
	case below == models.BlockHeading:
		return 32
	case above == models.BlockText && below == models.BlockText:
		return 12
	}

	return 20
}
