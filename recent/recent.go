// Package recent keeps what is read all the time but hardly changes, such as
// settings in the database, for a moment.
package recent

import (
	"sync"
	"time"
)

// kept is also how long it takes until other servers know about a change.
const kept = 2 * time.Second

// Value is something that was read a moment ago. Its zero value is ready to use.
type Value[T any] struct {
	mu    sync.Mutex
	value T
	until time.Time
}

// Get returns the value, and reads it first when that was too long ago. When
// that fails, the value is the one from before.
func (v *Value[T]) Get(read func() (T, error)) (T, error) {
	v.mu.Lock()
	value, fresh := v.value, time.Now().Before(v.until)
	v.mu.Unlock()

	if fresh {
		return value, nil
	}

	// Nobody waits for someone else's query here, because they may hold the
	// connection that it needs...
	found, err := read()
	if err != nil {
		return value, err
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	v.value, v.until = found, time.Now().Add(kept)

	return found, nil
}

// Forget makes the next Get read the value again.
func (v *Value[T]) Forget() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.until = time.Time{}
}
