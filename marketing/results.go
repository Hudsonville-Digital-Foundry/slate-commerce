package marketing

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Backlog counts the emails that still have to be sent, and the campaigns that
// should have started.
func Backlog(ctx context.Context) (monitor.Counts, error) {
	return db.SelectOne[monitor.Counts](ctx, `
		select count(*) filter (where status in ('waiting', 'planned', 'queued')) as waiting, 0 as running,
			count(*) filter (where status = 'failed') as failed,
			min(next_attempt_at) filter (where status in ('waiting', 'planned', 'queued') and next_attempt_at <= ?) as oldest
		from (
			select status, next_attempt_at from marketing_messages
			where status in ('waiting', 'planned', 'queued') or status = 'failed' and updated_at > ?
			union all
			select 'planned', scheduled_at from marketing_campaigns where status = ? and scheduled_at <= ?
		) work`,
		date.Now(ctx), date.Now(ctx).AddDate(0, 0, -1), models.CampaignScheduled, date.Now(ctx))
}

// Results is what came of some emails, such as those of a flow's step.
type Results struct {
	StepID       *int64 `json:"step_id"`
	CampaignID   *int64 `json:"campaign_id"`
	Sent         int64  `json:"sent"`
	Clicked      int64  `json:"clicked"`
	Unsubscribed int64  `json:"unsubscribed"`
	Orders       int64  `json:"orders"`
	Sales        int64  `json:"sales"`
}

// ResultsOf adds up what was sent since a moment, for each step that still
// exists and together for the ones that don't.
func ResultsOf(ctx context.Context, flowID int64, since time.Time) ([]Results, error) {
	return db.Select[Results](ctx, `
		select m.marketing_flow_step_id as step_id, `+outcomes+`
		where m.marketing_flow_id = ? and m.status = 'sent' and m.sent_at > ?
		group by m.marketing_flow_step_id`, flowID, since)
}

// ResultsOfCampaigns adds up what came of campaigns, for each that sent
// anything.
func ResultsOfCampaigns(ctx context.Context, campaignIDs []int64) ([]Results, error) {
	if len(campaignIDs) == 0 {
		return []Results{}, nil
	}

	return db.Select[Results](ctx, `
		select m.marketing_campaign_id as campaign_id, `+outcomes+`
		where m.marketing_campaign_id = any(?) and m.status = 'sent'
		group by m.marketing_campaign_id`, campaignIDs)
}

// Totals adds up every email that the store sent since a moment.
func Totals(ctx context.Context, since time.Time) (Results, error) {
	return db.SelectOne[Results](ctx, "select "+outcomes+" where m.store_id = ? and m.status = 'sent' and m.sent_at > ?", store.From(ctx).ID, since)
}

const outcomes = `count(*) as sent, count(m.clicked_at) as clicked, count(m.unsubscribed_at) as unsubscribed,
	count(o.id) as orders, coalesce(sum(o.total - o.refunded_total), 0)::bigint as sales
	from marketing_messages m left join orders o on o.id = m.order_id`
