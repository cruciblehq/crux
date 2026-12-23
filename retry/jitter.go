package retry

import (
	"math/rand/v2"
	"time"

	"github.com/cruciblehq/crux/crex"
)

// Strategy that shortens another strategy's waits by a random amount, so
// callers that failed together do not all try again at the same moment.
type Jitter struct {
	strategy Strategy // Strategy whose waits are randomized.
	fraction float64  // Largest share of each wait that may be removed.
}

// Returns a strategy that cuts each wait by up to fraction of itself.
//
// Fails with [ErrInvalidStrategy] when strategy is nil or invalid, or fraction
// is outside the range 0 to 1.
func NewJitter(strategy Strategy, fraction float64) (Jitter, error) {
	j := Jitter{
		strategy: strategy,
		fraction: fraction,
	}
	if err := j.Validate(); err != nil {
		return Jitter{}, err
	}
	return j, nil
}

// Validates the strategy.
//
// Fails with [ErrInvalidStrategy] when it has no strategy to randomize, that
// strategy is invalid, or the fraction is outside the range 0 to 1.
func (j Jitter) Validate() error {
	if j.strategy == nil {
		return crex.Newf(ErrInvalidStrategy, "jitter with fraction %g has no strategy to randomize", j.fraction)
	}
	if j.fraction < 0 || j.fraction > 1 {
		return crex.Newf(ErrInvalidStrategy, "jitter fraction %g is outside the range 0 to 1", j.fraction)
	}
	return j.strategy.Validate()
}

// Returns the wrapped strategy's wait, shortened by a random amount.
func (j Jitter) Delay(attempt int) time.Duration {
	d := j.strategy.Delay(attempt)
	return d - time.Duration(j.fraction*rand.Float64()*float64(d))
}
