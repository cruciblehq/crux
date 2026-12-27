package retry

import (
	"time"

	"github.com/cruciblehq/crux/crex"
)

// Spaces out attempts at an operation that keeps failing, such as a process
// that keeps exiting.
//
// The first attempt after a failure is immediate. Backoff counts the attempts
// that follow and asks its strategy how long to wait before each one. The
// count starts over once an attempt ran long enough, so an operation that
// recovers is not held back by earlier failures, and a single failure costs
// no wait. Not safe for concurrent use.
type Backoff struct {
	strategy Strategy      // Wait before each attempt.
	reset    time.Duration // Run time after which the count starts over; zero means never.
	attempt  int           // Attempts counted since the last reset.
}

// Returns a backoff that waits as strategy says and starts the count over
// after an attempt that ran for at least reset.
//
// A zero reset never starts over. Fails with [ErrInvalidStrategy] when
// strategy is nil or invalid, or reset is negative.
func NewBackoff(strategy Strategy, reset time.Duration) (*Backoff, error) {
	b := &Backoff{
		strategy: strategy,
		reset:    reset,
	}
	if err := b.Validate(); err != nil {
		return nil, err
	}
	return b, nil
}

// Validates the backoff.
//
// Fails with [ErrInvalidStrategy] when it has no strategy, that strategy is
// invalid, or the reset is negative.
func (b *Backoff) Validate() error {
	if b.strategy == nil {
		return crex.Newf(ErrInvalidStrategy, "backoff with reset %s has no strategy", b.reset)
	}
	if b.reset < 0 {
		return crex.Newf(ErrInvalidStrategy, "backoff reset %s is negative", b.reset)
	}
	return b.strategy.Validate()
}

// Returns the wait before the next attempt, given how long the last one ran.
//
// The first attempt since the count started over waits nothing. The ones after
// it wait as the strategy says, from its first delay.
func (b *Backoff) Next(ran time.Duration) time.Duration {
	if b.reset > 0 && ran >= b.reset {
		b.attempt = 0
	}
	b.attempt++
	if b.attempt == 1 {
		return 0
	}
	return b.strategy.Delay(b.attempt - 1)
}
