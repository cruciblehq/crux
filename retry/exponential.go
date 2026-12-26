package retry

import (
	"math"
	"time"

	"github.com/cruciblehq/crux/crex"
)

// Strategy whose wait is multiplied by the same factor after every attempt.
type Exponential struct {
	initial time.Duration // Wait before the first attempt.
	factor  float64       // Multiplier for each later attempt.
	max     time.Duration // Longest wait; zero for no limit.
}

// Returns a strategy that waits initial before the first attempt and factor
// times the previous wait before each later one, up to the maximum m.
//
// A zero maximum means there is no limit other than the longest [time.Duration].
// Fails with [ErrInvalidStrategy] when initial or m is negative, or factor is
// less than 1.
func NewExponential(initial time.Duration, factor float64, m time.Duration) (Exponential, error) {
	e := Exponential{
		initial: initial,
		factor:  factor,
		max:     m,
	}
	if err := e.Validate(); err != nil {
		return Exponential{}, err
	}
	return e, nil
}

// Validates the strategy.
//
// Fails with [ErrInvalidStrategy] when the initial wait or the limit is
// negative, or the factor is less than 1.
func (e Exponential) Validate() error {
	if e.initial < 0 || e.max < 0 || e.factor < 1 {
		return crex.Newf(ErrInvalidStrategy, "exponential initial %s and maximum %s must not be negative, and factor %g must be at least 1", e.initial, e.max, e.factor)
	}
	return nil
}

// Returns the initial wait times the factor for each attempt after the first,
// up to the limit.
func (e Exponential) Delay(attempt int) time.Duration {
	limit := float64(math.MaxInt64)
	if e.max > 0 {
		limit = float64(e.max)
	}
	d := float64(e.initial) * math.Pow(e.factor, float64(max(attempt-1, 0)))
	if d >= limit || math.IsInf(d, 0) {
		return time.Duration(limit)
	}
	return time.Duration(d)
}
