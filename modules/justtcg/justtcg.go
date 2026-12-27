// Package justtcg reads market prices of trading cards from JustTCG, and finds
// cards of the games that no other catalog covers.
//
// Its terms let a shop with a paid plan keep prices and set its own by them.
// They forbid passing the prices on as data, so no API of Slate has them.
package justtcg

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	id     = "justtcg"
	apiURL = "https://api.justtcg.com/v1"
)

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          id,
		Name:        "JustTCG",
		Description: "Market prices of single cards by condition, for Magic, Pokémon, Yu-Gi-Oh!, Lorcana, One Piece, and more. Also finds cards of those games.",
		Industries:  []module.Industry{module.Games},
		Settings: []module.Setting{
			{Key: "key", Label: "API key", Kind: module.Secret, Required: true, Help: "From your JustTCG dashboard. A shop needs a paid plan, because the free one is only for personal use."},
			{Key: "batch", Label: "Cards per request", Kind: module.Select, Options: []string{"20", "100", "200"}, Default: "100", Help: "Your plan's limit: 20 on Free, 100 on Starter and Professional, and 200 on Enterprise."},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Cards(Source{})
	app.CardPrices(Source{})

	return nil
}

func (Module) Check(ctx context.Context, settings module.Settings) error {
	if currency := store.From(ctx).Currency; currency != "USD" {
		return &module.Problem{Key: "enabled", Message: "JustTCG's prices are in US dollars, and your store uses " + currency + "."}
	}

	_, err := read[[]game](client(settings).Get(ctx, "/games"))
	if refused, ok := errors.AsType[*card.Refused](err); ok {
		return &module.Problem{Key: "key", Message: refused.Message}
	}
	if err != nil {
		return &module.Problem{Key: "key", Message: "JustTCG couldn't be reached to check the key. Try again in a minute."}
	}

	return nil
}

// Source is both a catalog and a price source.
type Source struct{}

type game struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type item struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Game        string    `json:"game"`
	Set         string    `json:"set"`
	SetName     string    `json:"set_name"`
	Number      string    `json:"number"`
	Rarity      string    `json:"rarity"`
	TCGplayerID string    `json:"tcgplayerId"`
	ScryfallID  string    `json:"scryfallId"`
	Variants    []variant `json:"variants"`
}

type variant struct {
	Condition    string   `json:"condition"`
	Printing     string   `json:"printing"`
	Language     string   `json:"language"`
	TCGplayerSKU string   `json:"tcgplayerSkuId"`
	Price        *float64 `json:"price"`
	LastUpdated  int64    `json:"lastUpdated"`
}

func (Source) Games(ctx context.Context) ([]card.Game, error) {
	found, err := games(ctx)

	list := make([]card.Game, len(found))
	for i, g := range found {
		list[i] = card.Game{ID: card.GameID(g.ID), Name: g.Name}
	}

	return list, err
}

func games(ctx context.Context) ([]game, error) {
	return cache.Remember(ctx, "justtcg:games", 24*time.Hour, func(ctx context.Context) ([]game, error) {
		c, err := connect(ctx)
		if err != nil {
			return nil, err
		}

		return read[[]game](c.Get(ctx, "/games"))
	})
}

func (Source) Search(ctx context.Context, query card.Query) ([]card.Card, error) {
	known, err := games(ctx)
	if err != nil {
		return nil, err
	}

	at := slices.IndexFunc(known, func(g game) bool { return card.GameID(g.ID) == query.Game })
	if at < 0 {
		return []card.Card{}, nil
	}

	c, err := connect(ctx)
	if err != nil {
		return nil, err
	}

	filters := url.Values{"game": {known[at].ID}, "limit": {"20"}, "include_null_prices": {"true"}}
	for name, value := range map[string]string{
		"q": strings.TrimSpace(strings.Join([]string{cmp.Or(query.Text, query.Name), query.Set}, " ")), "number": query.Number,
	} {
		if value != "" {
			filters.Set(name, value)
		}
	}

	found, err := read[[]item](c.Get(ctx, "/cards?"+filters.Encode()))

	cards := []card.Card{}
	for _, i := range found {
		cards = append(cards, describe(i, known, cmp.Or(query.Language, "en")))
	}

	return cards, err
}

func (Source) Find(ctx context.Context, sourceID, language string) (card.Card, error) {
	known, err := games(ctx)
	if err != nil {
		return card.Card{}, err
	}

	c, err := connect(ctx)
	if err != nil {
		return card.Card{}, err
	}

	res, err := c.Get(ctx, "/cards?"+url.Values{"cardId": {sourceID}, "include_null_prices": {"true"}}.Encode())
	if err == nil && res.Status == http.StatusNotFound {
		return card.Card{}, card.ErrNotFound
	}

	found, err := read[[]item](res, err)
	if err != nil {
		return card.Card{}, err
	}
	if len(found) == 0 {
		return card.Card{}, card.ErrNotFound
	}

	return describe(found[0], known, cmp.Or(language, "en")), nil
}

