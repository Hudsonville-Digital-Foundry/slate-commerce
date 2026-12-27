// Package tcgdex finds Pokémon cards in TCGdex's open database.
package tcgdex

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

const (
	id     = "tcgdex"
	apiURL = "https://api.tcgdex.net/v2"
	most   = "40"
)

var pokemon = card.Game{ID: "pokemon", Name: "Pokémon"}

// TCGdex has other codes for Chinese than Slate.
var languages = map[string]string{"zhs": "zh-cn", "zht": "zh-tw"}

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          id,
		Name:        "TCGdex",
		Description: "Finds Pokémon cards, with their sets, finishes, and pictures. Free, and needs no account.",
		Industries:  []module.Industry{module.Games},
		Settings:    []module.Setting{},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Cards(Catalog{})

	return nil
}

type Catalog struct{}

func (Catalog) Games(context.Context) ([]card.Game, error) { return []card.Game{pokemon}, nil }

// brief is what a list has of a card.
type brief struct {
	ID      string `json:"id"`
	LocalID text   `json:"localId"`
	Name    string `json:"name"`
	Image   string `json:"image"`
}

// text is a string that TCGdex sometimes writes as a number.
type text string

func (t *text) UnmarshalJSON(data []byte) error {
	*t = text(strings.Trim(string(data), `"`))

	return nil
}

type full struct {
	brief
	Rarity string `json:"rarity"`
	Set    struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"set"`
	Variants struct {
		Normal       bool `json:"normal"`
		Reverse      bool `json:"reverse"`
		Holo         bool `json:"holo"`
		FirstEdition bool `json:"firstEdition"`
	} `json:"variants"`
	Detailed []struct {
		Type       string   `json:"type"`
		Size       string   `json:"size"`
		Stamp      []string `json:"stamp"`
		ThirdParty struct {
			TCGplayer int64 `json:"tcgplayer"`
		} `json:"thirdParty"`
	} `json:"variants_detailed"`
}

func (Catalog) Search(ctx context.Context, query card.Query) ([]card.Card, error) {
	filters := url.Values{"pagination:page": {"1"}, "pagination:itemsPerPage": {most}}
	if name := strings.TrimSpace(cmp.Or(query.Text, query.Name)); name != "" {
		filters.Set("name", name)
	}
	if set := strings.TrimSpace(query.Set); set != "" {
		// A card's ID starts with its set, such as swsh3-136...
		filters.Set("id", strings.ToLower(set)+"-")
	}
	if number, _, _ := strings.Cut(strings.TrimSpace(query.Number), "/"); number != "" {
		filters.Set("localId", "eq:"+number)
	}

	found, err := read[[]brief](get(ctx, query.Language, "/cards?"+filters.Encode()))

	cards := []card.Card{}
	for _, b := range found {
		cards = append(cards, describe(b, cmp.Or(query.Language, "en")))
	}

	return cards, err
}

func (Catalog) Find(ctx context.Context, sourceID, language string) (card.Card, error) {
	res, err := get(ctx, language, "/cards/"+url.PathEscape(sourceID))
	if err == nil && res.Status == http.StatusNotFound {
		return card.Card{}, card.ErrNotFound
	}

	f, err := read[full](res, err)
	if err != nil {
		return card.Card{}, err
	}

	c := describe(f.brief, cmp.Or(language, "en"))
	c.Rarity, c.SetCode, c.SetName = f.Rarity, strings.ToUpper(f.Set.ID), f.Set.Name
	c.Finishes = finishesOf(f)

	for _, v := range f.Detailed {
		// The number of a stamped or oversized copy would give another price...
		if v.ThirdParty.TCGplayer != 0 && len(v.Stamp) == 0 && (v.Size == "" || v.Size == "standard") {
			c.Refs.TCGplayer = strconv.FormatInt(v.ThirdParty.TCGplayer, 10)

			break
		}
	}

	return c, nil
}

func finishesOf(f full) []string {
	finishes := []string{}
	for _, finish := range []struct {
		printed bool
		name    string
	}{
		{f.Variants.Normal, card.Normal},
		{f.Variants.Holo, "Holofoil"},
		{f.Variants.Reverse, "Reverse Holofoil"},
		{f.Variants.FirstEdition && f.Variants.Normal, "1st Edition"},
		{f.Variants.FirstEdition && f.Variants.Holo, "1st Edition Holofoil"},
	} {
		if finish.printed {
			finishes = append(finishes, finish.name)
		}
	}

	return finishes
}

func describe(b brief, language string) card.Card {
	c := card.Card{
		Source: id, SourceID: b.ID, Game: pokemon, Number: string(b.LocalID), Name: b.Name, Language: language, Finishes: []string{},
	}

	if at := strings.LastIndex(b.ID, "-"); at > 0 {
		c.SetCode = strings.ToUpper(b.ID[:at])
	}
	if b.Image != "" {
		c.ImageURL = b.Image + "/high.webp"
	}

	return c
}

func get(ctx context.Context, language, path string) (*httpclient.Response, error) {
	language = cmp.Or(languages[language], language, "en")
	if !slices.ContainsFunc(card.Languages, func(l card.Language) bool { return cmp.Or(languages[l.Code], l.Code) == language }) {
		return nil, card.ErrNotFound
	}

	return httpclient.BaseURL(apiURL).Header("User-Agent", "SlateCommerce/1.0").Header("Accept", "application/json").
		Timeout(15*time.Second).Get(ctx, "/"+language+path)
}

func read[T any](res *httpclient.Response, err error) (T, error) {
	var answer T

	if err != nil {
		return answer, fmt.Errorf("tcgdex: %w", err)
	}

	if res.Failed() {
		return answer, fmt.Errorf("tcgdex: status %d", res.Status)
	}

	if err := json.Unmarshal(res.Body, &answer); err != nil {
		return answer, fmt.Errorf("tcgdex: %w", err)
	}

	return answer, nil
}
