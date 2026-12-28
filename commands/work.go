package commands

import (
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/prints"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/videos"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/social"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
)

// Work lists the background work that the system monitor follows.
var Work = []monitor.Work{
	{Name: "Emails, webhooks and other events", Path: "/admin/integrations", Count: outbox.Backlog},
	{Name: "Sync", Path: "/admin/sync", Count: syncing.Backlog},
	{Name: "Imports", Path: "/admin/import", Count: importer.Backlog},
	{Name: "Shipping labels", Path: "/admin/orders", Count: orders.LabelBacklog},
	{Name: "3D prints", Path: "/admin/prints", Count: prints.Backlog},
	{Name: "Videos and animations", Path: "/admin/products", Count: videos.Backlog},
	{Name: "Moving images and videos", Path: "/admin/storage", Count: videos.MoveBacklog},
	{Name: "Card prices", Path: "/admin/singles", Count: singles.Backlog},
	{Name: "Marketing emails", Path: "/admin/marketing", Count: marketing.Backlog},
	{Name: "Scheduled pages and posts", Path: "/admin/website", Count: articles.Backlog},
	{Name: "Social media posts", Path: "/admin/marketing/social", Count: social.Backlog},
	{Name: "Text messages", Path: "/admin/marketing/texts", Count: texts.Backlog},
	{Name: "Points for orders", Path: "/admin/rewards", Count: rewards.Backlog},
}
