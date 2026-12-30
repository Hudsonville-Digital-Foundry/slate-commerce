package mcp

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	// longest is about as much text as an assistant takes in one answer.
	longest = 90_000

	// Lists show the start of a long text. The record itself has all of it.
	shortened   = 240
	muchShorter = 80
)

// render turns what the admin answered into what an assistant reads.
func (t *Tool) render(found answer) (string, error) {
	if t.method != http.MethodGet && len(found.body) == 0 || found.status >= 300 {
		return done(found)
	}

	value, err := decode(found.body)
	if err != nil {
		return "", err
	}
	if page := asObject(value); page["component"] != nil && page["props"] != nil {
		props, err := found.props()
		if err != nil {
			return "", err
		}
		if len(t.Pick) > 0 {
			maps.DeleteFunc(props, func(name string, _ any) bool { return !slices.Contains(t.Pick, name) })
		}
		value = props
	}

	value = tidy(value)
	for _, limit := range []int{0, shortened, muchShorter} {
		if limit > 0 {
			value = shorten(value, limit)
		}

		text, err := encode(value)
		if err != nil {
			return "", err
		}
		if len(text) <= longest {
			return text, nil
		}
	}

	return "", mistaken("That's more than fits in one answer. Ask for less, such as with a search, a filter, or a shorter period.")
}

// done is the answer to a change. The page that the admin would show next has the ID
// of what is new.
func done(found answer) (string, error) {
	said := map[string]any{"message": found.message}
	if found.message == "" {
		said["message"] = "Done."
	}
	if found.to != "" {
		said["page"] = found.to
		if id, err := strconv.ParseInt(path.Base(found.to), 10, 64); err == nil {
			said["id"] = id
		}
	}

	return encode(said)
}

// encode leaves the < and & of descriptions readable, because no browser gets this.
func encode(value any) (string, error) {
	var text strings.Builder
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(value)

	return strings.TrimSpace(text.String()), err
}

// tidy leaves out what says nothing: empty fields, and the links between the pages
// of a list. It shortens long texts in lists.
func tidy(value any) any {
	switch value := value.(type) {
	case map[string]any:
		if data, ok := value["data"].([]any); ok && value["current_page"] != nil {
			list := map[string]any{"data": tidy(shorten(data, shortened))}
			for _, name := range []string{"current_page", "last_page", "total"} {
				if value[name] != nil {
					list[name] = value[name]
				}
			}

			return list
		}

		kept := map[string]any{}
		for name, field := range value {
			if field = tidy(field); !empty(field) {
				kept[name] = field
			}
		}

		return kept
	case []any:
		kept := make([]any, len(value))
		for i, item := range value {
			kept[i] = tidy(item)
		}

		return kept
	}

	return value
}

func empty(value any) bool {
	switch value := value.(type) {
	case nil:
		return true
	case string:
		return value == ""
	case map[string]any:
		return len(value) == 0
	case []any:
		return len(value) == 0
	}

	return false
}

func shorten(value any, limit int) any {
	switch value := value.(type) {
	case map[string]any:
		short := make(map[string]any, len(value))
		for name, field := range value {
			short[name] = shorten(field, limit)
		}

		return short
	case []any:
		short := make([]any, len(value))
		for i, item := range value {
			short[i] = shorten(item, limit)
		}

		return short
	case string:
		// An address is no use when part of it is gone...
		if utf8.RuneCountInString(value) > limit && !strings.HasPrefix(value, "http") && !strings.HasPrefix(value, "/") {
			letters := []rune(value)

			return fmt.Sprintf("%s… (%d more characters)", string(letters[:limit]), len(letters)-limit)
		}
	}

	return value
}
