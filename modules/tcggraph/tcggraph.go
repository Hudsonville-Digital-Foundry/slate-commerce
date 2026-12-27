// Package tcggraph recognizes trading cards in photos with TCGGraph.
//
// Its terms let a store keep what a scan says, but not pass its data on in bulk.
package tcggraph

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

const (
	id     = "tcggraph"
	apiURL = "https://api.tcggraph.com/v1"
)

// The games that it recognizes, by its own names for them.
var games = []struct {
	slug string
	card.Game
}{
	{"magic-the-gathering", card.Game{ID: "magic", Name: "Magic: The Gathering"}},
	{"pokemon", card.Game{ID: "pokemon", Name: "Pokémon"}},
	{"yugioh", card.Game{ID: "yugioh", Name: "Yu-Gi-Oh!"}},
	{"disney-lorcana", card.Game{ID: "lorcana", Name: "Disney Lorcana"}},
	{"one-piece", card.Game{ID: "one-piece", Name: "One Piece Card Game"}},
	{"star-wars-unlimited", card.Game{ID: "star-wars-unlimited", Name: "Star Wars: Unlimited"}},
	{"digimon", card.Game{ID: "digimon", Name: "Digimon Card Game"}},
	{"grand-archive", card.Game{ID: "grand-archive", Name: "Grand Archive"}},
	{"dragon-ball-super", card.Game{ID: "dragon-ball-super", Name: "Dragon Ball Super"}},
}

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          id,
		Name:        "TCGGraph card scanner",
		Description: "Recognizes trading cards from your camera or a sheet-fed scanner, so you don't type their names. Knows Magic, Pokémon, Yu-Gi-Oh!, Lorcana, One Piece, and more.",
		Industries:  []module.Industry{module.Games},
		Settings: []module.Setting{
			{Key: "key", Label: "API key", Kind: module.Secret, Required: true, Help: "From your account at tcggraph.com. TCGGraph charges for each card it recognizes, and photos of your cards are sent to them."},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.CardRecognizer(Recognizer{})

	return nil
}

// Check asks for a card, because a scan would cost money.
func (Module) Check(ctx context.Context, settings module.Settings) error {
	res, err := client(settings).Get(ctx, "/cards?game=pokemon&limit=1")
	if err != nil || res.Status >= http.StatusInternalServerError {
		return &module.Problem{Key: "key", Message: "TCGGraph couldn't be reached to check the key. Try again in a minute."}
	}

	if res.Status == http.StatusUnauthorized || res.Status == http.StatusForbidden {
		return &module.Problem{Key: "key", Message: refusal(res).Error()}
	}

	return nil
}

type Recognizer struct{}

func (Recognizer) Games(context.Context) ([]card.Game, error) {
	known := make([]card.Game, len(games))
	for i, g := range games {
		known[i] = g.Game
	}

	return known, nil
}

type answer struct {
	Matches []struct {
		PrintingResolved bool    `json:"printingResolved"`
		Card             found   `json:"card"`
		Alternatives     []found `json:"alternatives"`
		Slab             *slab   `json:"slab"`
		InSlab           bool    `json:"inSlab"`
	} `json:"matches"`
	Unresolved []struct {
		Reason string `json:"reason"`
	} `json:"unresolved"`
}

type found struct {
	ID              string `json:"id"`
	CardID          string `json:"cardId"`
	Game            string `json:"game"`
	Language        string `json:"language"`
	Name            string `json:"name"`
	Set             set    `json:"set"`
	CollectorNumber text   `json:"collectorNumber"`
	Rarity          string `json:"rarity"`
	Images          struct {
		Normal string `json:"normal"`
		Small  string `json:"small"`
	} `json:"images"`
	Printings []struct {
		Key         string `json:"key"`
		Label       string `json:"label"`
		ExternalIDs struct {
			TCGplayer int64 `json:"tcgplayerId"`
		} `json:"externalIds"`
	} `json:"printings"`
}

type slab struct {
	Grader     string `json:"grader"`
	Grade      text   `json:"grade"`
	CertNumber text   `json:"certNumber"`
}

type set struct {
	Code string
	Name string
}

// UnmarshalJSON also reads a set that is only a name.
func (s *set) UnmarshalJSON(data []byte) error {
	if json.Unmarshal(data, &s.Name) == nil {
		return nil
	}

	var full struct{ Code, Name string }
	err := json.Unmarshal(data, &full)
	*s = set(full)

	return err
}

// text is a string that may be written as a number.
type text string

func (t *text) UnmarshalJSON(data []byte) error {
	if string(data) != "null" {
		*t = text(strings.Trim(string(data), `"`))
	}

	return nil
}

