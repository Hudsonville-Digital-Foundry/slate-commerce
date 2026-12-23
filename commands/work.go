package commands

import (
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

// Work lists the background work that the system monitor follows.
var Work = []monitor.Work{
	{Name: "Emails, webhooks and other events", Path: "/admin/integrations", Count: outbox.Backlog},
	{Name: "Sync", Path: "/admin/sync", Count: syncing.Backlog},
	{Name: "Imports", Path: "/admin/import", Count: importer.Backlog},
}
