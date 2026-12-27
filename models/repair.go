package models

import (
	"encoding/json"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	RepairReceived  = "received"
	RepairEstimated = "estimated"
	RepairWorking   = "working"
	RepairWaiting   = "waiting_for_parts"
	RepairReady     = "ready"
	RepairPickedUp  = "picked_up"
	RepairCanceled  = "canceled"

	RepairLabor = "labor"
	RepairPart  = "part"

	// PaidAtRegister is money that another till took. Slate counts it for the
	// repair and nothing else.
	PaidAtRegister = "register"
	PaidOnline     = "online"
)

// Repair is a customer's device that the store works on.
type Repair struct {
	model.Model

	ID         int64  `json:"id"`
	StoreID    int64  `json:"store_id"`
	Key        string `json:"-"`
	Number     string `json:"number"`
	Token      string `json:"-"`
	CustomerID int64  `json:"customer_id"`
	LocationID int64  `json:"location_id"`
	// UserID took it in, and TechnicianID works on it.
	UserID       *int64 `json:"-"`
	TechnicianID *int64 `json:"technician_id"`
	Status       string `json:"status"`
	Device       string `json:"device"`
	Serial       string `json:"serial"`
	// Belongings came with the device, such as a charger or a case.
	Belongings string `json:"belongings"`
	Problem    string `json:"problem"`
	// Note is for staff only.
	Note string `json:"note"`
	// Findings is what was wrong and what helped, for whoever repairs the next
	// one. It is for staff only.
	Findings string `json:"findings"`
	// TextPhone is the number that the customer wants texts about it on, or empty.
	TextPhone string     `json:"text_phone"`
	DueAt     *time.Time `json:"due_at"`
	Currency  string     `json:"currency"`
	// Deposit is what the customer is asked to pay before the work starts.
	Deposit  int64 `json:"deposit"`
	TaxTotal int64 `json:"tax_total"`
	// TaxesIncluded says that the prices already have the tax in them.
	TaxesIncluded bool `json:"taxes_included"`
	// TaxPending says that the tax couldn't be worked out.
	TaxPending   bool   `json:"tax_pending"`
	TaxProvider  string `json:"-"`
	TaxReference string `json:"-"`
	TaxEstimated bool   `json:"-"`
	// ApprovedTotal is the total that the customer agreed to.
	ApprovedTotal *int64     `json:"approved_total"`
	ApprovedAt    *time.Time `json:"approved_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`

	Items      []RepairItem    `json:"items,omitzero" model:"has_many"`
	Payments   []RepairPayment `json:"payments,omitzero" model:"has_many"`
	Events     []RepairEvent   `json:"events,omitzero" model:"has_many"`
	Customer   *Customer       `json:"customer,omitzero" model:"belongs_to"`
	Location   *Location       `json:"location,omitzero" model:"belongs_to"`
	User       *User           `json:"user,omitzero" model:"belongs_to"`
	Technician *User           `json:"technician,omitzero" model:"belongs_to"`
}

// Subtotal needs the items.
func (r Repair) Subtotal() (sum int64) {
	for _, item := range r.Items {
		sum += item.Price * item.Quantity
	}

	return sum
}

func (r Repair) Total() int64 {
	if r.TaxesIncluded {
		return r.Subtotal()
	}

	return r.Subtotal() + r.TaxTotal
}

// Paid needs the payments.
func (r Repair) Paid() (sum int64) {
	for _, payment := range r.Payments {
		sum += payment.Amount
	}

	return sum
}

// Over reports whether nothing more happens to it.
func (r Repair) Over() bool { return r.Status == RepairPickedUp || r.Status == RepairCanceled }

type RepairItem struct {
	model.Model

	ID       int64  `json:"id"`
	RepairID int64  `json:"-"`
	Kind     string `json:"kind"`
	// VariantID is the part in stock that this uses, or nil.
	VariantID *int64 `json:"variant_id"`
	Title     string `json:"title"`
	Quantity  int64  `json:"quantity"`
	Price     int64  `json:"price"`
	Taxable   bool   `json:"taxable"`
	Tax       int64  `json:"tax"`
	// Taxes is the tax by jurisdiction, for the order that it is paid with.
	Taxes     db.JSON[json.RawMessage] `json:"-"`
	Position  int                      `json:"-"`
	CreatedAt time.Time                `json:"-"`
	UpdatedAt time.Time                `json:"-"`
}

// RepairPayment is money for a repair, or below zero when it went back.
type RepairPayment struct {
	model.Model

	ID        int64     `json:"id"`
	RepairID  int64     `json:"-"`
	OrderID   *int64    `json:"order_id"`
	UserID    *int64    `json:"-"`
	Method    string    `json:"method"`
	Amount    int64     `json:"amount"`
	Note      string    `json:"note"`
	Key       string    `json:"-"`
	PaidAt    time.Time `json:"paid_at"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// RepairEvent is a line in the history that staff see.
type RepairEvent struct {
	model.Model

	ID        int64     `json:"id"`
	RepairID  int64     `json:"-"`
	UserID    *int64    `json:"-"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"-"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}
