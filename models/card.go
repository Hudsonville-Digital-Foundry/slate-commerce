package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Card says which printing of a trading card a product is. The product's
// variants are its copies, by condition and finish.
type Card struct {
	model.Model

	ID        int64  `json:"id"`
	ProductID int64  `json:"product_id"`
	Game      string `json:"game"`
	GameName  string `json:"game_name"`
	SetCode   string `json:"set_code"`
	SetName   string `json:"set_name"`
	Number    string `json:"number"`
	Name      string `json:"name"`
	Rarity    string `json:"rarity"`
	Language  string `json:"language"`
	// Source is the module that knows the card, or one of the constants below.
	Source   string `json:"source"`
	SourceID string `json:"source_id"`
	// MatchKey finds the card when another catalog describes it.
	MatchKey    string `json:"-"`
	TCGplayerID string `json:"-" db:"tcgplayer_id"`
	ScryfallID  string `json:"-"`
	JustTCGID   string `json:"-" db:"justtcg_id"`
	// PriceCheckedAt is when Slate last asked for market prices.
	PriceCheckedAt *time.Time `json:"-"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"-"`

	Product *Product `json:"product,omitzero" model:"belongs_to"`
}

const (
	// CardByHand is the source of cards that someone typed in.
	CardByHand = "manual"
	// CardFromFile is the source of cards from an import.
	CardFromFile = "import"
)

// CardVariant says which copies of a card a variant is. A graded copy has a
// variant to itself, and no condition.
type CardVariant struct {
	model.Model

	ID        int64 `json:"id"`
	CardID    int64 `json:"card_id"`
	VariantID int64 `json:"variant_id"`
	// Condition is one of the codes in package card, or empty when graded.
	Condition  string `json:"condition"`
	Finish     string `json:"finish"`
	Grader     string `json:"grader"`
	Grade      string `json:"grade"`
	CertNumber string `json:"cert_number"`
	// TCGplayerSKU is TCGplayer's number for this condition and finish.
	TCGplayerSKU string `json:"-" db:"tcgplayer_sku"`

	// MarketPrice comes from a price source whose terms don't let Slate pass it
	// on, so only staff may see it.
	MarketPrice    *int64     `json:"market_price"`
	MarketPricedAt *time.Time `json:"market_priced_at"`
	FollowsMarket  bool       `json:"follows_market"`
	// AppliedPrice is the price that following the market last set. When the
	// variant has another one, somebody changed it.
	AppliedPrice *int64 `json:"-"`
	// ProposedPrice waits for staff, because it is far from the current price.
	ProposedPrice *int64 `json:"proposed_price"`
	// Stale means that the pricing rules changed since the price was worked out.
	Stale     bool      `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"-"`

	Card    *Card    `json:"card,omitzero" model:"belongs_to"`
	Variant *Variant `json:"variant,omitzero" model:"belongs_to"`
}

const (
	RoundExact    = "exact"
	RoundQuarters = "quarters"
	RoundHalves   = "halves"
	RoundWhole    = "whole"
	RoundNines    = "nines"
)

// CardPricing is one row, made by the migration. The percentages are of the
// market price, except for the conditions.
type CardPricing struct {
	model.Model

	ID           int64  `json:"-"`
	Percent      int64  `json:"percent"`
	MinimumPrice int64  `json:"minimum_price"`
	Rounding     string `json:"rounding"`
	// CashPercent and CreditPercent are what the store pays for cards that none
	// of the OfferRules is about.
	CashPercent   int64                `json:"cash_percent"`
	CreditPercent int64                `json:"credit_percent"`
	OfferRules    db.JSON[[]OfferRule] `json:"offer_rules"`
	// These estimate a condition that has no market price of its own, as
	// percentages of Near Mint.
	LightlyPlayedPercent    int64 `json:"lightly_played_percent"`
	ModeratelyPlayedPercent int64 `json:"moderately_played_percent"`
	HeavilyPlayedPercent    int64 `json:"heavily_played_percent"`
	DamagedPercent          int64 `json:"damaged_percent"`
	// HoldPercent is how far a price may move by itself.
	HoldPercent int64 `json:"hold_percent"`
	// Problem is why the last prices couldn't be read, or empty.
	Problem     string     `json:"problem"`
	PausedUntil *time.Time `json:"-"`
	CreatedAt   time.Time  `json:"-"`
	UpdatedAt   time.Time  `json:"-"`
}

// OfferRule says what the store pays for some cards. The first rule that a card
// meets counts, and what is left empty holds for any card.
type OfferRule struct {
	Game      string `json:"game"`
	Rarity    string `json:"rarity"`
	Condition string `json:"condition"`
	// From and Below are market prices. From is part of the range and Below isn't.
	From  *int64 `json:"from"`
	Below *int64 `json:"below"`
	// InStock is how many copies of the card the store has at least, in any
	// condition.
	InStock int64 `json:"in_stock"`
	// Both are 0 for cards that the store doesn't buy.
	CashPercent   int64 `json:"cash_percent"`
	CreditPercent int64 `json:"credit_percent"`
}

func (CardPricing) TableName() string { return "card_pricing" }
