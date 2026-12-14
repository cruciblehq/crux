package retry

import (
	"math/rand/v2"
	"time"

	"github.com/cruciblehq/crux/utils/crex"
)

// Strategy that shortens another strategy's waits by a random amount, so
// callers that failed together do not all try again at the same moment.
type Jitter struct {
	strategy Strategy // Strategy whose waits are randomized.
	fraction float64  // Largest share of each wait that may be removed.
}

// Creates a strategy that cuts each of strategy's waits by up to fraction of
// itself.
//
// Returns [ErrInvalidStrategy] when strategy is nil or fraction is outside the
// range 0 to 1.
func NewJitter(strategy Strategy, fraction float64) (Jitter, error) {
	if strategy == nil {
		return Jitter{}, crex.Newf(ErrInvalidStrategy, "jitter with fraction %g has no strategy to randomize", fraction)
	}
	if fraction < 0 || fraction > 1 {
		return Jitter{}, crex.Newf(ErrInvalidStrategy, "jitter fraction %g is outside the range 0 to 1", fraction)
	}
	return Jitter{
		strategy: strategy,
		fraction: fraction,
	}, nil
}

// Returns the wrapped strategy's wait, shortened by a random amount.
func (j Jitter) Delay(attempt int) time.Duration {
	d := j.strategy.Delay(attempt)
	return d - time.Duration(j.fraction*rand.Float64()*float64(d))
}
