// Package scans has the admin page that adds trading cards with a camera.
package scans

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/scans"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	adminlots "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// mostKilobytes is plenty for a photo that the page has made smaller.
const mostKilobytes = 5 * 1024

// pileOf finds the pile that somebody works on, and the lot that it is for.
func pileOf(r *web.Request, lotID int64) (scans.Pile, *models.Lot, error) {
	pile := scans.Pile{UserID: models.CurrentUser(r).ID}
	if lotID == 0 {
		return pile, nil, nil
	}

	if err := auth.Allow(access.From(r).Can(access.ViewCosts)); err != nil {
		return pile, nil, err
	}

	if err := adminlots.MayUse(r, lotID); err != nil {
		return pile, nil, err
	}

	lot, err := lots.Open(r, lotID)
	pile.LotID = &lot.ID

	return pile, &lot, err
}

type which struct {
	// Lot is the one that the cards came in with, or 0.
	Lot int64 `json:"lot"`
}

type shown struct {
	which

	// ID opens the pile that has this scan, whichever lot it is for.
	ID int64 `json:"id"`
}

func Index(r *web.Request) *web.Response {
	w, err := r.Query[shown]()
	if err != nil {
		return web.Fail(err)
	}

	if w.ID != 0 {
		scan, err := scans.Pile{UserID: models.CurrentUser(r).ID}.Own().WhereEq("id", w.ID).First(r)
		if err != nil {
			return web.Fail(err)
		}
		if scan.LotID != nil {
			w.Lot = *scan.LotID
		}
	}

	pile, lot, err := pileOf(r, w.Lot)
	if err != nil {
		return problems.Fail(err)
	}

	ctx := store.Managing(r)

	waiting, err := pile.Query(ctx).OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	rows, err := scans.Describe(ctx, waiting)
	if err != nil {
		return web.Fail(err)
	}

	recognizer, err := module.From(r).CardRecognizer(r)
	if err != nil {
		return web.Fail(err)
	}

	scannable := []card.Game{}
	if recognizer != nil {
		if scannable, err = recognizer.Games(r); err != nil {
			return web.Fail(err)
		}
	}

	searchable, _, err := singles.CatalogGames(r)
	if err != nil {
		return web.Fail(err)
	}

	locations, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Singles/Scan", inertia.Props{
		"scans": rows, "lot": lot, "can_scan": recognizer != nil, "games": scannable, "search_games": searchable, "locations": locations,
		"conditions": card.Conditions, "languages": card.Languages, "graders": singles.Graders,
	})
}

type photo struct {
	Photo     *web.Upload `json:"photo"`
	Small     string      `json:"small"`
	Key       string      `json:"key"`
	Lot       int64       `json:"lot"`
	Game      string      `json:"game"`
	Condition string      `json:"condition"`
	Foil      bool        `json:"foil"`
	Language  string      `json:"language"`
}

func (p *photo) Rules() validation.Rules {
	return validation.For(p,
		rule.Field(&p.Photo, rule.Required, rule.Mimes("jpg", "png", "webp"), rule.Max(mostKilobytes)),
		rule.Field(&p.Key, rule.Required, rule.Max(100)),
	)
}

// Store recognizes the card in a photo. The page sends a photo again after a
// 503, and stops scanning after any other error.
func Store(r *web.Request) *web.Response {
	f, err := r.Validate[photo]()
	if err != nil {
		return web.Fail(err)
	}

	pile, _, err := pileOf(r, f.Lot)
	if err != nil {
		return problems.Fail(err)
	}

	file, err := f.Photo.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return web.Fail(err)
	}

	ctx := store.Managing(r)

	scan, err := scans.Read(ctx, pile, scans.Photo{
		Key: f.Key, Data: data, Small: f.Small, Game: f.Game, Condition: f.Condition, Foil: f.Foil, Language: f.Language,
	})
	if refused, ok := errors.AsType[*card.Refused](err); ok {
		return web.Invalid("photo", refused.Message)
	}
	if problem, ok := errors.AsType[*singles.Problem](err); ok {
		return web.Invalid("photo", problem.Message)
	}
	if err != nil {
		slog.WarnContext(r, "a card could not be scanned", "error", err)

		return web.Abortf(http.StatusServiceUnavailable, "The card scanner couldn't be reached.")
	}

	return show(r, scan)
}

func show(r *web.Request, scan models.CardScan) *web.Response {
	rows, err := scans.Describe(store.Managing(r), []models.CardScan{scan})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(rows[0])
}

// find only finds scans of whoever asks.
func find(r *web.Request) (models.CardScan, error) {
	scan, err := (scans.Pile{UserID: models.CurrentUser(r).ID}).Own().FromRouteBy(r, "scan", "id")
	if err != nil || scan.LotID == nil {
		return scan, err
	}

	_, _, err = pileOf(r, *scan.LotID)

	return scan, err
}

