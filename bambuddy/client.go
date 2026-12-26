// Package bambuddy talks to Bambuddy, which looks after the print queue of Bambu
// Lab printers. It only knows Bambuddy, so that a module can stay small.
package bambuddy

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

const (
	// source is what Bambuddy knows Slate by.
	source = "slate"
	// Bambuddy takes no more prints than this in one batch.
	most = 999
)

type Client struct {
	Address, Key string
}

// Error is something that a person has to correct, such as a file that is gone.
// Any other error may go away by itself.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

// Missing reports whether Bambuddy doesn't have what it was asked for.
func Missing(err error) bool {
	problem, ok := errors.AsType[*Error](err)

	return ok && problem.Status == http.StatusNotFound
}

// AccessError means that the key is wrong or may not do this.
type AccessError struct{ Reason string }

func (e *AccessError) Error() string {
	return strings.TrimSpace("Bambuddy didn't accept the API key. " + e.Reason)
}

// ErrStranger means that something else than Bambuddy answered.
var ErrStranger = errors.New("something answered at Bambuddy's address, but it doesn't look like Bambuddy")

// MovedError means that the address sends its visitors to another one.
type MovedError struct{ To string }

func (e *MovedError) Error() string { return "Bambuddy's address leads to " + e.To }

type File struct {
	ID   int64  `json:"id"`
	Name string `json:"filename"`
	Type string `json:"file_type"`
	// Printer is the model that the file was sliced for, or empty.
	Printer string `json:"sliced_for_model"`
	Seconds int64  `json:"print_time_seconds"`

	Metadata struct {
		Printer string `json:"sliced_for_model"`
	} `json:"metadata"`
}

// Sliced reports whether a printer can print the file.
func (f File) Sliced() bool { return strings.Contains(strings.ToLower(f.Type), "gcode") }

type Plate struct {
	Index     int64  `json:"index"`
	Name      string `json:"name"`
	Seconds   int64  `json:"print_time_seconds"`
	Filaments []struct {
		Type  string `json:"type"`
		Color string `json:"color"`
	} `json:"filaments"`
}

// Batch is a number of prints of one plate, and how far they are.
type Batch struct {
	ID        int64  `json:"id"`
	Status    string `json:"status"`
	Ref       string `json:"external_ref"`
	Pending   int64  `json:"pending_count"`
	Printing  int64  `json:"printing_count"`
	Completed int64  `json:"completed_count"`
	Failed    int64  `json:"failed_count"`
	Canceled  int64  `json:"cancelled_count"`
	Skipped   int64  `json:"skipped_count"`
	// Remaining is how many prints still have to be added to the queue, such as
	// those that failed.
	Remaining int64 `json:"remaining_count"`
}

// Started reports whether any print was ever added to the queue for it.
func (b Batch) Started() bool {
	return b.Pending+b.Printing+b.Completed+b.Failed+b.Canceled+b.Skipped > 0
}

// Ended reports whether someone canceled it, so that it takes no prints anymore.
func (b Batch) Ended() bool { return b.Status == "cancelled" }

// Order is prints to make. Ref names them, so that asking again doesn't print
// anything twice.
type Order struct {
	Ref     string
	Name    string
	Label   string
	FileID  int64
	Plate   int64 // Zero for a file with one plate.
	Printer string
	Prints  int64
	// Hold leaves the prints in the queue until someone starts them.
	Hold bool
}

func (o Order) plate() *int64 {
	if o.Plate == 0 {
		return nil
	}

	return &o.Plate
}

// Version is the version of Bambuddy, such as 1.4.1.
func (c Client) Version(ctx context.Context) (string, error) {
	found, err := send[struct {
		Version string `json:"version"`
	}](ctx, c, http.MethodGet, "/updates/version", nil)
	if err == nil && found.Version == "" {
		err = ErrStranger
	}

	return found.Version, err
}

// CheckAccess finds out whether the key may read and add to the queue, without
// adding anything.
func (c Client) CheckAccess(ctx context.Context) error {
	if _, err := c.Find(ctx, "none"); err != nil {
		return err
	}

	// Bambuddy looks at the key before it notices that there is no such batch...
	_, err := send[Batch](ctx, c, http.MethodPost, "/queue/batches/0/dispatch", map[string]any{})
	if Missing(err) {
		return nil
	}

	return err
}

// Files lists what is in the library.
func (c Client) Files(ctx context.Context) ([]File, error) {
	return send[[]File](ctx, c, http.MethodGet, "/library/files?include_root=false", nil)
}

func (c Client) File(ctx context.Context, id int64) (File, error) {
	file, err := send[File](ctx, c, http.MethodGet, "/library/files/"+text(id), nil)
	file.Printer = cmp.Or(file.Printer, file.Metadata.Printer)

	return file, err
}

func (c Client) Plates(ctx context.Context, fileID int64) ([]Plate, error) {
	found, err := send[struct {
		Plates []Plate `json:"plates"`
	}](ctx, c, http.MethodGet, "/library/files/"+text(fileID)+"/plates", nil)

	return found.Plates, err
}

