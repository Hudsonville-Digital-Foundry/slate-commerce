package routes

import (
	"time"

	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	assistants "github.com/hudsonville-digital-foundry/slate-commerce/handlers/mcp"
	"github.com/hudsonville-digital-foundry/slate-commerce/mcp"
	"github.com/hudsonville-digital-foundry/slate-commerce/policies"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// assistantTimeout covers a tool that looks a record up first and then waits for another
// service, such as a card catalog.
const assistantTimeout = 4 * time.Minute

// assistantRoutes are for AI assistants. They bring a token with every request, so
// they have no use for a session.
func assistantRoutes(route *routing.Router) {
	server := mcp.Server{Admin: mcp.Admin{Pages: assistantPages()}}

	route.Post("/mcp", assistants.Store(server)).Timeout(assistantTimeout).Limits(web.Limits{Body: assistants.LargestMessage})
	route.Get("/mcp", assistants.Refuse)
	route.Delete("/mcp", assistants.Refuse)

	route.Get("/.well-known/oauth-protected-resource", assistants.ShowResource)
	route.Get("/.well-known/oauth-protected-resource/mcp", assistants.ShowResource)
	route.Get("/.well-known/oauth-authorization-server", assistants.ShowServer)
	route.Post("/mcp/register", assistants.StoreClient).Middleware(middleware.ThrottlePerHour(20).WithBucket("mcp-register"))
	route.Post("/mcp/token", assistants.StoreToken).Middleware(middleware.ThrottlePerMinute(60).WithBucket("mcp-token"))
}

// assistantPages are the admin's own pages again, for someone who is known by their
// assistant's token instead of a session.
func assistantPages() web.Handler {
	route := routing.New()
	admin(route.Prefix("/admin").Middleware(
		mcp.Quietly, access.Load{}, store.Choose{}, mcp.AtTheirStore, mcp.Pages, policies.SecondStep, policies.InTheirStores,
	))

	pages, err := route.Handler()
	if err != nil {
		panic(err)
	}

	return pages
}
