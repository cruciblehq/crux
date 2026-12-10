package retry

import (
	"time"

	"github.com/cruciblehq/crux/utils/crex"
)

// Spaces out attempts at an operation that keeps failing, such as a process
// that keeps exiting.
//
// Backoff counts the attempts and asks its strategy how long to wait before
// each one. The count starts over once an attempt ran long enough, so an
// operation that recovers is not held back by earlier failures. Not safe for
// concurrent use.
type Backoff struct {
	strategy Strategy      // Wait before each attempt.
	reset    time.Duration // Run time after which the count starts over; zero means never.
	attempt  int           // Attempts counted since the last reset.
}

// Creates a backoff that waits as strategy says and starts the count over
// after an attempt that ran for at least reset.
//
// A zero reset never starts over. Returns [ErrInvalidStrategy] when strategy
// is nil or reset is negative.
func NewBackoff(strategy Strategy, reset time.Duration) (*Backoff, error) {
	if strategy == nil {
		return nil, crex.Newf(ErrInvalidStrategy, "backoff with reset %s has no strategy", reset)
	}
	if reset < 0 {
		return nil, crex.Newf(ErrInvalidStrategy, "backoff reset %s is negative", reset)
	}
	return &Backoff{
		strategy: strategy,
		reset:    reset,
	}, nil
}

// Returns the wait before the next attempt, given how long the last one ran.
func (b *Backoff) Next(ran time.Duration) time.Duration {
	if b.reset > 0 && ran >= b.reset {
		b.attempt = 0
	}
	b.attempt++
	return b.strategy.Delay(b.attempt)
}
