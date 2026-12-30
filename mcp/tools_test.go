package mcp

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hudsonville-digital-foundry/slate-commerce/mcp/describe"
)

// What people can do in the admin, their assistants can do too. A new address needs a
// tool, or a line in WithoutTool that says why not.
func TestEveryAddressOfTheAdminHasATool(t *testing.T) {
	covered := map[string]string{}
	for _, tool := range All() {
		if other, taken := covered[tool.Route]; taken {
			t.Errorf("%s and %s are for the same address", tool.Name, other)
		}
		covered[tool.Route] = tool.Name
	}

	for route := range inputs {
		reason, without := WithoutTool[route]
		if _, has := covered[route]; has == without {
			t.Errorf("%s needs a tool in mcp/, or a reason in WithoutTool not to have one, and not both", route)
		}
		if without && reason == "" {
			t.Errorf("WithoutTool doesn't say why %s has no tool", route)
		}
	}
	for route := range WithoutTool {
		if _, ok := inputs[route]; !ok {
			t.Errorf("WithoutTool has %s, which is gone", route)
		}
	}
}

func TestInputsAreUpToDate(t *testing.T) {
	fresh, err := describe.Encode("..")
	if err != nil {
		t.Fatal(err)
	}
	kept, err := os.ReadFile("inputs.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fresh, kept) {
		t.Fatal("the admin takes something else than mcp/inputs.json says. Run go generate ./mcp.")
	}
}

func TestToolsAreDescribedForAssistants(t *testing.T) {
	name := regexp.MustCompile(`^[a-z]+(_[a-z]+)+$`)

	for _, tool := range All() {
		if !name.MatchString(tool.Name) || len(tool.Name) > 64 {
			t.Errorf("%s isn't a name for a tool", tool.Name)
		}
		if tool.Title == "" || !strings.HasSuffix(tool.Text, ".") {
			t.Errorf("%s needs a title, and sentences that say what it does", tool.Name)
		}
		if tool.Adds && tool.Reads || !tool.Changes() && (tool.Adds || tool.Reaches) {
			t.Errorf("%s can't both look something up and change it", tool.Name)
		}

		text, err := json.Marshal(tool.describe(true))
		if err != nil {
			t.Fatal(err)
		}
		// Comments in the code say nil, and assistants know null...
		if regexp.MustCompile(`\b[Nn]il\b|TODO`).Match(text) {
			t.Errorf("%s tells assistants about code: %s", tool.Name, text)
		}
	}
}

func TestPromptsNameToolsThatExist(t *testing.T) {
	for _, prompt := range prompts {
		for _, name := range prompt.Tools {
			if byName[name] == nil {
				t.Errorf("%s needs %s, which isn't there", prompt.Name, name)
			}
		}
	}
}

func TestMerge(t *testing.T) {
	read := func(text string) any {
		value, err := decode([]byte(text))
		if err != nil {
			t.Fatal(err)
		}

		return value
	}

	current := read(`{"title": "Mug", "tags": ["blue"], "variants": [{"id": 1, "price": 900, "sku": "S"}, {"id": 2, "price": 1200, "sku": "L"}]}`)
	given := read(`{"tags": [], "variants": [{"id": 2, "price": 1300}, {"price": 500}]}`)

	got, _ := json.Marshal(merge(current, given))
	want := `{"tags":[],"title":"Mug","variants":[{"id":2,"price":1300,"sku":"L"},{"price":500}]}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}
