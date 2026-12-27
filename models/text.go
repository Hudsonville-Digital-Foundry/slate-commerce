package models

import (
	"time"

	"go.laravel.com/model"
)

const (
	// The kinds of texts. The first four answer someone, so they go out at any
	// time of the day.
	TextInvite   = "invite"
	TextJoined   = "joined"
	TextStopped  = "stopped"
	TextHelp     = "help"
	TextBirthday = "birthday"
	TextReward   = "reward"
	TextNews     = "campaign"

	// These aren't marketing. They go to whoever asked for them, at any time.
	TextOrder  = "order"
	TextRepair = "repair"
	TextCode   = "code"

	// ConsentMarketing and ConsentUpdates are what someone agreed to.
	ConsentMarketing = "marketing"
	ConsentUpdates   = "updates"

	TextWaiting = "waiting"
	// TextSending is being handed to the text service.
	TextSending = "sending"
	TextSent    = "sent"
	// TextSkipped was no longer wanted when its time came.
	TextSkipped = "skipped"
	TextFailed  = "failed"
)

// TextSettings are those of one store.
type TextSettings struct {
	model.Model

	ID      int64 `json:"-"`
	StoreID int64 `json:"-" db:",default"`
	// Number is what the store texts from. It is empty for the first store, whose
	// number is in the settings of the text service.
	Number string `json:"number"`
	// Keyword is what people text to the store to get texts.
	Keyword string `json:"keyword"`
	// ConsentText is what people agree to when they text the keyword. The store
	// shows it wherever it shows the keyword.
	ConsentText string `json:"consent_text"`
	TimeZone    string `json:"time_zone"`
	FromHour    int    `json:"from_hour"`
	UntilHour   int    `json:"until_hour"`
	// BirthdaySince and RewardSince are when these texts were switched on, or
	// nil while they are off.
	BirthdaySince *time.Time `json:"birthday_since"`
	BirthdayText  string     `json:"birthday_text"`
	RewardSince   *time.Time `json:"reward_since"`
	RewardText    string     `json:"reward_text"`
	// UpdatesNumber is a second number for texts that aren't marketing, or empty.
	// Someone who stops the marketing still gets those then.
	UpdatesNumber string    `json:"updates_number"`
	OrderUpdates  bool      `json:"order_updates"`
	RepairUpdates bool      `json:"repair_updates"`
	CreatedAt     time.Time `json:"-"`
	UpdatedAt     time.Time `json:"-"`
}

func (TextSettings) TableName() string { return "text_settings" }

// TextSubscription is a phone number whose owner was asked about texts. Only a
// text from the phone itself grants it, because anyone can type any number.
type TextSubscription struct {
	model.Model

	ID         int64
	StoreID    int64 `db:",default"`
	Phone      string
	Granted    bool
	CustomerID *int64
	// InvitedCustomerID is who entered the number in their account. It becomes
	// CustomerID when the phone answers.
	InvitedCustomerID *int64
	Invites           int64
	InvitedAt         *time.Time
	JoinedAt          *time.Time
	StoppedAt         *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time

	Customer *Customer `model:"belongs_to"`
}

// TextConsent is proof of when someone agreed to texts or stopped them.
type TextConsent struct {
	model.Model

	ID        int64
	StoreID   int64 `db:",default"`
	Phone     string
	Kind      string `db:",default"`
	Granted   bool
	Source    string
	Wording   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TextStop is a number that gets no texts about orders and repairs, and no
// codes, because its owner sent STOP to the number that these come from.
type TextStop struct {
	model.Model

	ID        int64
	StoreID   int64
	Phone     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TextAgreement is that someone wants texts about an order or a repair.
type TextAgreement struct {
	Phone string
	// Wording is what they agreed to, and Source where.
	Wording string
	Source  string
}

// Consent is the proof of it.
func (a TextAgreement) Consent(storeID int64) *TextConsent {
	return &TextConsent{StoreID: storeID, Phone: a.Phone, Kind: ConsentUpdates, Granted: true, Source: a.Source, Wording: a.Wording}
}

// PhoneCode is a code that was texted to a phone, to find out whether its owner
// is who they say.
type PhoneCode struct {
	model.Model

	ID int64
	// Owner says whose code this is and what for. Each has one at a time.
	Owner     string
	Phone     string
	Hash      string
	Attempts  int
	ExpiresAt time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (PhoneCode) TableName() string { return "text_codes" }

// TextCampaign is a text that goes to many people once. Its status is one of
// those of a MarketingCampaign.
type TextCampaign struct {
	model.Model

	ID                 int64      `json:"id"`
	StoreID            int64      `json:"-" db:",default"`
	Name               string     `json:"name"`
	Body               string     `json:"body"`
	MarketingSegmentID *int64     `json:"marketing_segment_id"`
	Status             string     `json:"status"`
	Problem            string     `json:"problem"`
	ScheduledAt        *time.Time `json:"scheduled_at"`
	StartedAt          *time.Time `json:"started_at"`
	FinishedAt         *time.Time `json:"finished_at"`
	Recipients         int64      `json:"recipients"`
	CreatedAt          time.Time  `json:"-"`
	UpdatedAt          time.Time  `json:"-"`
}

// TextMessage is one text to one number.
type TextMessage struct {
	model.Model

	ID      int64 `json:"id"`
	StoreID int64 `json:"-" db:",default"`
	// Key makes planning the same text again do nothing.
	Key            string `json:"-"`
	Phone          string `json:"phone"`
	Kind           string `json:"kind"`
	Body           string `json:"body"`
	TextCampaignID *int64 `json:"-"`
	// Updates says that it goes out from the number for texts that aren't
	// marketing.
	Updates       bool       `json:"-"`
	Status        string     `json:"status"`
	Reason        string     `json:"reason"`
	NextAttemptAt time.Time  `json:"-"`
	ExpiresAt     time.Time  `json:"-"`
	SentAt        *time.Time `json:"sent_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"-"`
}

// TextReply is what someone texted to the store.
type TextReply struct {
	model.Model

	ID        int64     `json:"id"`
	StoreID   int64     `json:"-" db:",default"`
	Provider  string    `json:"-"`
	Ref       string    `json:"-"`
	Phone     string    `json:"phone"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"-"`
}
