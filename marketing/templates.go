package marketing

import (
	"context"
	"html"
	"regexp"
	"slices"
	"strconv"
	"sync"

	"go.laravel.com/db"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Template is an email to start a campaign from. What staff still have to fill
// in is between square brackets, and a campaign can't go out with it.
type Template struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`

	subject string
	preview string
	blocks  []models.Block
}

// Campaign is a new draft that looks like the template.
func (t Template) Campaign() models.MarketingCampaign {
	blocks := slices.Clone(t.blocks)
	number := 0
	named := func(block *models.Block) {
		number++
		block.ID = "t" + strconv.Itoa(number)
	}

	for i := range blocks {
		named(&blocks[i])
		for _, column := range blocks[i].Columns {
			for at := range column {
				named(&column[at])
			}
		}
	}

	return models.MarketingCampaign{Name: t.Name, Subject: t.subject, PreviewText: t.preview, Blocks: db.JSON[[]models.Block]{V: blocks}}
}

// Templates are the emails that come with Slate, for the store that ctx is
// about. They show its own products.
func Templates(ctx context.Context) ([]Template, error) {
	ids, err := newest(ctx, 1)
	if err != nil {
		return nil, err
	}

	products, err := productsByID(ctx, ids)
	if err != nil {
		return nil, err
	}

	settings, err := LoadSettings(ctx)
	if err != nil {
		return nil, err
	}

	shop := store.From(ctx).SiteURL
	title, picture := "[Name of the product]", models.Block{Kind: models.BlockImage, URL: shop}

	for _, product := range products {
		title = product.Title
		picture.Text, picture.URL = product.Title, productURL(ctx, settings, product)
		if pictures := images.Of(product); len(pictures) > 0 && pictures[0].StoredImage != nil {
			picture.ImageURL = images.URL(*pictures[0].StoredImage)
		}
	}

	return builtIn(shop, title, picture), nil
}

// builtIn fills in the address of the shop, and a product with its picture.
func builtIn(shop, title string, picture models.Block) []Template {
	const middle, soft, bold = "center", models.ToneSoft, models.ToneButton

	return []Template{
		{
			ID: "new", Name: "New in the shop", Description: "Show off what just came in. Slate picks your newest products.",
			subject: "New in the shop", preview: "Come see what just came in.",
			blocks: []models.Block{
				{Kind: models.BlockHeading, Text: "Look what just came in", Size: models.SizeLarge, Align: middle, Tone: soft},
				{Kind: models.BlockText, HTML: "<p>Hi {first_name|there}, the new things are out of their boxes and in the shop. Here's what we'd look at first.</p>", Align: middle, Tone: soft},
				{Kind: models.BlockProduct, Source: models.ProductsNewest, Count: 4, PerRow: 2, Align: middle},
				{Kind: models.BlockButton, Text: "See everything", URL: shop, Align: middle},
			},
		},
		{
			ID: "sale", Name: "Sale", Description: "A big headline, your discount code, and what sells best.",
			subject: "The sale is on", preview: "There's a code for you inside.",
			blocks: []models.Block{
				{Kind: models.BlockHeading, Text: "The sale is on", Size: models.SizeLarge, Align: middle, Tone: bold},
				{Kind: models.BlockText, HTML: "<p>Hi {first_name|there}, good news for your wallet. Pick what you like, and use this code when you check out.</p>", Align: middle, Tone: bold},
				{Kind: models.BlockDiscount, Text: "Your code", Align: middle, Tone: bold},
				{Kind: models.BlockButton, Text: "Shop the sale", URL: shop, Align: middle, Tone: bold},
				{Kind: models.BlockHeading, Text: "Not sure where to start?", Align: middle},
				{Kind: models.BlockText, HTML: "<p>These are what other people keep coming back for.</p>", Align: middle},
				{Kind: models.BlockProduct, Source: models.ProductsPopular, Count: 3, PerRow: 3, Align: middle},
			},
		},
		{
			ID: "spotlight", Name: "One product", Description: "All eyes on one thing, with room to say why you like it.",
			subject: "You should see this", preview: "It's one of our favorites right now.",
			blocks: []models.Block{
				picture,
				{Kind: models.BlockHeading, Text: title, Size: models.SizeLarge, Align: middle},
				{Kind: models.BlockText, HTML: "<p>[Say what makes it special, the way you'd tell someone who picks it up in the shop.]</p>", Align: middle},
				{Kind: models.BlockButton, Text: "Take a look", URL: picture.URL, Align: middle},
			},
		},
		{
			ID: "newsletter", Name: "Newsletter", Description: "A few stories with pictures, and something new at the end.",
			subject: "News from the shop", preview: "Here's what we've been up to.",
			blocks: []models.Block{
				{Kind: models.BlockHeading, Text: "Here's what we've been up to", Size: models.SizeLarge},
				{Kind: models.BlockText, HTML: "<p>Hi {first_name|there},</p><p>[Say hello, and tell them what's in this email. Two or three sentences are plenty.]</p>"},
				{Kind: models.BlockDivider},
				{Kind: models.BlockColumns, Columns: [][]models.Block{
					{{Kind: models.BlockImage}},
					{
						{Kind: models.BlockHeading, Text: "[Your first story]", Size: models.SizeSmall},
						{Kind: models.BlockText, HTML: "<p>[What happened, and why should they care?]</p>"},
					},
				}},
				{Kind: models.BlockSpace, Size: models.SizeSmall},
				{Kind: models.BlockColumns, Columns: [][]models.Block{
					{
						{Kind: models.BlockHeading, Text: "[Your second story]", Size: models.SizeSmall},
						{Kind: models.BlockText, HTML: "<p>[Something from behind the counter works well here.]</p>"},
					},
					{{Kind: models.BlockImage}},
				}},
				{Kind: models.BlockHeading, Text: "New on the shelves", Align: middle, Tone: soft},
				{Kind: models.BlockProduct, Source: models.ProductsNewest, Count: 3, PerRow: 3, Align: middle, Tone: soft},
				{Kind: models.BlockButton, Text: "Visit the shop", URL: shop, Align: middle, Tone: soft},
			},
		},
		{
			ID: "event", Name: "Event", Description: "Tell people when and where, and ask them to come.",
			subject: "You're invited", preview: "Here's when and where.",
			blocks: []models.Block{
				{Kind: models.BlockImage, Size: models.SizeBleed},
				{Kind: models.BlockHeading, Text: "[Name of your event]", Size: models.SizeLarge, Align: middle},
				{Kind: models.BlockText, HTML: "<p>Hi {first_name|there}, we'd love to see you there. [Say what you'll be doing, and who it's for.]</p>", Align: middle},
				{Kind: models.BlockColumns, Tone: soft, Columns: [][]models.Block{
					{
						{Kind: models.BlockHeading, Text: "When", Size: models.SizeSmall, Align: middle},
						{Kind: models.BlockText, HTML: "<p>[Friday, 6 PM to 9 PM]</p>", Align: middle},
					},
					{
						{Kind: models.BlockHeading, Text: "Where", Size: models.SizeSmall, Align: middle},
						{Kind: models.BlockText, HTML: "<p>[Your address]</p>", Align: middle},
					},
				}},
				{Kind: models.BlockButton, Text: "I want to come", URL: shop, Align: middle},
			},
		},
		{
			ID: "thanks", Name: "Thank you", Description: "Give people a little something for shopping with you.",
			subject: "A little thank you", preview: "This one's on us.",
			blocks: []models.Block{
				{Kind: models.BlockHeading, Text: "Thanks for sticking with us", Size: models.SizeLarge, Align: middle},
				{Kind: models.BlockText, HTML: "<p>Hi {first_name|there}, a shop like ours only works because people like you keep showing up. So here's something for next time.</p>", Align: middle},
				{Kind: models.BlockDiscount, Text: "Just for you", Align: middle},
				{Kind: models.BlockButton, Text: "Pick something nice", URL: shop, Align: middle},
			},
		},
		{
			ID: "hours", Name: "Hours and news", Description: "For holidays, a day off, or a new address.",
			subject: "Our hours are changing", preview: "Check this before you head over.",
			blocks: []models.Block{
				{Kind: models.BlockHeading, Text: "Our hours are changing"},
				{Kind: models.BlockText, HTML: "<p>Hi {first_name|there}, before you head over, here's when we're open:</p>"},
				{Kind: models.BlockText, Tone: soft, HTML: "<ul><li><strong>[Thursday]</strong>: [10 AM to 4 PM]</li><li><strong>[Friday]</strong>: [closed]</li></ul>"},
				{Kind: models.BlockText, HTML: "<p>You can still order online any time you like. We'll pack it as soon as we're back.</p>"},
				{Kind: models.BlockButton, Text: "Shop online", URL: shop},
			},
		},
		{
			ID: "letter", Name: "A letter", Description: "Just your words, like an email you'd write to a friend.",
			subject: "A note from the shop", preview: "",
			blocks: []models.Block{
				{Kind: models.BlockText, HTML: "<p>Hi {first_name|there},</p><p>[Write like you'd talk to someone at the counter. Plain emails like this one often get the most replies.]</p><p>Thanks for reading,</p><p>[Your name]</p>"},
			},
		},
	}
}

var bracketed = regexp.MustCompile(`\[[^\[\]<>]+\]`)

// prompts is everything between brackets in the templates.
var prompts = sync.OnceValue(func() map[string]bool {
	found := map[string]bool{"[Name of the product]": true}
	for _, template := range builtIn("", "", models.Block{}) {
		for block := range every(template.blocks) {
			for _, prompt := range bracketed.FindAllString(block.Text+block.HTML, -1) {
				found[prompt] = true
			}
		}
	}

	return found
})

// leftover returns something that a template left for staff to fill in, if it is
// still there. Brackets of their own are fine.
func leftover(text string) string {
	for _, found := range bracketed.FindAllString(html.UnescapeString(text), -1) {
		if prompts()[found] {
			return found
		}
	}

	return ""
}
