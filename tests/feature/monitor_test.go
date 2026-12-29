package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/commands"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func TestTheMonitorShowsRunningServers(t *testing.T) {
	client := tests.New(t)
	owner := signIn(client, models.RoleOwner)

	owner.Get("/admin/monitor").AssertInertia("Admin/Monitor").AssertProp("processes", []any{})

	must(t, client.Tick("monitor"))
	must(t, client.Tick("monitor"))
	client.AssertDatabaseCount("system_processes", 1)
	client.AssertDatabaseCount("system_samples", 2)

	owner.Get("/admin/monitor?range=day").AssertInertia("Admin/Monitor").
		AssertProp("processes.0.kind", "server").AssertProp("filters.range", "day")
	owner.Get("/admin/monitor?range=century").AssertProp("filters.range", "hour")

	client.Travel(2 * time.Minute)
	owner.Get("/admin/monitor").AssertProp("processes", []any{})
}

func TestTheMonitorChartsTheFullestServer(t *testing.T) {
	client := tests.New(t)
	ctx, now := client.Context(), date.Now(client.Context())

	for host, used := range map[string][]float64{"a": {0.2, 0.4}, "b": {1, 2}} {
		process := models.SystemProcess{Host: host, Kind: models.SystemServer, StartedAt: now, SeenAt: now}
		must(t, model.Create(ctx, &process))

		for _, cpu := range used {
			must(t, model.Create(ctx, &models.SystemSample{SystemProcessID: process.ID, CPU: &cpu, CPULimit: new(2.0), CreatedAt: now}))
		}
	}

	signIn(client, models.RoleOwner).Get("/admin/monitor").
		AssertProp("history.0.cpu", 0.75).AssertProp("history.0.memory", nil).AssertProp("processes.1.busy", 0.75)
}

func TestTheMonitorCountsBackgroundWork(t *testing.T) {
	client := tests.New(t)
	ctx, now := client.Context(), date.Now(client.Context())

	event := models.OutboxEvent{Topic: "order.paid", CreatedAt: now}
	must(t, model.Create(ctx, &event))
	for subscriber, status := range map[string]string{"a": "pending", "b": "failed", "c": "delivered"} {
		must(t, model.Create(ctx, &models.OutboxDelivery{OutboxEventID: event.ID, Subscriber: subscriber, Status: status, NextAttemptAt: now.Add(-time.Hour)}))
	}

	connection := models.SyncConnection{Connector: "slate", Name: "Slate", Enabled: true, DueAt: now}
	must(t, model.Create(ctx, &connection))
	must(t, model.Create(ctx, &models.SyncJob{SyncConnectionID: connection.ID, Kind: "full", Status: models.SyncRunning, StartedAt: now}))

	work, err := monitor.From(ctx).Work(ctx)
	must(t, err)

	if events := work[0]; events.Waiting != 1 || events.Failed != 1 || events.Oldest == nil {
		t.Errorf("events: %+v", events)
	}
	if sync := work[1]; sync.Running != 1 || sync.Waiting != 0 || sync.Oldest != nil {
		t.Errorf("sync: %+v", sync)
	}
	if len(work) != len(commands.Work) {
		t.Errorf("got %d kinds of work", len(work))
	}
}

func TestTheMonitorForgetsOldSamples(t *testing.T) {
	client := tests.New(t)

	must(t, client.Tick("monitor"))
	client.Travel(8 * 24 * time.Hour)
	must(t, client.Tick("prune"))
	client.AssertDatabaseCount("system_samples", 0)
	client.AssertDatabaseCount("system_processes", 0)

	// The server goes on after it was forgotten...
	must(t, client.Tick("monitor"))
	client.AssertDatabaseCount("system_samples", 1)
}

func TestTheMonitorIsForOwners(t *testing.T) {
	client := tests.New(t)

	client.WithoutRedirects().Get("/admin/monitor").AssertRedirect("/admin/login")
	signIn(client, models.RoleManager).Get("/admin/monitor").AssertForbidden()
}
