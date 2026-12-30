package branding

import (
	"fmt"
	"math"
	"strconv"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Palette has the colors of an email. resources/js/lib/branding.ts makes the
// same ones for pages, and palettes.json next to it keeps the two alike.
type Palette struct {
	Dark       bool   `json:"dark"`
	Page       string `json:"page"`
	Around     string `json:"around"`
	Text       string `json:"text"`
	Muted      string `json:"muted"`
	Border     string `json:"border"`
	Button     string `json:"button"`
	ButtonText string `json:"button_text"`
	Link       string `json:"link"`
	Header     string `json:"header"`
	HeaderText string `json:"header_text"`

	fixed bool
}

// Class is for what gets other colors in a mail app that is set to dark. A
// part that keeps its own background keeps the colors on it too.
func (p Palette) Class(name string) string {
	if p.fixed {
		return ""
	}

	return name
}

const (
	black = "#000000"
	white = "#ffffff"
)

func or(color, standard string) string {
	if color == "" {
		return standard
	}

	return color
}

// PaletteOf makes every color out of the few that staff choose. All of them can
// be read.
func PaletteOf(b models.Branding) Palette {
	page, button := or(b.PageColor, white), or(b.ButtonColor, "#34474f")
	header := or(b.HeaderColor, page)
	dark := opposite(page) == white

	wanted := b.TextColor
	if wanted == "" && dark {
		wanted = "#f0f3f1"
	}
	wanted = or(wanted, "#1f292e")

	canvas, around, accent := mix(page, wanted, 0.03), mix(page, wanted, 0.06), mix(page, button, 0.1)
	areas := []string{page, canvas, around, accent}
	text := readable(wanted, areas)

	return Palette{
		Dark: dark, Page: page, Around: around, Text: text, Muted: readable(mix(text, page, 0.3), areas), Border: mix(page, text, 0.18),
		Button: button, ButtonText: textOn(button, page, text), Link: readable(button, areas), Header: header, HeaderText: textOn(header, text, page),
	}
}

// On is the palette for a part with a background of its own. Its button stands
// out from that, also when the background is the color of the button.
func (p Palette) On(area string) Palette {
	if area == p.Page {
		return p
	}

	text := textOn(area, p.Text, p.Page)
	on := Palette{
		Dark: opposite(area) == white, Page: area, Around: area, Header: area, HeaderText: text,
		Text: text, Muted: readable(mix(text, area, 0.3), []string{area}), Border: mix(area, text, 0.18),
		Button: p.Button, ButtonText: p.ButtonText, Link: readable(p.Button, []string{area}),
	}
	if contrast(p.Button, area) < 1.5 {
		on.Button, on.ButtonText, on.Link = text, textOn(text, area), text
	}

	return on
}

func parse(color string) (parts [3]float64) {
	for i := range parts {
		n, _ := strconv.ParseUint(color[1+2*i:3+2*i], 16, 8)
		parts[i] = float64(n)
	}

	return parts
}

// mix is the first color, with a share of the second one in it.
func mix(a, b string, share float64) string {
	parts, other := parse(a), parse(b)
	for i := range parts {
		parts[i] = math.Round(parts[i] + (other[i]-parts[i])*share)
	}

	return fmt.Sprintf("#%02x%02x%02x", int(parts[0]), int(parts[1]), int(parts[2]))
}

func brightness(color string) float64 {
	parts := parse(color)
	for i, part := range parts {
		if part /= 255; part <= 0.04045 {
			parts[i] = part / 12.92
		} else {
			parts[i] = math.Pow((part+0.055)/1.055, 2.4)
		}
	}

	return 0.2126*parts[0] + 0.7152*parts[1] + 0.0722*parts[2]
}

func contrast(a, b string) float64 {
	x, y := brightness(a), brightness(b)

	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func opposite(color string) string {
	if contrast(color, black) > contrast(color, white) {
		return black
	}

	return white
}

// readable is the color itself if it stands out enough from all of these, or
// else the closest one that does.
func readable(color string, behind []string) string {
	end := opposite(behind[0])

	for step := range 20 {
		candidate, stands := mix(color, end, float64(step)*0.05), true
		for _, area := range behind {
			stands = stands && contrast(candidate, area) >= 4.5
		}
		if stands {
			return candidate
		}
	}

	return end
}

func textOn(area string, own ...string) string {
	for _, color := range own {
		if contrast(color, area) >= 4.5 {
			return color
		}
	}

	return opposite(area)
}
