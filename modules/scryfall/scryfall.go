// Package scryfall finds Magic: The Gathering cards in Scryfall's database.
package scryfall

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

const (
	id     = "scryfall"
	apiURL = "https://api.scryfall.com"
	most   = 40
)

var magic = card.Game{ID: "magic", Name: "Magic: The Gathering"}

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          id,
		Name:        "Scryfall",
		Description: "Finds Magic: The Gathering cards, with their sets, finishes, and pictures. Free, and needs no account.",
		Industries:  []module.Industry{module.Games},
		Settings:    []module.Setting{},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Cards(Catalog{})

	return nil
}

type Catalog struct{}

func (Catalog) Games(context.Context) ([]card.Game, error) { return []card.Game{magic}, nil }

type printing struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Lang            string   `json:"lang"`
	Set             string   `json:"set"`
	SetName         string   `json:"set_name"`
	CollectorNumber string   `json:"collector_number"`
	Rarity          string   `json:"rarity"`
	Finishes        []string `json:"finishes"`
	TCGplayerID     int64    `json:"tcgplayer_id"`
	ImageURIs       images   `json:"image_uris"`
	// Faces have the pictures of a card with two sides.
	Faces []struct {
		ImageURIs images `json:"image_uris"`
	} `json:"card_faces"`
}

type images struct {
	Normal string `json:"normal"`
}

func (Catalog) Search(ctx context.Context, query card.Query) ([]card.Card, error) {
	terms := []string{"game:paper", "lang:" + cmp.Or(query.Language, "en")}
	if text := strings.TrimSpace(query.Text); text != "" {
		// Brackets keep an "or" in the text from undoing the other terms...
		terms = append(terms, "("+text+")")
	}
	if name := unquoted(query.Name); name != "" {
		terms = append(terms, `!"`+name+`"`)
	}
	if set := unquoted(query.Set); set != "" {
		terms = append(terms, `set:"`+set+`"`)
	}
	if number := unquoted(query.Number); number != "" {
		terms = append(terms, `cn:"`+number+`"`)
	}

	res, err := client().Get(ctx, "/cards/search?"+url.Values{
		"q": {strings.Join(terms, " ")}, "unique": {"prints"}, "order": {"released"},
	}.Encode())
	if err == nil && res.Status == http.StatusNotFound {
		return []card.Card{}, nil
	}

	found, err := read[struct {
		Data []printing `json:"data"`
	}](res, err)

	cards := []card.Card{}
	for _, p := range found.Data[:min(most, len(found.Data))] {
		cards = append(cards, describe(p))
	}

	return cards, err
}

func unquoted(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, `"`, ""))
}

// Find ignores the language, because Scryfall has an ID for each.
func (Catalog) Find(ctx context.Context, sourceID, _ string) (card.Card, error) {
	res, err := client().Get(ctx, "/cards/"+url.PathEscape(sourceID))
	if err == nil && res.Status == http.StatusNotFound {
		return card.Card{}, card.ErrNotFound
	}

	p, err := read[printing](res, err)

	return describe(p), err
}

var finishes = map[string]string{"nonfoil": card.Normal, "foil": "Foil", "etched": "Foil Etched"}

func describe(p printing) card.Card {
	c := card.Card{
		Source: id, SourceID: p.ID, Game: magic, SetCode: strings.ToUpper(p.Set), SetName: p.SetName, Number: p.CollectorNumber,
		Name: p.Name, Rarity: rarity(p.Rarity), Language: cmp.Or(card.LanguageCode(p.Lang), p.Lang), Finishes: []string{},
		ImageURL: p.ImageURIs.Normal, Refs: card.Refs{Scryfall: p.ID},
	}

	if p.TCGplayerID != 0 {
		c.Refs.TCGplayer = strconv.FormatInt(p.TCGplayerID, 10)
	}

	for _, finish := range p.Finishes {
		c.Finishes = append(c.Finishes, cmp.Or(finishes[finish], finish))
	}

	if c.ImageURL == "" && len(p.Faces) > 0 {
		c.ImageURL = p.Faces[0].ImageURIs.Normal
	}

	return c
}

func rarity(text string) string {
	if text == "" {
		return ""
	}

	return strings.ToUpper(text[:1]) + text[1:]
}

func client() *httpclient.Client {
	return httpclient.BaseURL(apiURL).Header("User-Agent", "SlateCommerce/1.0").Header("Accept", "application/json").Timeout(15 * time.Second)
}

func read[T any](res *httpclient.Response, err error) (T, error) {
	var answer T

	if err != nil {
		return answer, fmt.Errorf("scryfall: %w", err)
	}

	if res.Status == http.StatusBadRequest || res.Status == http.StatusUnprocessableEntity {
		return answer, &card.Refused{Message: "Scryfall didn't understand this search. Try only the card's name."}
	}

	if res.Failed() {
		return answer, fmt.Errorf("scryfall: status %d", res.Status)
	}

	if err := json.Unmarshal(res.Body, &answer); err != nil {
		return answer, fmt.Errorf("scryfall: %w", err)
	}

	return answer, nil
}
