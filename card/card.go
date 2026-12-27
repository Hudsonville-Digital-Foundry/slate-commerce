// Package card is the contract between Slate and the modules that know trading
// cards and what they sell for.
package card

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ErrNotFound means that a catalog doesn't have a card anymore.
var ErrNotFound = errors.New("the card catalog doesn't have this card")

// Refused is a clear no from a catalog or a price source, which repeating the
// call won't change. Any other error means that it couldn't be reached.
type Refused struct {
	// Message tells staff why.
	Message string
}

func (r *Refused) Error() string { return r.Message }

type Game struct {
	// ID is stored with cards, such as magic. The same game has the same ID in
	// every catalog, so make it with GameID.
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Card is one printing of a card in one language.
type Card struct {
	// Source is the module that knows the card, and SourceID its name for it.
	Source   string `json:"source"`
	SourceID string `json:"source_id"`

	Game     Game   `json:"game"`
	SetCode  string `json:"set_code"`
	SetName  string `json:"set_name"`
	Number   string `json:"number"`
	Name     string `json:"name"`
	Rarity   string `json:"rarity"`
	Language string `json:"language"`
	// Finishes are the ones that it was printed in, such as Normal and Foil.
	Finishes []string `json:"finishes"`
	ImageURL string   `json:"image_url"`

	Refs Refs `json:"refs"`
}

// Refs are what other systems call a card, to look up its price by.
type Refs struct {
	TCGplayer string `json:"tcgplayer"`
	Scryfall  string `json:"scryfall"`
	JustTCG   string `json:"justtcg"`
}

type Query struct {
	Game string
	// Text is what staff typed, and Name the exact name when something knows it.
	Text     string
	Name     string
	Set      string
	Number   string
	Language string
}

// Catalog finds cards.
type Catalog interface {
	Games(ctx context.Context) ([]Game, error)
	// Search returns the best matches. They may lack details that Find has, such
	// as the finishes.
	Search(ctx context.Context, query Query) ([]Card, error)
	Find(ctx context.Context, sourceID, language string) (Card, error)
}

// Recognizer tells from a photo which card is in it.
type Recognizer interface {
	Games(ctx context.Context) ([]Game, error)
	// Recognize looks for a card of the game, or of any game when it is empty.
	Recognize(ctx context.Context, photo []byte, game string) (Sighting, error)
}

// Sighting is what a recognizer made of a photo.
type Sighting struct {
	// Card is nil when there is no card that it dares to name. Its Source is the
	// recognizer.
	Card *Card
	// Sure says that no other printing looks the same.
	Sure   bool
	Others []Card
	Slab   *Slab
	// Problem tells staff why there is no card.
	Problem string
}

// Slab is what the label of a graded card says. What couldn't be read is empty.
type Slab struct {
	Grader     string
	Grade      string
	CertNumber string
}

// Lookup asks for the prices of a card by the names that are known. Without a
// name for the card, SKU is TCGplayer's number for one condition and finish.
type Lookup struct {
	Refs Refs
	SKU  string
}

// Quote is what a card sells for in each condition and finish. Refs has the
// names that the price source knows it by.
type Quote struct {
	Refs   Refs
	Prices []Price
}

type Price struct {
	SKU       string
	Condition string
	Finish    string
	// Language is a code, such as en.
	Language string
	// Amount is in cents.
	Amount int64
	// At is when the source last saw this price.
	At time.Time
}

// Pricer knows what cards sell for, in US dollars.
type Pricer interface {
	// Quotes answers in any order and leaves out cards that it doesn't know.
	Quotes(ctx context.Context, lookups []Lookup) ([]Quote, error)
	// Batch is how many cards one call of Quotes may ask for.
	Batch(ctx context.Context) (int, error)
}

// Condition is how worn a card is. The code is stored, and shoppers see the name.
type Condition struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

const (
	NearMint         = "nm"
	LightlyPlayed    = "lp"
	ModeratelyPlayed = "mp"
	HeavilyPlayed    = "hp"
	Damaged          = "dmg"
)

// Conditions go from best to worst.
var Conditions = []Condition{
	{NearMint, "Near Mint"},
	{LightlyPlayed, "Lightly Played"},
	{ModeratelyPlayed, "Moderately Played"},
	{HeavilyPlayed, "Heavily Played"},
	{Damaged, "Damaged"},
}

// ConditionName is empty for a code that doesn't exist.
func ConditionName(code string) string {
	i := slices.IndexFunc(Conditions, func(c Condition) bool { return c.Code == code })
	if i < 0 {
		return ""
	}

	return Conditions[i].Name
}

// ConditionCode reads a name or a code, and is empty for anything else.
func ConditionCode(text string) string {
	text = strings.TrimSpace(text)

	i := slices.IndexFunc(Conditions, func(c Condition) bool {
		return strings.EqualFold(c.Name, text) || strings.EqualFold(c.Code, text)
	})
	if i < 0 {
		return ""
	}

	return Conditions[i].Code
}

// SplitCondition takes apart what TCGplayer writes as one, such as Lightly
// Played Holofoil or Near Mint Foil - Japanese.
func SplitCondition(text string) (condition, finish, language string) {
	if before, after, ok := strings.Cut(text, " - "); ok && LanguageCode(after) != "" {
		text, language = before, after
	}

	if condition = ConditionCode(text); condition != "" {
		return condition, Normal, language
	}

	for _, c := range Conditions {
		if len(text) > len(c.Name) && strings.EqualFold(text[:len(c.Name)], c.Name) && text[len(c.Name)] == ' ' {
			return c.Code, strings.TrimSpace(text[len(c.Name):]), language
		}
	}

	return "", "", language
}

type Language struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

var Languages = []Language{
	{"en", "English"},
	{"ja", "Japanese"},
	{"de", "German"},
	{"fr", "French"},
	{"it", "Italian"},
	{"es", "Spanish"},
	{"pt", "Portuguese"},
	{"ko", "Korean"},
	{"ru", "Russian"},
	{"zhs", "Chinese (S)"},
	{"zht", "Chinese (T)"},
}

// LanguageName returns the code itself when it doesn't know it.
func LanguageName(code string) string {
	for _, l := range Languages {
		if l.Code == code {
			return l.Name
		}
	}

	return code
}

// LanguageCode reads a name or a code. Nothing means English, and it is empty
// for a language that Slate doesn't know.
func LanguageCode(text string) string {
	if text = strings.TrimSpace(text); text == "" {
		return "en"
	}

	for _, l := range Languages {
		if strings.EqualFold(l.Name, text) || strings.EqualFold(l.Code, text) {
			return l.Code
		}
	}

	return ""
}

const Normal = "Normal"

var unsafe = regexp.MustCompile(`[^a-z0-9]+`)

func slug(text string) string {
	text = strings.NewReplacer("é", "e", "'", "", "’", "").Replace(strings.ToLower(text))

	return strings.Trim(unsafe.ReplaceAllString(text, "-"), "-")
}

// The names that systems give the same game, by Slate's own.
var aliases = map[string][]string{
	"magic":           {"magic-the-gathering", "mtg"},
	"pokemon":         {"pokemon-tcg"},
	"yugioh":          {"yu-gi-oh", "yu-gi-oh-tcg"},
	"lorcana":         {"disney-lorcana", "lorcana-tcg"},
	"one-piece":       {"one-piece-card-game"},
	"digimon":         {"digimon-card-game"},
	"flesh-and-blood": {"flesh-and-blood-tcg", "flesh-blood-tcg"},
}

// GameID turns the name of a game into the ID that all catalogs share.
func GameID(name string) string {
	id := slug(name)

	for game, others := range aliases {
		if slices.Contains(others, id) {
			return game
		}
	}

	return id
}

var (
	inBrackets = regexp.MustCompile(`\s*[(\[].*$`)
	// TCGplayer writes some cards as Charizard - 4/102.
	trailingNumber = regexp.MustCompile(`\s+-\s+\S*\d\S*$`)
)

// SameNumber compares numbers that one catalog writes as 4 and another as 004/102.
func SameNumber(a, b string) bool { return plainNumber(a) == plainNumber(b) }

func plainNumber(number string) string {
	number, _, _ = strings.Cut(number, "/")

	return strings.TrimLeft(strings.ToLower(strings.TrimSpace(number)), "0")
}

// SameSet compares sets by their code or name.
func (c Card) SameSet(other Card) bool {
	name := func(c Card) string { return slug(inBrackets.ReplaceAllString(c.SetName, "")) }

	return c.SetCode != "" && strings.EqualFold(c.SetCode, other.SetCode) || name(c) != "" && name(c) == name(other)
}

// Key is the same for a card in catalogs that write its number and set
// differently. It is empty for a card without a number, whose name alone
// doesn't say which printing it is.
func (c Card) Key() string {
	number := plainNumber(c.Number)
	if number == "" {
		return ""
	}

	name := trailingNumber.ReplaceAllString(inBrackets.ReplaceAllString(c.Name, ""), "")

	return strings.Join([]string{c.Game.ID, slug(inBrackets.ReplaceAllString(c.SetName, "")), number, slug(name), c.Language}, "|")
}
