package videos

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
)

const (
	MoveWaiting = "waiting"
	MoveRunning = "running"
	MoveDone    = "done"

	// The largest video takes a while, and nothing goes wrong when two servers
	// move the same file...
	moveAbandonedAfter = 10 * time.Minute

	checkAfter = 10
)

// FileMove brings all images and videos to where new ones go, in the
// background. Its zero value means that nobody asked for that yet.
type FileMove struct {
	Status string `json:"status"`
	Moved  int    `json:"moved"`
	Failed int    `json:"failed"`
	// Problem is why nothing was moved, for staff.
	Problem string `json:"problem"`
	// SeenAt is when the server that works on it was last heard of.
	SeenAt time.Time `json:"seen_at"`
}

const moveKey = "move"

func loadMove(ctx context.Context) (move FileMove, stored string, err error) {
	if stored, err = module.State(ctx, images.Saved, moveKey); err != nil || stored == "" {
		return move, stored, err
	}

	return move, stored, json.Unmarshal([]byte(stored), &move)
}

func LoadMove(ctx context.Context) (FileMove, error) {
	move, _, err := loadMove(ctx)

	return move, err
}

// change saves the move, unless someone else did since it was read.
func (m FileMove) change(ctx context.Context, stored string) (now string, mine bool, err error) {
	text, err := json.Marshal(m)
	if err != nil {
		return stored, false, err
	}

	res, err := db.Exec(ctx, `
		update module_installs set state = jsonb_set(state, array[?::text], to_jsonb(?::text)), updated_at = now()
		where module = ? and coalesce(state->>?::text, '') = ?`, moveKey, string(text), images.Saved, moveKey, stored)
	if err != nil {
		return stored, false, err
	}
	changed, err := res.RowsAffected()

	return string(text), changed > 0, err
}

// StartMove asks for a move, which WorkOnMove does.
func StartMove(ctx context.Context) error {
	move, stored, err := loadMove(ctx)
	if err != nil {
		return err
	}
	if move.Status == MoveWaiting || move.Status == MoveRunning {
		return nil
	}

	_, mine, err := FileMove{Status: MoveWaiting, SeenAt: date.Now(ctx)}.change(ctx, stored)
	if err == nil && !mine {
		return &images.Problem{Field: "storage", Message: "Save where your images go first."}
	}

	return err
}

// WorkOnMove does the move that staff asked for. When the server stops, the next
// one goes on where it was, because it skips what is moved.
func WorkOnMove(ctx context.Context) error {
	move, stored, err := loadMove(ctx)
	if err != nil {
		return err
	}

	abandoned := move.Status == MoveRunning && date.Now(ctx).Sub(move.SeenAt) > moveAbandonedAfter
	if move.Status != MoveWaiting && !abandoned {
		return nil
	}

	move.Status, move.Failed, move.SeenAt = MoveRunning, 0, date.Now(ctx)
	stored, mine, err := move.change(ctx, stored)
	if err != nil || !mine {
		return err
	}

	if err := images.Check(ctx); err != nil {
		if ctx.Err() == nil {
			move.Status, move.Problem = MoveDone, err.Error()
		} else {
			move.Status = MoveWaiting
		}
		_, _, err = move.change(context.WithoutCancel(ctx), stored)

		return err
	}

	inARow := 0
	report := func(_ int, address string, failure error) error {
		if failure == nil {
			move.Moved++
			inARow = 0
		} else {
			move.Failed++
			inARow++
			slog.WarnContext(ctx, "a file could not be moved", "file", address, "error", failure)
		}

		move.SeenAt = date.Now(ctx)
		now, mine, err := move.change(ctx, stored)
		stored = now
		if err == nil && !mine {
			return errMoveTaken
		}
		if err != nil || inARow == 0 || inARow%checkAfter != 0 {
			return err
		}

		// So many failures can also mean that the bucket itself doesn't work anymore...
		if err := images.Check(ctx); err != nil {
			move.Problem = err.Error()

			return errBucketFails
		}

		return nil
	}

	_, err = images.Process(ctx, report)
	if err == nil {
		_, err = Move(ctx, report)
	}

	switch {
	case ctx.Err() != nil:
		move.Status = MoveWaiting
	case errors.Is(err, errMoveTaken):
		return nil
	case err != nil && !errors.Is(err, errBucketFails):
		return err
	default:
		move.Status = MoveDone
	}
	_, _, err = move.change(context.WithoutCancel(ctx), stored)

	return err
}

var (
	errMoveTaken   = errors.New("another server is moving the files")
	errBucketFails = errors.New("the bucket doesn't work anymore")
)

// MoveBacklog counts the move for the system monitor.
func MoveBacklog(ctx context.Context) (monitor.Counts, error) {
	move, err := LoadMove(ctx)
	counts := monitor.Counts{}

	switch {
	case move.Status == MoveWaiting:
		counts.Waiting, counts.Oldest = 1, &move.SeenAt
	case move.Status == MoveRunning:
		counts.Running = 1
	case move.Failed > 0 || move.Problem != "":
		counts.Failed = max(move.Failed, 1)
	}

	return counts, err
}