func Update(r *web.Request) *web.Response {
	scan, err := find(r)
	if err != nil {
		return problems.Fail(err)
	}

	change, err := r.JSON[scans.Change]()
	if err != nil {
		return web.Fail(err)
	}

	if err := scans.Update(r, &scan, change); err != nil {
		return problems.Fail(err)
	}

	return show(r, scan)
}

type choice struct {
	Source   string `json:"source"`
	SourceID string `json:"source_id"`
	Language string `json:"language"`
}

// UpdateCard corrects which card was scanned.
func UpdateCard(r *web.Request) *web.Response {
	scan, err := find(r)
	if err != nil {
		return problems.Fail(err)
	}

	c, err := r.JSON[choice]()
	if err != nil {
		return web.Fail(err)
	}

	if err := scans.Choose(r, &scan, c.Source, c.SourceID, c.Language); err != nil {
		return web.Invalid("card", explain(r, err))
	}

	return show(r, scan)
}

func explain(r *web.Request, err error) string {
	if refused, ok := errors.AsType[*card.Refused](err); ok {
		return refused.Message
	}

	slog.WarnContext(r, "a card catalog could not be reached", "error", err)

	return "The card catalog couldn't be reached. Try again in a minute."
}

type search struct {
	Game     string `json:"game"`
	Search   string `json:"search"`
	Set      string `json:"set"`
	Number   string `json:"number"`
	Language string `json:"language"`
}

func (s *search) Rules() validation.Rules {
	return validation.For(s,
		rule.Field(&s.Search, rule.Max(200)), rule.Field(&s.Set, rule.Max(100)), rule.Field(&s.Number, rule.Max(30)),
	)
}

type results struct {
	Cards   []card.Card `json:"cards"`
	Problem string      `json:"problem"`
}

// SearchCards looks a card up that the scanner got wrong.
func SearchCards(r *web.Request) *web.Response {
	s, err := r.Query[search]()
	if err != nil {
		return web.Fail(err)
	}

	found, err := singles.Search(r, card.Query{Game: s.Game, Text: s.Search, Set: s.Set, Number: s.Number, Language: s.Language})
	if err != nil {
		return web.JSON(results{Cards: []card.Card{}, Problem: explain(r, err)})
	}

	return web.JSON(results{Cards: found})
}

func Destroy(r *web.Request) *web.Response {
	scan, err := find(r)
	if err != nil {
		return problems.Fail(err)
	}

	if err := scans.Remove(r, scan); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// DestroyAll throws the whole pile away.
func DestroyAll(r *web.Request) *web.Response {
	w, err := r.Query[which]()
	if err != nil {
		return web.Fail(err)
	}

	pile, _, err := pileOf(r, w.Lot)
	if err != nil {
		return problems.Fail(err)
	}

	_, err = pile.Query(store.Managing(r)).Delete(r)

	return respond.Saved(r, err, "The pile is empty again.")
}

type intake struct {
	Lot        int64 `json:"lot"`
	LocationID int64 `json:"location_id"`
	// Again also tries the cards that had a problem before.
	Again bool `json:"again"`
}

// StoreIntake adds part of a pile, so that the page can show how far it is.
func StoreIntake(r *web.Request) *web.Response {
	f, err := r.JSON[intake]()
	if err != nil {
		return web.Fail(err)
	}

	pile, _, err := pileOf(r, f.Lot)
	if err != nil {
		return problems.Fail(err)
	}

	if known, err := models.Kept[models.Location]().WhereEq("id", f.LocationID).Exists(r); err != nil {
		return web.Fail(err)
	} else if !known {
		return web.Invalid("location_id", "Choose where the cards are.")
	}

	added, err := scans.Intake(store.Managing(r), pile, f.LocationID, f.Again)
	if err != nil {
		return problems.Fail(err)
	}

	return web.JSON(added)
}

type offer struct {
	CustomerID int64 `json:"customer_id"`
	LocationID int64 `json:"location_id"`
}

// StoreOffer makes a trade-in offer for what is on the pile.
func StoreOffer(r *web.Request) *web.Response {
	f, err := r.JSON[offer]()
	if err != nil {
		return web.Fail(err)
	}

	pile := scans.Pile{UserID: models.CurrentUser(r).ID}

	tradeIn, unpriced, err := scans.Offer(store.Managing(r), pile, f.CustomerID, f.LocationID)

	message := "Offer saved. Check the amounts before you show them."
	switch {
	case unpriced == 1:
		message = "Offer saved. One card has no market price, so enter what you pay for it."
	case unpriced > 1:
		message = fmt.Sprintf("Offer saved. %d cards have no market price, so enter what you pay for them.", unpriced)
	}

	return respond.Moved(r, err, "/admin/trade-ins/"+strconv.FormatInt(tradeIn.ID, 10), message)
}
