package mcp

import (
	"slices"
	"strings"
)

// Prompt is a request that people can pick from a list in their app.
type Prompt struct {
	Name, Title, Text string
	// Asks is the one thing to fill in, or empty, and About says what it is.
	Asks, About string
	// Words is what the assistant is asked. {} is what was filled in.
	Words string
	// Tools are the ones that it can't do without.
	Tools []string
}

var prompts = []Prompt{
	{
		Name: "morning_check", Title: "Start the day", Text: "What needs doing in the shop today.",
		Words: "Look at the store's Home page and its orders that still have to go out. Tell me what needs my attention today, the most urgent first, in a short list. Don't change anything.",
		Tools: []string{"home_get", "orders_list"},
	},
	{
		Name: "what_to_reorder", Title: "Find what to reorder", Text: "Products that are about to run out.",
		Words: "Go through the store's stock and what sold lately. List what is out of stock or about to run out, with its SKU, how many are left, and how many you'd order. Don't change anything.",
		Tools: []string{"inventory_list"},
	},
	{
		Name: "improve_product", Title: "Improve a product page", Text: "A better title, description, and search preview.",
		Asks: "product", About: "The name of the product.",
		Words: "Find the product \"{}\" in the store. Suggest a clearer title, a better description, and a title and description for search engines. Only use facts that are in the product already, and ask me when something is missing. Show me the words first, and save them after I say yes.",
		Tools: []string{"products_list", "products_get", "products_update"},
	},
	{
		Name: "draft_campaign", Title: "Draft an email campaign", Text: "An email to your customers, saved as a draft.",
		Asks: "topic", About: "What the email is about.",
		Words: "Write an email campaign for the store about {}. Look at the products that fit, and at an earlier campaign for the tone. Show me the subject and the text first. After I say yes, save it as a draft, and don't send it.",
		Tools: []string{"campaigns_list", "campaigns_create"},
	},
	{
		Name: "answer_reviews", Title: "Answer reviews", Text: "Replies to the reviews that wait for you.",
		Words: "Look at the reviews that are waiting. For each one, suggest whether to publish it and a short, friendly reply. Show me the list first, and save what I agree with.",
		Tools: []string{"reviews_list", "reviews_update"},
	},
}

func (c *conversation) prompts() []Prompt {
	tools := c.tools()

	return slices.DeleteFunc(slices.Clone(prompts), func(p Prompt) bool {
		return slices.ContainsFunc(p.Tools, func(name string) bool { return !slices.Contains(tools, byName[name]) })
	})
}

func (p Prompt) describe() map[string]any {
	described := map[string]any{"name": p.Name, "title": p.Title, "description": p.Text}
	if p.Asks != "" {
		described["arguments"] = []map[string]any{{"name": p.Asks, "description": p.About, "required": true}}
	}

	return described
}

func (p Prompt) words(arguments map[string]any) map[string]any {
	filled, _ := arguments[p.Asks].(string)

	return map[string]any{
		"description": p.Text,
		"messages":    []map[string]any{{"role": "user", "content": content(strings.ReplaceAll(p.Words, "{}", filled))[0]}},
	}
}