// Find returns the batch with a ref, or nil.
func (c Client) Find(ctx context.Context, ref string) (*Batch, error) {
	found, err := send[[]Batch](ctx, c, http.MethodGet,
		"/queue/batches?"+url.Values{"external_source": {source}, "external_ref": {ref}}.Encode(), nil)
	if err != nil {
		return nil, err
	}

	for i := range found {
		if found[i].Ref == ref {
			return &found[i], nil
		}
	}

	return nil, nil
}

func (c Client) Batch(ctx context.Context, id int64) (Batch, error) {
	return send[Batch](ctx, c, http.MethodGet, "/queue/batches/"+text(id), nil)
}

// Print makes sure that the prints of an order are in the queue. It may be asked
// again after any error. For an order that is there already, it adds what
// failed or was taken out of the queue.
func (c Client) Print(ctx context.Context, o Order) (Batch, error) {
	if o.Prints > most {
		return Batch{}, &Error{Message: fmt.Sprintf("Bambuddy takes up to %d prints at a time, and this needs %d. Add them in Bambuddy yourself.", most, o.Prints)}
	}

	batch, err := c.Find(ctx, o.Ref)
	if err != nil {
		return Batch{}, err
	}

	if batch == nil {
		created, err := send[Batch](ctx, c, http.MethodPost, "/queue/batches", map[string]any{
			"name": o.Name, "library_file_id": o.FileID, "external_source": source, "external_ref": o.Ref,
			"plates": []map[string]any{{"plate_id": o.plate(), "quantity_target": o.Prints}},
		})
		if err != nil {
			return Batch{}, err
		}
		batch = &created
	}

	switch {
	case batch.Ended():
		return *batch, nil
	case !batch.Started():
		body := map[string]any{
			"batch_id": batch.ID, "library_file_id": o.FileID, "plate_id": o.plate(), "quantity": o.Prints, "label": o.Label,
			"manual_start": o.Hold,
		}
		// Without a model, someone has to choose the printer in Bambuddy...
		if o.Printer != "" {
			body["target_model"] = o.Printer
		}

		if _, err := send[struct{}](ctx, c, http.MethodPost, "/queue/", body); err != nil {
			return *batch, err
		}
	case batch.Remaining > 0:
		if _, err := send[Batch](ctx, c, http.MethodPost, "/queue/batches/"+text(batch.ID)+"/dispatch", map[string]any{}); err != nil {
			return *batch, err
		}
	}

	return c.Batch(ctx, batch.ID)
}

// Cancel takes the prints with a ref that haven't started out of the queue. It
// returns how many had come out well.
func (c Client) Cancel(ctx context.Context, ref string) (int64, error) {
	batch, err := c.Find(ctx, ref)
	if err != nil || batch == nil {
		return 0, err
	}

	if !batch.Ended() {
		_, err = send[struct{}](ctx, c, http.MethodDelete, "/queue/batches/"+text(batch.ID), nil)
	}
	if Missing(err) {
		err = nil
	}

	return batch.Completed, err
}

func text(id int64) string { return strconv.FormatInt(id, 10) }

func send[T any](ctx context.Context, c Client, method, path string, body any) (answer T, _ error) {
	http := httpclient.Header("X-API-Key", c.Key).AcceptJSON().Timeout(20 * time.Second).CheckRedirect(stay)
	if body != nil {
		http = http.JSON(body)
	}

	res, err := http.Send(ctx, method, strings.TrimRight(c.Address, "/")+"/api/v1"+path)
	if err != nil {
		return answer, fmt.Errorf("bambuddy: %w", err)
	}

	if err := refusal(res); err != nil {
		return answer, err
	}

	if err := json.Unmarshal(res.Body, &answer); err != nil {
		return answer, ErrStranger
	}

	return answer, nil
}

// stay doesn't follow redirects, because they would turn a POST into a GET and
// could take the key elsewhere.
func stay(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func refusal(res *httpclient.Response) error {
	switch status := res.Status; {
	case status < 300:
		return nil
	case status < 400:
		return &MovedError{To: res.Header.Get("Location")}
	case status == http.StatusUnauthorized:
		return &AccessError{}
	case status == http.StatusForbidden:
		return &AccessError{Reason: detail(res.Body)}
	case status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500:
		return fmt.Errorf("bambuddy: it answered with status %d", status)
	default:
		return &Error{Status: status, Message: cmp.Or(detail(res.Body), fmt.Sprintf("Bambuddy refused this with status %d.", status))}
	}
}

// detail is Bambuddy's reason, which is a sentence, or a list when a field is
// wrong.
func detail(body []byte) string {
	var answer struct {
		Detail any `json:"detail"`
	}
	_ = json.Unmarshal(body, &answer)

	switch reason := answer.Detail.(type) {
	case string:
		return reason
	case []any:
		if len(reason) > 0 {
			if first, ok := reason[0].(map[string]any); ok {
				message, _ := first["msg"].(string)

				return message
			}
		}
	}

	return ""
}
