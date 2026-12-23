package retry

import "time"

// Chooses how long to wait before an attempt.
//
// attempt counts the attempts that follow a failure, starting at 1. A strategy
// holds no state, so the same value can serve many callers.
type Strategy interface {
	Delay(attempt int) time.Duration // Returns the wait before attempt.
	Validate() error                 // Fails with [ErrInvalidStrategy] when the strategy's settings are invalid.
}
