// Package tcgplayer has the admin page for selling singles on TCGplayer.
package tcgplayer

import (
	"bytes"
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/tcgplayer"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const page = "/admin/singles/tcgplayer"

type summary struct {
	// Cards is how many rows the file for TCGplayer has.
	Cards   int64 `json:"cards"`
	Added   int64 `json:"added"`
	Removed int64 `json:"removed"`
	// Ended are the cards that won't be on sale there anymore.
	Ended  int64 `json:"ended"`
	Prices int64 `json:"prices"`
}

func Index(r *web.Request) *web.Response {
	ctx := store.Managing(r)

	settings, err := tcgplayer.LoadSettings(ctx)
	if err != nil {
		return web.Fail(err)
	}

	file, err := tcgplayer.Open(ctx)
	if err != nil {
		return web.Fail(err)
	}

	last, err := lastLive(ctx)
	if err != nil {
		return web.Fail(err)
	}

	missing, err := tcgplayer.Listings(ctx).WhereGt("missing", 0).With("variant.product").OrderBy("id").Get(ctx)
	if err != nil {
		return web.Fail(err)
	}

	changes, err := tcgplayer.Changes(ctx).With("variant.product").
		OrderByRaw("(select p.title from variants v join products p on p.id = v.product_id where v.id = tcgplayer_listings.variant_id)").
		OrderBy("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	total, err := summarize(ctx)
	if err != nil {
		return web.Fail(err)
	}

	unlisted, err := tcgplayer.UnlistedOf(ctx)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Singles/TCGplayer", inertia.Props{
		"settings": settings, "file": file, "last": last, "missing": missing, "changes": changes, "summary": total, "unlisted": unlisted,
	})
}

// lastLive is the newest file that is on TCGplayer, or nil.
func lastLive(ctx context.Context) (*models.TCGplayerFile, error) {
	file, err := model.Query[models.TCGplayerFile]().WhereEq("store_id", store.From(ctx).ID).
		WhereEq("status", models.TCGplayerLive).OrderByDesc("id").First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &file, err
}

func summarize(ctx context.Context) (summary, error) {
	return db.SelectOne[summary](ctx, `
		select count(*) as cards,
			coalesce(sum(greatest(change, 0)), 0)::bigint as added,
			coalesce(sum(greatest(-change, 0)), 0)::bigint as removed,
			count(*) filter (where change < 0 and quantity + change = 0) as ended,
			count(*) filter (where change = 0) as prices
		from tcgplayer_listings where store_id = ? and new_price is not null`, store.From(ctx).ID)
}

type settingsForm struct {
	Keep         int64 `json:"keep"`
	Most         int64 `json:"most"`
	Percent      int64 `json:"percent"`
	MinimumPrice int64 `json:"minimum_price"`
}

func UpdateSettings(r *web.Request) *web.Response {
	f, err := r.JSON[settingsForm]()
	if err != nil {
		return web.Fail(err)
	}

	ctx := store.Managing(r)

	err = tcgplayer.SaveSettings(ctx, models.TCGplayerSettings{Keep: f.Keep, Most: f.Most, Percent: f.Percent, MinimumPrice: f.MinimumPrice})
	if err != nil {
		return problems.Fail(err)
	}

	file, err := tcgplayer.Open(ctx)
	message := "Saved."
	if file != nil && file.DownloadedAt != nil {
		message = "Saved. The file you downloaded stays as it is, so this counts from the next one."
	}

	return respond.Moved(r, err, page, message)
}

type fileForm struct {
	File *web.Upload `json:"file"`
}

func (f *fileForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.File, rule.Required))
}

// Store reads the file that staff exported from TCGplayer.
func Store(r *web.Request) *web.Response {
	f, err := r.Validate[fileForm]()
	if err != nil {
		return web.Fail(err)
	}

	in, err := f.File.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer in.Close()

	file, err := tcgplayer.Read(store.Managing(r), f.File.Name, in, &models.CurrentUser(r).ID)
	message := "Slate read the file, and found no sales since last time."
	if file.Status == models.TCGplayerReview {
		message = "Some cards have fewer copies on TCGplayer now. Check what sold."
	}

	return respond.Moved(r, err, page, message)
}

type salesForm struct {
	// Sold is how many copies sold, by listing.
	Sold map[int64]int64 `json:"sold"`
}

// UpdateSales takes what sold off the stock.
func UpdateSales(r *web.Request) *web.Response {
	file, err := model.FromRouteBy[models.TCGplayerFile](r, "file", "id")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[salesForm]()
	if err != nil {
		return web.Fail(err)
	}

	err = tcgplayer.Settle(store.Managing(r), file.ID, f.Sold, &models.CurrentUser(r).ID)

	return respond.Moved(r, err, page, "Your stock is up to date.")
}

type finishForm struct {
	Live bool `json:"live"`
}

// Update says what became of the file for TCGplayer.
func Update(r *web.Request) *web.Response {
	file, err := model.FromRouteBy[models.TCGplayerFile](r, "file", "id")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[finishForm]()
	if err != nil {
		return web.Fail(err)
	}

	message := "OK, Slate forgot that file. Export a new one from TCGplayer when you're ready."
	if f.Live {
		message = "Your cards are up to date on TCGplayer."
	}

	return respond.Moved(r, tcgplayer.Finish(store.Managing(r), file.ID, f.Live), page, message)
}

func Download(r *web.Request) *web.Response {
	file, err := model.FromRouteBy[models.TCGplayerFile](r, "file", "id")
	if err != nil {
		return web.Fail(err)
	}

	var out bytes.Buffer
	err = tcgplayer.Write(store.Managing(r), file.ID, &out)
	if _, ok := errors.AsType[*tcgplayer.Problem](err); ok {
		// The page shows how far this file is...
		return web.Redirect(page)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Attachment("tcgplayer-"+date.Now(r).Format("2006-01-02")+".csv", &out)
}