func describe(i item, known []game, language string) card.Card {
	c := card.Card{
		Source: id, SourceID: i.ID, SetName: cmp.Or(i.SetName, i.Set), Number: i.Number, Name: i.Name, Rarity: i.Rarity,
		Game: card.Game{ID: card.GameID(i.Game), Name: i.Game}, Language: language, Finishes: []string{}, Refs: refs(i),
	}

	for _, g := range known {
		if card.GameID(g.ID) == c.Game.ID || g.Name == i.Game {
			c.Game = card.Game{ID: card.GameID(g.ID), Name: g.Name}
		}
	}

	for _, v := range i.Variants {
		if v.Printing != "" && v.Condition != "Sealed" && !slices.Contains(c.Finishes, v.Printing) {
			c.Finishes = append(c.Finishes, v.Printing)
		}
	}

	return c
}

func refs(i item) card.Refs {
	return card.Refs{TCGplayer: i.TCGplayerID, Scryfall: i.ScryfallID, JustTCG: i.ID}
}

func (Source) Batch(ctx context.Context) (int, error) {
	settings, err := module.Load(ctx, id)
	if err != nil {
		return 0, err
	}

	size, err := strconv.Atoi(settings["batch"])

	return max(size, 1), err
}

func (Source) Quotes(ctx context.Context, lookups []card.Lookup) ([]card.Quote, error) {
	wanted := []map[string]string{}
	for _, l := range lookups {
		// JustTCG takes one name for each card...
		for _, name := range [][2]string{
			{"cardId", l.Refs.JustTCG}, {"tcgplayerId", l.Refs.TCGplayer}, {"scryfallId", l.Refs.Scryfall}, {"tcgplayerSkuId", l.SKU},
		} {
			if name[1] != "" {
				wanted = append(wanted, map[string]string{name[0]: name[1]})

				break
			}
		}
	}

	if len(wanted) == 0 {
		return nil, nil
	}

	c, err := connect(ctx)
	if err != nil {
		return nil, err
	}

	found, err := read[[]item](c.JSON(wanted).Post(ctx, "/cards"))

	quotes := make([]card.Quote, len(found))
	for i, each := range found {
		quotes[i] = card.Quote{Refs: refs(each), Prices: prices(each)}
	}

	return quotes, err
}

func prices(i item) []card.Price {
	found := []card.Price{}

	for _, v := range i.Variants {
		condition := card.ConditionCode(v.Condition)
		// An old price has no amount, only the last one that was known...
		if v.Price == nil || *v.Price <= 0 || condition == "" {
			continue
		}

		found = append(found, card.Price{
			SKU: v.TCGplayerSKU, Condition: condition, Finish: v.Printing, Language: card.LanguageCode(v.Language),
			Amount: int64(math.Round(*v.Price * 100)), At: time.Unix(v.LastUpdated, 0),
		})
	}

	return found
}

func connect(ctx context.Context) (*httpclient.Client, error) {
	settings, err := module.Load(ctx, id)
	if err != nil {
		return nil, err
	}

	return client(settings), nil
}

func client(settings module.Settings) *httpclient.Client {
	return httpclient.BaseURL(apiURL).Header("X-API-Key", settings["key"]).Header("Accept", "application/json").Timeout(30 * time.Second)
}

func read[T any](res *httpclient.Response, err error) (T, error) {
	var answer struct {
		Data T `json:"data"`
	}

	if err != nil {
		return answer.Data, fmt.Errorf("justtcg: %w", err)
	}

	if res.Failed() {
		return answer.Data, refusal(res)
	}

	if err := json.Unmarshal(res.Body, &answer); err != nil {
		return answer.Data, fmt.Errorf("justtcg: %w", err)
	}

	return answer.Data, nil
}

func refusal(res *httpclient.Response) error {
	var problem struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	_ = json.Unmarshal(res.Body, &problem)

	switch {
	case res.Status == http.StatusUnauthorized || res.Status == http.StatusForbidden:
		return &card.Refused{Message: "JustTCG didn't accept the API key. Check it under Modules."}
	case res.Status == http.StatusTooManyRequests:
		return fmt.Errorf("the limit of your JustTCG plan is used up for now (%s)", cmp.Or(problem.Code, "429"))
	case res.Status >= http.StatusInternalServerError:
		return fmt.Errorf("JustTCG is having trouble (status %d)", res.Status)
	}

	return &card.Refused{Message: "JustTCG refused this: " + cmp.Or(problem.Error, "status "+strconv.Itoa(res.Status))}
}
