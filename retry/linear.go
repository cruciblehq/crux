package retry

import (
	"time"

	"github.com/cruciblehq/crux/crex"
)

// Strategy whose wait grows by the same step after every attempt.
type Linear struct {
	initial time.Duration // Wait before the first attempt.
	step    time.Duration // Added to the wait for each later attempt.
	max     time.Duration // Longest wait; zero for no limit.
}

// Returns a strategy that waits initial before the first attempt and step
// more before each later one, up to the maximum m.
//
// A zero maximum means there is no limit. Fails with [ErrInvalidStrategy] when
// any of the durations is negative.
func NewLinear(initial, step, m time.Duration) (Linear, error) {
	l := Linear{
		initial: initial,
		step:    step,
		max:     m,
	}
	if err := l.Validate(); err != nil {
		return Linear{}, err
	}
	return l, nil
}

// Validates the strategy.
//
// Fails with [ErrInvalidStrategy] when any of its durations is negative.
func (l Linear) Validate() error {
	if l.initial < 0 || l.step < 0 || l.max < 0 {
		return crex.Newf(ErrInvalidStrategy, "linear initial %s, step %s and maximum %s must not be negative", l.initial, l.step, l.max)
	}
	return nil
}

// Returns the initial wait plus one step for each attempt after the first,
// up to the limit.
func (l Linear) Delay(attempt int) time.Duration {
	d := l.initial + l.step*time.Duration(max(attempt-1, 0))
	if l.max > 0 {
		d = min(d, l.max)
	}
	return d
}
