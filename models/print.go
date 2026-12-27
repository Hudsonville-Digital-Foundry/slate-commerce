package models

import (
	"time"

	"go.laravel.com/model"
)

const (
	// PrintHeld waits for staff, because the shopper asked for something special.
	PrintHeld = "held"
	// PrintWaiting waits until Slate has added it to the print queue.
	PrintWaiting = "waiting"
	PrintQueued  = "queued"
	PrintPrinted = "printed"
	// PrintFailed needs a person. Problem says why.
	PrintFailed = "failed"
	// PrintCanceling waits until Slate has taken it out of the print queue.
	PrintCanceling = "canceling"
	PrintCanceled  = "canceled"
)

// PrintFile says what makes a variant, or a part of it: a sliced file in
// Bambuddy, or a SKU in Printago. A variant with several of them needs them all.
type PrintFile struct {
	model.Model

	ID        int64 `json:"id"`
	VariantID int64 `json:"variant_id"`
	// Service is the module that prints it. In Printago, FileName is the SKU, and
	// there is no file or plate.
	Service string `json:"service"`
	// FileID and Plate are the print server's. Plate is zero for a file with only
	// one.
	FileID    int64  `json:"file_id"`
	FileName  string `json:"file_name"`
	Plate     int64  `json:"plate"`
	PlateName string `json:"plate_name"`
	// Printer is the model that the file was sliced for, or empty.
	Printer string `json:"printer"`
	// Makes is how many pieces one print makes, and Needs how many go into one
	// unit of the variant.
	Makes     int64     `json:"makes"`
	Needs     int64     `json:"needs"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	Variant *Variant `json:"variant,omitzero" model:"belongs_to"`
}

// Prints is how often to print the file for a number of units.
func (f PrintFile) Prints(units int64) int64 {
	return (units*f.Needs + f.Makes - 1) / f.Makes
}

// PrintJob is the prints of one file for a line of an order.
type PrintJob struct {
	model.Model

	ID          int64  `json:"id"`
	OrderID     int64  `json:"order_id"`
	OrderItemID int64  `json:"order_item_id"`
	PrintFileID *int64 `json:"-"`
	Service     string `json:"service"`
	// Ref is what the print server knows the prints by. BatchID is what Bambuddy
	// calls them itself, and RemoteOrder and RemoteItem what Printago does.
	Ref         string `json:"-"`
	BatchID     *int64 `json:"-"`
	RemoteOrder string `json:"-"`
	RemoteItem  string `json:"-"`
	Status      string `json:"status"`
	Problem     string `json:"problem"`
	// FileName, Plate and PlateName are as they were when it was printed.
	FileID    int64  `json:"-"`
	FileName  string `json:"file_name"`
	Plate     int64  `json:"plate"`
	PlateName string `json:"plate_name"`
	Printer   string `json:"printer"`
	Prints    int64  `json:"prints"`
	// Earlier is how many of the prints came from batches that ended before all
	// was done. Printed counts them too.
	Earlier int64 `json:"-"`
	// Printing and Printed are how many of the prints are on a printer and done.
	Printing  int64     `json:"printing"`
	Printed   int64     `json:"printed"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Order     *Order     `json:"-" model:"belongs_to"`
	OrderItem *OrderItem `json:"-" model:"belongs_to"`
}
