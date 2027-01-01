package googlefeed

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type rss struct {
	XMLName xml.Name `xml:"rss"`
	Version string   `xml:"version,attr"`
	Google  string   `xml:"xmlns:g,attr"`
	Title   string   `xml:"channel>title"`
	Link    string   `xml:"channel>link"`
	About   string   `xml:"channel>description"`
	Entries []entry  `xml:"channel>item"`
}

type entry struct{ Fields []field }

type field struct {
	XMLName xml.Name
	Value   string `xml:",chardata"`
}

// add leaves out what is empty.
func (e *entry) add(name, value string) {
	if value != "" {
		e.Fields = append(e.Fields, field{xml.Name{Local: name}, value})
	}
}

// common is what Google's format has for everybody who reads it.
func common(i item) *entry {
	e := &entry{}
	e.add("g:id", i.ID)
	e.add("g:title", i.Title)
	e.add("g:description", i.Description)
	e.add("g:link", i.Link)
	e.add("g:image_link", i.Picture)
	e.add("g:price", i.Price)
	e.add("g:sale_price", i.SalePrice)
	e.add("g:brand", i.Brand)
	e.add("g:gtin", i.GTIN)
	e.add("g:item_group_id", i.Group)
	e.add("g:condition", i.Condition)
	e.add("g:product_type", i.Type)

	if i.WeightGrams > 0 {
		e.add("g:shipping_weight", strconv.FormatInt(i.WeightGrams, 10)+" g")
	}

	// Pinterest takes no more than 30 characters...
	e.add("g:color", cut(i.option("Color", "Colour"), 30))
	e.add("g:size", cut(i.option("Size"), 30))
	e.add("g:material", cut(i.option("Material"), 30))

	return e
}

func google(s *store.Store, _ module.Settings, items []item) (file, error) {
	return writeXML(s, items, func(i item) *entry {
		e := common(i)
		e.add("g:availability", stockIn(i, "in_stock", "out_of_stock"))

		for _, picture := range i.Pictures {
			e.add("g:additional_image_link", picture)
		}

		if i.GTIN == "" {
			e.add("g:identifier_exists", "no")
		}

		return e
	})
}

// meta is for Facebook and Instagram. Meta reads Google's format, but spells the
// stock in its own way, and has no prefix for more pictures.
func meta(s *store.Store, _ module.Settings, items []item) (file, error) {
	return writeXML(s, items, func(i item) *entry {
		e := common(i)
		e.add("g:availability", stockIn(i, "in stock", "out of stock"))
		e.add("additional_image_link", together(i.Pictures, 2000))

		return e
	})
}

func pinterest(s *store.Store, _ module.Settings, items []item) (file, error) {
	return writeXML(s, items, func(i item) *entry {
		e := common(i)
		e.add("g:availability", stockIn(i, "in stock", "out of stock"))
		e.add("g:additional_image_link", together(i.Pictures, 20_000))

		return e
	})
}

func stockIn(i item, yes, no string) string {
	if i.InStock {
		return yes
	}

	return no
}

// together lists addresses with commas, up to a number of characters.
func together(addresses []string, limit int) string {
	list := ""

	for _, address := range addresses {
		address = strings.ReplaceAll(address, ",", "%2C")
		if len(list)+1+len(address) > limit {
			break
		}
		if list != "" {
			list += ","
		}
		list += address
	}

	return list
}

func writeXML(s *store.Store, items []item, describe func(i item) *entry) (file, error) {
	feed := rss{Version: "2.0", Google: "http://base.google.com/ns/1.0", Title: s.Name, Link: s.SiteURL, About: s.Name}
	for _, i := range items {
		feed.Entries = append(feed.Entries, *describe(i))
	}

	body, err := xml.MarshalIndent(feed, "", "  ")

	return file{"application/xml; charset=utf-8", append([]byte(xml.Header), body...)}, err
}

// offer is a line of the feed that OpenAI describes at
// developers.openai.com/commerce/specs/file-upload/products.
type offer struct {
	ID              string            `json:"item_id"`
	Group           string            `json:"group_id,omitempty"`
	Varies          bool              `json:"listing_has_variations,omitempty"`
	Options         map[string]string `json:"variant_dict,omitempty"`
	Title           string            `json:"title"`
	Description     string            `json:"description"`
	URL             string            `json:"url"`
	Brand           string            `json:"brand,omitempty"`
	GTIN            string            `json:"gtin,omitempty"`
	Condition       string            `json:"condition"`
	Category        string            `json:"product_category,omitempty"`
	Color           string            `json:"color,omitempty"`
	Size            string            `json:"size,omitempty"`
	Material        string            `json:"material,omitempty"`
	Image           string            `json:"image_url"`
	MoreImages      []string          `json:"additional_image_urls,omitempty"`
	Price           string            `json:"price"`
	SalePrice       string            `json:"sale_price,omitempty"`
	Availability    string            `json:"availability"`
	SellerName      string            `json:"seller_name"`
	SellerURL       string            `json:"seller_url"`
	TargetCountries []string          `json:"target_countries"`
	StoreCountry    string            `json:"store_country"`
}

func chatGPT(s *store.Store, settings module.Settings, items []item) (file, error) {
	var body bytes.Buffer
	packed := gzip.NewWriter(&body)
	lines := json.NewEncoder(packed)
	lines.SetEscapeHTML(false)

	sellsTo := countries(settings)

	for _, i := range items {
		o := offer{
			ID: i.ID, Varies: i.Group != "", Title: i.Title, Description: i.Description, URL: i.Link,
			Brand: i.Brand, GTIN: i.GTIN, Condition: i.Condition, Category: i.Type,
			Color: i.option("Color", "Colour"), Size: i.option("Size"), Material: i.option("Material"),
			Image: i.Picture, MoreImages: i.Pictures, Price: i.Price, SalePrice: i.SalePrice,
			Availability: stockIn(i, "in_stock", "out_of_stock"), SellerName: s.Name, SellerURL: s.SiteURL,
			TargetCountries: sellsTo, StoreCountry: sellsTo[0],
		}

		if o.Varies {
			// A group can't have the ID of a variant...
			o.Group, o.Options = "p"+i.Group, map[string]string{}
			for _, option := range i.Options {
				o.Options[option.Name] = option.Value
			}
		}

		if err := lines.Encode(o); err != nil {
			return file{}, err
		}
	}

	if err := packed.Close(); err != nil {
		return file{}, err
	}

	return file{"application/gzip", body.Bytes()}, nil
}
