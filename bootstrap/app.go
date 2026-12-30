package bootstrap

import (
	"context"
	"html/template"
	"strings"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/branding"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/commands"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/migrations"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/schema"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/seeders"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/webapp"
	"github.com/hudsonville-digital-foundry/slate-commerce/mailers"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/bambuddy"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/bluesky"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/consignment"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/ebay"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/etsy"
	calendar "github.com/hudsonville-digital-foundry/slate-commerce/modules/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/googlefeed"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/justtcg"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/lightspeed"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/meta"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/paypal"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/printago"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/scryfall"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/shippo"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/shopify"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/slate"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/square"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/stripe"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/subscriptions"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/tcgdex"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/tcggraph"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/tcgplayer"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/testpayments"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/tradeins"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/twilio"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/wholesale"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/woocommerce"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
	"github.com/hudsonville-digital-foundry/slate-commerce/reports"
	"github.com/hudsonville-digital-foundry/slate-commerce/resources"
	"github.com/hudsonville-digital-foundry/slate-commerce/routes"
	"github.com/hudsonville-digital-foundry/slate-commerce/services"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
	"github.com/hudsonville-digital-foundry/slate-commerce/tour"
	"github.com/hudsonville-digital-foundry/slate-commerce/updates"
	"github.com/hudsonville-digital-foundry/slate-commerce/webhooks"
	"github.com/hudsonville-digital-foundry/slate-commerce/whatsnew"
)

func Options() laravel.Options {
	return laravel.Options{
		Configure: configure,

		Packages: []laravel.Package{
			store.Package{},
			mailers.Package{},
			mails.Package{},
			texts.Package{},
			events.Package{},
			images.Package{},
			marketing.Package{},
			webhooks.Package{},
			syncing.Package{},
			monitor.Package{Work: commands.Work},
			updates.Package{},
			reports.Package{},

			// Modules can be switched on and configured in the admin...
			module.Install(
				testpayments.New(),
				stripe.New(),
				stripe.NewTax(),
				paypal.New(),
				square.New(),
				googlefeed.New(),
				shippo.New(),
				twilio.New(),
				rewards.New(),
				calendar.New(),
				singles.New(),
				tradeins.New(),
				consignment.New(),
				repairs.New(),
				scryfall.New(),
				tcgdex.New(),
				justtcg.New(),
				tcggraph.New(),
				tcgplayer.New(),
				bambuddy.New(),
				printago.New(),
				wholesale.New(),
				subscriptions.New(),

				slate.New(),
				shopify.New(),
				lightspeed.New(),
				woocommerce.New(),
				ebay.New(),
				etsy.New(),

				meta.NewFacebook(),
				meta.NewInstagram(),
				meta.NewThreads(),
				bluesky.New(),
			),
		},

		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Bare:     routes.Bare,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{}, access.Load{}, store.Choose{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,
		ViewFuncs: func(ctx context.Context) template.FuncMap {
			return template.FuncMap{
				"staffPage": webapp.IsStaffPage,
				// Outlook runs lines together that only end in a newline...
				"lines": func(text string) []string { return strings.Split(text, "\n") },
				"look":  sync.OnceValues(func() (branding.Email, error) { return branding.ForEmail(ctx) }),
			}
		},

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands: commands.All,
		Schedule: commands.Schedule,
		Ticks:    pause.Quiet(commands.Ticks...),

		HTTP: pause.Client,

		Services: laravel.BuildServices(services.New),
	}
}

func configure(cfg *config.Config, _ *config.Env) {
	mailers.Configure(cfg)

	// A bucket that doesn't answer would otherwise hold up an upload forever...
	if disk, ok := cfg.Filesystems.Disks["s3"].(config.S3Disk); ok {
		disk.ConnectTimeout, disk.Timeout = 10*time.Second, time.Minute
		cfg.Filesystems.Disks["s3"] = disk
	}
}

func share(r *web.Request) (inertia.Props, error) {
	s := store.Managed(r)
	props := inertia.Props{"store": map[string]any{"id": s.ID, "name": s.Name, "currency": s.Currency, "url": s.SiteURL}}

	if !r.Is("admin", "admin/*", "login", "login/*") {
		props["branding"] = inertia.Lazy(branding.Load)
	}

	if user := models.CurrentUser(r); user != nil {
		props["paused"] = pause.On(r)
		props["auth"] = map[string]any{"name": user.Name, "email": user.Email, "id": user.ID, "role": access.From(r).Role, "can": access.From(r).List()}

		stores, err := store.Theirs(r)
		if err != nil {
			return nil, err
		}

		choices := make([]map[string]any, len(stores))
		for i, s := range stores {
			choices[i] = map[string]any{"id": s.ID, "name": s.Name}
		}
		props["stores"] = choices

		desks, err := module.From(r).Desks(r)
		if err != nil {
			return nil, err
		}
		props["desks"] = desks

		news, err := whatsnew.Unseen(r, *user)
		if err != nil {
			return nil, err
		}
		props["news"] = map[string]any{"version": whatsnew.Current(r), "releases": news}
		props["tour"] = tour.Of(r, *user)
	}

	return props, nil
}
