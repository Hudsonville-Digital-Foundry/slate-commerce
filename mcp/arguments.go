package mcp

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

// mistake is something about a call that the assistant can put right.
type mistake struct{ message string }

func (m *mistake) Error() string { return m.message }

func mistaken(format string, args ...any) error { return &mistake{fmt.Sprintf(format, args...)} }

// check reads the arguments of a call against what a tool takes, and says what is
// wrong with them in words.
func check(input Schema, arguments map[string]any) error {
	var problems []string
	inspect(input, arguments, "", &problems)

	if len(problems) > 0 {
		return mistaken("%s", strings.Join(problems[:min(len(problems), 10)], "\n"))
	}

	return nil
}

func inspect(s Schema, value any, path string, problems *[]string) {
	complain := func(format string, args ...any) {
		*problems = append(*problems, strings.TrimSpace(path+" "+fmt.Sprintf(format, args...)))
	}

	kinds := kindsOf(s)
	if len(kinds) == 0 {
		return
	}
	if value == nil {
		if !slices.Contains(kinds, "null") {
			complain("can't be null.")
		}

		return
	}

	switch kinds[0] {
	case "object":
		object, ok := value.(map[string]any)
		if !ok {
			complain("has to be an object.")

			return
		}

		properties, listed := s["properties"].(map[string]any)
		for _, name := range slices.Sorted(maps.Keys(object)) {
			within := strings.TrimPrefix(path+"."+name, ".")

			switch field, known := properties[name].(map[string]any); {
			case known:
				inspect(field, object[name], within, problems)
			case listed:
				*problems = append(*problems, fmt.Sprintf("%s isn't something this takes. It takes %s.", within, strings.Join(slices.Sorted(maps.Keys(properties)), ", ")))
			default:
				if other, ok := s["additionalProperties"].(map[string]any); ok && object[name] != nil {
					inspect(other, object[name], within, problems)
				}
			}
		}
		for _, name := range namesOf(s["required"]) {
			if _, ok := object[name]; !ok {
				*problems = append(*problems, strings.TrimPrefix(path+"."+name, ".")+" is missing.")
			}
		}
	case "array":
		list, ok := value.([]any)
		if !ok {
			complain("has to be a list.")

			return
		}
		items, _ := s["items"].(map[string]any)
		for i, item := range list {
			inspect(items, item, fmt.Sprintf("%s[%d]", path, i), problems)
		}
	case "integer":
		if number, ok := value.(float64); !ok || number != math.Trunc(number) {
			complain("has to be a whole number.")
		}
	case "number":
		if _, ok := value.(float64); !ok {
			complain("has to be a number.")
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			complain("has to be true or false.")
		}
	case "string":
		text, ok := value.(string)
		if !ok {
			complain("has to be text.")

			return
		}
		if choices := namesOf(s["enum"]); len(choices) > 0 && !slices.Contains(choices, text) {
			complain("has to be one of %s.", strings.Join(choices, ", "))
		}
	}
}

func kindsOf(s Schema) []string {
	if kind, ok := s["type"].(string); ok {
		return []string{kind}
	}

	return namesOf(s["type"])
}

func namesOf(list any) []string {
	if names, ok := list.([]string); ok {
		return names
	}

	items, _ := list.([]any)
	names := make([]string, 0, len(items))
	for _, item := range items {
		if name, ok := item.(string); ok {
			names = append(names, name)
		}
	}

	return names
}

// fit takes what a form can hold from a record as a page shows it. It reports false
// when the two have a different shape.
func fit(s Schema, value any) (any, bool) {
	kinds := kindsOf(s)
	if len(kinds) == 0 || value == nil {
		return value, true
	}

	switch kinds[0] {
	case "object":
		object, ok := value.(map[string]any)
		if !ok {
			return nil, false
		}

		properties, listed := s["properties"].(map[string]any)
		if !listed {
			return object, true
		}

		kept := map[string]any{}
		for name, field := range properties {
			if current, there := object[name]; there {
				if kept[name], ok = fit(field.(map[string]any), current); !ok {
					return nil, false
				}
			}
		}

		return kept, true
	case "array":
		list, ok := value.([]any)
		if !ok {
			return nil, false
		}
		items, _ := s["items"].(map[string]any)
		kept := make([]any, len(list))
		for i, item := range list {
			if kept[i], ok = fit(items, item); !ok {
				return nil, false
			}
		}

		return kept, true
	case "integer", "number":
		_, ok := value.(float64)

		return value, ok
	case "boolean":
		_, ok := value.(bool)

		return value, ok
	case "string":
		_, ok := value.(string)

		return value, ok
	}

	return value, true
}

// merge lays what an assistant sent over the record as it is. A list replaces the
// one that was there, but an item with an ID keeps what the call says nothing about.
func merge(current, given any) any {
	switch given := given.(type) {
	case map[string]any:
		object, ok := current.(map[string]any)
		if !ok {
			return given
		}

		merged := maps.Clone(object)
		for name, value := range given {
			merged[name] = merge(object[name], value)
		}

		return merged
	case []any:
		list, _ := current.([]any)
		merged := make([]any, len(given))
		for i, item := range given {
			merged[i] = merge(sameItem(list, item), item)
		}

		return merged
	}

	return given
}

func sameItem(list []any, item any) any {
	object, _ := item.(map[string]any)
	for _, by := range []string{"id", "key"} {
		wanted := object[by]
		if wanted == nil || wanted == float64(0) || wanted == "" {
			continue
		}
		for _, other := range list {
			if found, ok := other.(map[string]any); ok && found[by] == wanted {
				return found
			}
		}
	}

	return nil
}

// fill sets the fields that are missing at a path such as "variants[].taxable".
func fill(body map[string]any, path string, value any) {
	name, rest, nested := strings.Cut(path, ".")
	if !nested {
		if _, there := body[name]; !there {
			body[name] = value
		}

		return
	}

	list, _ := body[strings.TrimSuffix(name, "[]")].([]any)
	for _, item := range list {
		if object, ok := item.(map[string]any); ok {
			fill(object, rest, value)
		}
	}
}

// lacks finds the fields that a body needs and doesn't have, at a path such as
// "items[].price".
func lacks(body map[string]any, path string) bool {
	name, rest, nested := strings.Cut(path, ".")
	if !nested {
		_, there := body[name]

		return !there
	}

	list, _ := body[strings.TrimSuffix(name, "[]")].([]any)

	return slices.ContainsFunc(list, func(item any) bool {
		object, ok := item.(map[string]any)

		return ok && lacks(object, rest)
	})
}

func decode(contents []byte) (any, error) {
	var value any

	return value, json.Unmarshal(contents, &value)
}
