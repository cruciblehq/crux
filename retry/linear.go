package retry

import (
	"time"

	"github.com/cruciblehq/crux/utils/crex"
)

// Strategy whose wait grows by the same step after every attempt.
type Linear struct {
	initial time.Duration // Wait before the first attempt.
	step    time.Duration // Added to the wait for each later attempt.
	max     time.Duration // Longest wait; zero for no limit.
}

// Creates a strategy that waits initial before the first attempt and step
// more before each later one, up to max.
//
// A zero max means there is no limit. Returns [ErrInvalidStrategy] when any
// argument is negative.
func NewLinear(initial, step, m time.Duration) (Linear, error) {
	if initial < 0 || step < 0 || m < 0 {
		return Linear{}, crex.Newf(ErrInvalidStrategy, "linear initial %s, step %s and max %s must not be negative", initial, step, m)
	}
	return Linear{
		initial: initial,
		step:    step,
		max:     m,
	}, nil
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
