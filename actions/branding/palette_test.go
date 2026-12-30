package branding_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/branding"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

func TestEmailsHaveTheColorsOfPages(t *testing.T) {
	contents, err := os.ReadFile("../../resources/js/lib/palettes.json")
	if err != nil {
		t.Fatal(err)
	}

	var cases []struct {
		Name string `json:"name"`
		Look struct {
			Page   string `json:"page_color"`
			Text   string `json:"text_color"`
			Button string `json:"button_color"`
			Header string `json:"header_color"`
		} `json:"look"`
		Palette branding.Palette `json:"palette"`
	}
	if err := json.Unmarshal(contents, &cases); err != nil {
		t.Fatal(err)
	}

	for _, c := range cases {
		if got := branding.PaletteOf(models.Branding{PageColor: c.Look.Page, TextColor: c.Look.Text, ButtonColor: c.Look.Button, HeaderColor: c.Look.Header}); got != c.Palette {
			t.Errorf("%s: got %+v, want %+v", c.Name, got, c.Palette)
		}
	}
}
