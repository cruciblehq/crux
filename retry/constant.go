package retry

import (
	"time"

	"github.com/cruciblehq/crux/crex"
)

// Strategy that waits the same time before every attempt.
type Constant struct {
	interval time.Duration // Wait before each attempt.
}

// Returns a strategy that always waits interval.
//
// Fails with [ErrInvalidStrategy] when interval is negative.
func NewConstant(interval time.Duration) (Constant, error) {
	c := Constant{interval: interval}
	if err := c.Validate(); err != nil {
		return Constant{}, err
	}
	return c, nil
}

// Validates the strategy.
//
// Fails with [ErrInvalidStrategy] when the interval is negative.
func (c Constant) Validate() error {
	if c.interval < 0 {
		return crex.Newf(ErrInvalidStrategy, "constant interval %s is negative", c.interval)
	}
	return nil
}

// Returns the interval, whatever the attempt.
func (c Constant) Delay(int) time.Duration {
	return c.interval
}
