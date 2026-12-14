package retry

import (
	"time"

	"github.com/cruciblehq/crux/utils/crex"
)

// Strategy that waits the same time before every attempt.
type Constant struct {
	interval time.Duration // Wait before each attempt.
}

// Creates a strategy that always waits interval.
//
// Returns [ErrInvalidStrategy] when interval is negative.
func NewConstant(interval time.Duration) (Constant, error) {
	if interval < 0 {
		return Constant{}, crex.Newf(ErrInvalidStrategy, "constant interval %s is negative", interval)
	}
	return Constant{interval: interval}, nil
}

// Returns the interval, whatever the attempt.
func (c Constant) Delay(int) time.Duration {
	return c.interval
}