func (Recognizer) Recognize(ctx context.Context, photo []byte, game string) (card.Sighting, error) {
	settings, err := module.Load(ctx, id)
	if err != nil {
		return card.Sighting{}, err
	}

	question := map[string]any{"image": base64.StdEncoding.EncodeToString(photo)}
	for _, g := range games {
		if g.ID == game {
			question["games"] = []string{g.slug}
		}
	}

	res, err := client(settings).JSON(question).Post(ctx, "/scan")
	if err != nil {
		return card.Sighting{}, fmt.Errorf("tcggraph: %w", err)
	}
	if res.Failed() {
		return card.Sighting{}, refusal(res)
	}

	var a answer
	if err := json.Unmarshal(res.Body, &a); err != nil {
		return card.Sighting{}, fmt.Errorf("tcggraph: %w", err)
	}

	return describe(a), nil
}

var reasons = map[string]string{
	"blurred":        "The photo is blurry. Hold the card still, or find it by name.",
	"glare":          "There is too much glare on the card. Tilt it a little, or find it by name.",
	"cropped":        "Part of the card is outside the photo. Scan it again, or find it by name.",
	"occluded":       "Something covers part of the card. Scan it again, or find it by name.",
	"ambiguous":      "Several printings look like this one. Find the right one by name.",
	"not_in_catalog": "The scanner doesn't know this card. Find it by name.",
}

func describe(a answer) card.Sighting {
	if len(a.Matches) == 0 {
		reason := ""
		if len(a.Unresolved) > 0 {
			reason = a.Unresolved[0].Reason
		}

		return card.Sighting{Problem: cmp.Or(reasons[reason], "No card was recognized. Scan it again, or find it by name.")}
	}

	match := a.Matches[0]
	seen := card.Sighting{Card: new(cardOf(match.Card)), Sure: match.PrintingResolved}

	for _, other := range match.Alternatives {
		seen.Others = append(seen.Others, cardOf(other))
	}

	switch {
	case match.Slab != nil:
		seen.Slab = &card.Slab{Grader: match.Slab.Grader, Grade: string(match.Slab.Grade), CertNumber: string(match.Slab.CertNumber)}
	case match.InSlab:
		seen.Slab = &card.Slab{}
	}

	return seen
}

// What TCGGraph calls the finishes that every catalog has. The others keep
// their own names.
var finishes = map[string]string{
	"normal": card.Normal, "nonfoil": card.Normal, "foil": "Foil", "etched": "Foil Etched", "holo": "Holofoil", "reverse-holo": "Reverse Holofoil",
}

func cardOf(f found) card.Card {
	c := card.Card{
		Source: id, SourceID: cmp.Or(f.ID, f.CardID), Game: card.Game{ID: card.GameID(f.Game), Name: f.Game}, SetCode: strings.ToUpper(f.Set.Code),
		SetName: f.Set.Name, Number: string(f.CollectorNumber), Name: f.Name, Rarity: f.Rarity, Language: card.LanguageCode(f.Language),
		Finishes: []string{}, ImageURL: cmp.Or(f.Images.Normal, f.Images.Small),
	}

	for _, g := range games {
		if g.ID == c.Game.ID {
			c.Game = g.Game
		}
	}

	for _, p := range f.Printings {
		if finish := cmp.Or(finishes[p.Key], p.Label, p.Key); finish != "" && !slices.Contains(c.Finishes, finish) {
			c.Finishes = append(c.Finishes, finish)
		}
		if p.ExternalIDs.TCGplayer != 0 && c.Refs.TCGplayer == "" {
			c.Refs.TCGplayer = strconv.FormatInt(p.ExternalIDs.TCGplayer, 10)
		}
	}

	return c
}

func client(settings module.Settings) *httpclient.Client {
	return httpclient.BaseURL(apiURL).Header("Authorization", "Bearer "+settings["key"]).Header("Accept", "application/json").Timeout(30 * time.Second)
}

func refusal(res *httpclient.Response) error {
	var problem struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Details struct {
				Limit string `json:"limit"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(res.Body, &problem)

	refused := func(message string) error { return &card.Refused{Message: message} }

	switch {
	case res.Status == http.StatusUnauthorized:
		return refused("TCGGraph didn't accept the API key. Check it under Modules.")
	case res.Status == http.StatusPaymentRequired:
		return refused("Your TCGGraph account has no plan or balance left. Top it up at tcggraph.com, then go on.")
	case res.Status == http.StatusTooManyRequests && (problem.Error.Code == "scan_hard_cap" || problem.Error.Details.Limit == "monthly_allowance"):
		return refused("The scans of your TCGGraph plan are used up for this month.")
	case res.Status == http.StatusTooManyRequests:
		return errors.New("tcggraph: too many scans in a minute")
	case res.Status >= http.StatusInternalServerError:
		return fmt.Errorf("tcggraph: status %d", res.Status)
	}

	return refused("TCGGraph refused this: " + cmp.Or(problem.Error.Message, "status "+strconv.Itoa(res.Status)))
}
