package retry

import (
	"context"
	"time"

	"github.com/cruciblehq/crux/crex"
)

// Calls fn until it returns nil, waiting between attempts as strategy says.
//
// Gives up when the next wait would pass timeout, returning [ErrTimeout] that
// wraps the last error fn returned. Gives up at once on an error that trying
// again cannot fix: a request its user must change ([crex.IsUserRecoverable])
// or a defect in the program. Returns the context's error when ctx ends
// first. fn is always called at least once. Fails with [ErrInvalidStrategy]
// when strategy is nil or invalid.
func Poll(ctx context.Context, timeout time.Duration, strategy Strategy, fn func(context.Context) error) error {
	if strategy == nil {
		return crex.Newf(ErrInvalidStrategy, "no strategy was given")
	}
	if err := strategy.Validate(); err != nil {
		return err
	}
	deadline := time.Now().Add(timeout)
	for attempt := 1; ; attempt++ {
		err := fn(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if crex.IsUserRecoverable(err) || crex.BlameOf(err) == crex.BlameDeveloper {
			return err
		}
		interval := strategy.Delay(attempt)
		if time.Now().Add(interval).After(deadline) {
			return crex.Wrapf(ErrTimeout, err, "no success within %s", timeout)
		}
		if !Sleep(ctx, interval) {
			return ctx.Err()
		}
	}
}
