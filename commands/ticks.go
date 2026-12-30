package commands

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/accounts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/alerts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/staff"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/videos"
	"github.com/hudsonville-digital-foundry/slate-commerce/backups"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/reports"
	"github.com/hudsonville-digital-foundry/slate-commerce/social"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
)

// Ticks run inside the web server, so an installation needs no separate
// queue worker or cron. Each is safe to run in several servers at once.
var Ticks = []laravel.Tick{
	{Name: "deliver-events", Every: 2 * time.Second, When: server, Run: deliverEvents},
	{Name: "expire-orders", Every: time.Minute, Jitter: 10 * time.Second, When: server, Run: checkout.ExpireOverdue},
	{Name: "retry-refunds", Every: 5 * time.Minute, Jitter: 30 * time.Second, When: server, Run: orders.RetryRefunds},
	{Name: "settle-labels", Every: time.Minute, Jitter: 10 * time.Second, When: server, Run: orders.SettleLabels},
	{Name: "marketing", Every: time.Minute, Jitter: 10 * time.Second, When: server, Run: marketing.Work},
	{Name: "social", Every: 15 * time.Second, Jitter: 5 * time.Second, When: server, Run: social.Work},
	{Name: "articles", Every: 15 * time.Second, Jitter: 5 * time.Second, When: server, Run: articles.Work},
	{Name: "events", Every: time.Hour, Jitter: 10 * time.Minute, When: server, Run: events.Work},
	{Name: "rewards", Every: time.Minute, Jitter: 10 * time.Second, When: server, Run: rewards.Work},
	{Name: "card-prices", Every: time.Minute, Jitter: 10 * time.Second, When: server, Run: singles.Work},
	{Name: "texts", Every: 15 * time.Second, Jitter: 5 * time.Second, When: server, Run: texts.Work},
	{Name: "low-stock", Every: time.Minute, Jitter: 10 * time.Second, When: server, Run: alerts.Work},
	{Name: "report-emails", Every: time.Minute, Jitter: 10 * time.Second, When: server, Run: reports.SendDue},
	{Name: "backups", Every: time.Minute, Jitter: 10 * time.Second, When: server, Run: backups.Work},
	{Name: "import", Every: 3 * time.Second, Jitter: time.Second, When: server, Run: importer.Work},
	{Name: "convert", Every: 2 * time.Second, Jitter: time.Second, When: server, Run: videos.Work},
	{Name: "move-files", Every: 5 * time.Second, Jitter: time.Second, When: server, Run: videos.WorkOnMove},
	{Name: "prune", Every: 6 * time.Hour, Jitter: time.Hour, When: server, Run: prune},
}

func server(host laravel.Host) bool { return host.IsServer() }

func deliverEvents(ctx context.Context) error {
	_, err := outbox.DeliverDue(ctx)

	return err
}

func prune(ctx context.Context) error {
	if err := outbox.Prune(ctx, date.Now(ctx).AddDate(0, 0, -30)); err != nil {
		return err
	}

	if err := syncing.Prune(ctx); err != nil {
		return err
	}

	if err := monitor.Prune(ctx); err != nil {
		return err
	}

	if err := catalog.PruneDownloads(ctx); err != nil {
		return err
	}

	if err := videos.Prune(ctx); err != nil {
		return err
	}

	if err := marketing.Prune(ctx); err != nil {
		return err
	}

	if err := texts.PruneCodes(ctx); err != nil {
		return err
	}

	if err := accounts.Prune(ctx); err != nil {
		return err
	}

	if err := staff.Prune(ctx); err != nil {
		return err
	}

	if err := reports.Prune(ctx); err != nil {
		return err
	}

	return checkout.PruneCarts(ctx)
}
